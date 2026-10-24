//! TUN → 本地 SOCKS5 代理的流量转发（tun2socks）。
//!
//! VPN 虚拟网卡只交给我们原始 IP 包，OS 不会替我们终结 TCP，
//! 因此这里用 smoltcp（用户态 TCP/IP 栈）完成握手、重传、窗口和分包，
//! 再把每条 TCP 连接的数据用标准 SOCKS5 CONNECT 转到本地代理，
//! 由 ArkTS 侧的 WSS + smux 隧道送到 node。
//!
//! UDP 只处理 DNS（53 端口）：TUN 里的 UDP DNS 查询通过「DNS over TCP」
//! 走同一条 SOCKS5 通道，避免额外实现 UDP 中继。

use std::collections::HashMap;
use std::io::{Read, Write};
use std::net::TcpStream;
use std::os::unix::io::RawFd;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc::{channel, Receiver, Sender};
use std::sync::Arc;
use std::thread;
use std::time::{Duration, Instant as StdInstant};

use smoltcp::iface::{Config as IfaceConfig, Interface, SocketHandle, SocketSet};
use smoltcp::phy::{Device, DeviceCapabilities, Medium, RxToken, TxToken};
use smoltcp::socket::{tcp, udp};
use smoltcp::time::Instant;
use smoltcp::wire::{
    HardwareAddress, IpAddress, IpCidr, IpEndpoint, IpListenEndpoint, IpProtocol, Ipv4Address,
    Ipv4Packet, TcpPacket, UdpPacket,
};

/// 虚拟网卡地址（与 ArkTS 侧 VpnConfig 的 addresses 保持一致）
const TUN_IP: [u8; 4] = [10, 0, 0, 2];
const TUN_GATEWAY: [u8; 4] = [10, 0, 0, 1];
/// 虚拟 DNS 地址：VPN 把 DNS 指向它，我们在这里应答，
/// 这样回包的源地址才能和查询的目标地址一致（应用不会丢弃）。
const DNS_VIRTUAL_IP: [u8; 4] = [10, 0, 0, 1];
const DNS_UPSTREAM: [u8; 4] = [8, 8, 8, 8];

const MTU: usize = 1500;
const TCP_BUF: usize = 32 * 1024;
const MAX_FLOWS: usize = 256;

// ==================== 设备实现 ====================

struct TunDevice {
    fd: RawFd,
    pending: Option<Vec<u8>>,
}

struct TunRxToken {
    buf: Vec<u8>,
}

impl RxToken for TunRxToken {
    fn consume<R, F>(mut self, f: F) -> R
    where
        F: FnOnce(&mut [u8]) -> R,
    {
        f(&mut self.buf)
    }
}

struct TunTxToken {
    fd: RawFd,
}

impl TxToken for TunTxToken {
    fn consume<R, F>(self, len: usize, f: F) -> R
    where
        F: FnOnce(&mut [u8]) -> R,
    {
        let mut buf = vec![0u8; len];
        let result = f(&mut buf);
        unsafe {
            libc::write(self.fd, buf.as_ptr() as *const libc::c_void, buf.len());
        }
        result
    }
}

impl Device for TunDevice {
    type RxToken<'a>
        = TunRxToken
    where
        Self: 'a;
    type TxToken<'a>
        = TunTxToken
    where
        Self: 'a;

    fn receive(&mut self, _timestamp: Instant) -> Option<(Self::RxToken<'_>, Self::TxToken<'_>)> {
        let pkt = self.pending.take()?;
        Some((TunRxToken { buf: pkt }, TunTxToken { fd: self.fd }))
    }

    fn transmit(&mut self, _timestamp: Instant) -> Option<Self::TxToken<'_>> {
        Some(TunTxToken { fd: self.fd })
    }

    fn capabilities(&self) -> DeviceCapabilities {
        let mut caps = DeviceCapabilities::default();
        caps.medium = Medium::Ip;
        caps.max_transmission_unit = MTU;
        caps
    }
}

// ==================== 事件与流 ====================

enum Evt {
    ProxyReady {
        key: (u16, u16),
        result: Result<TcpStream, String>,
    },
    DnsDone {
        endpoint: IpEndpoint,
        payload: Vec<u8>,
    },
}

struct Flow {
    handle: SocketHandle,
    target: IpEndpoint,
    stream: Option<TcpStream>,
    connecting: bool,
    to_proxy: Vec<u8>,
    to_tun: Vec<u8>,
}

// ==================== TUN 读写 ====================

fn read_tun(fd: RawFd, buf: &mut [u8], timeout_ms: i32) -> Option<usize> {
    let mut pfd = libc::pollfd {
        fd,
        events: libc::POLLIN,
        revents: 0,
    };
    let ready = unsafe { libc::poll(&mut pfd, 1, timeout_ms) };
    if ready <= 0 {
        return None;
    }
    let n = unsafe { libc::read(fd, buf.as_mut_ptr() as *mut libc::c_void, buf.len()) };
    if n > 0 {
        Some(n as usize)
    } else {
        None
    }
}

struct SynInfo {
    src_port: u16,
    dst_ip: Ipv4Address,
    dst_port: u16,
}

fn parse_syn(pkt: &[u8]) -> Option<SynInfo> {
    let ip = Ipv4Packet::new_checked(pkt).ok()?;
    if ip.next_header() != IpProtocol::Tcp {
        return None;
    }
    let tcp_pkt = TcpPacket::new_checked(ip.payload()).ok()?;
    if !tcp_pkt.syn() || tcp_pkt.ack() {
        return None;
    }
    Some(SynInfo {
        src_port: tcp_pkt.src_port(),
        dst_ip: ip.dst_addr(),
        dst_port: tcp_pkt.dst_port(),
    })
}

// ==================== UDP 拒绝（QUIC 快速回退） ====================

fn checksum(data: &[u8]) -> u16 {
    let mut sum: u32 = 0;
    let mut i = 0;
    while i + 1 < data.len() {
        sum += ((data[i] as u32) << 8) | data[i + 1] as u32;
        i += 2;
    }
    if i < data.len() {
        sum += (data[i] as u32) << 8;
    }
    while sum > 0xffff {
        sum = (sum & 0xffff) + (sum >> 16);
    }
    !(sum as u16)
}

/// 对非 DNS 的 UDP 报文回应 ICMP Port Unreachable。
///
/// TUN 里只支持 TCP 与 DNS，QUIC（UDP/443）等若被静默丢弃，
/// 浏览器要等握手超时才会回退到 TCP，表现为"打开网站很卡"；
/// 直接回端口不可达可以让客户端立刻改用 TCP。
fn build_icmp_port_unreachable(pkt: &[u8], out: &mut Vec<u8>) -> bool {
    let ip = match Ipv4Packet::new_checked(pkt) {
        Ok(p) => p,
        Err(_) => return false,
    };
    if ip.next_header() != IpProtocol::Udp {
        return false;
    }
    let udp = match UdpPacket::new_checked(ip.payload()) {
        Ok(u) => u,
        Err(_) => return false,
    };
    // DNS（UDP/53）由 smoltcp 的 DNS 套接字处理，这里不要抢
    if udp.dst_port() == 53 {
        return false;
    }

    let ip_hdr_len = ip.header_len() as usize;
    if ip_hdr_len < 20 || ip_hdr_len > pkt.len() {
        return false;
    }
    let payload = ip.payload();
    if payload.len() < 8 {
        return false;
    }

    let copy_len = ip_hdr_len + 8;
    let total = 20 + 8 + copy_len;
    out.clear();
    out.resize(total, 0);

    // 外层 IPv4 头：源 = 原目的地址，目的 = 原源地址
    out[0] = 0x45;
    out[2] = (total >> 8) as u8;
    out[3] = (total & 0xff) as u8;
    out[8] = 64; // TTL
    out[9] = 1;  // ICMP
    out[12..16].copy_from_slice(&ip.dst_addr().0);
    out[16..20].copy_from_slice(&ip.src_addr().0);
    let ip_sum = checksum(&out[0..20]);
    out[10] = (ip_sum >> 8) as u8;
    out[11] = (ip_sum & 0xff) as u8;

    // ICMP 头：type=3 (Destination Unreachable), code=3 (Port Unreachable)
    out[20] = 3;
    out[21] = 3;
    out[28..28 + ip_hdr_len].copy_from_slice(&pkt[0..ip_hdr_len]);
    out[28 + ip_hdr_len..28 + copy_len].copy_from_slice(&payload[0..8]);
    let icmp_sum = checksum(&out[20..total]);
    out[22] = (icmp_sum >> 8) as u8;
    out[23] = (icmp_sum & 0xff) as u8;
    true
}

// ==================== SOCKS5 客户端（本机代理，无认证） ====================

fn socks5_connect(proxy_port: u16, target: IpEndpoint) -> Result<TcpStream, String> {
    let mut stream = TcpStream::connect(("127.0.0.1", proxy_port))
        .map_err(|e| format!("连接本地代理失败: {}", e))?;
    stream
        .set_read_timeout(Some(Duration::from_secs(10)))
        .ok();
    stream
        .set_write_timeout(Some(Duration::from_secs(10)))
        .ok();

    stream
        .write_all(&[0x05, 0x01, 0x00])
        .map_err(|e| e.to_string())?;
    let mut resp = [0u8; 2];
    stream.read_exact(&mut resp).map_err(|e| e.to_string())?;
    if resp[0] != 0x05 || resp[1] != 0x00 {
        return Err("本地代理不接受无认证握手".to_string());
    }

    let ip = match target.addr {
        IpAddress::Ipv4(v4) => v4.0,
        _ => return Err("仅支持 IPv4 目标".to_string()),
    };
    let mut req = vec![0x05, 0x01, 0x00, 0x01];
    req.extend_from_slice(&ip);
    req.extend_from_slice(&target.port.to_be_bytes());
    stream.write_all(&req).map_err(|e| e.to_string())?;

    let mut head = [0u8; 4];
    stream.read_exact(&mut head).map_err(|e| e.to_string())?;
    if head[0] != 0x05 {
        return Err("SOCKS5 响应版本错误".to_string());
    }
    if head[1] != 0x00 {
        return Err(format!("SOCKS5 CONNECT 失败: {}", head[1]));
    }
    // 读掉 BND.ADDR 与 BND.PORT，长度依赖 ATYP
    match head[3] {
        0x01 => {
            let mut b = [0u8; 6];
            stream.read_exact(&mut b).map_err(|e| e.to_string())?;
        }
        0x03 => {
            let mut l = [0u8; 1];
            stream.read_exact(&mut l).map_err(|e| e.to_string())?;
            let mut b = vec![0u8; l[0] as usize + 2];
            stream.read_exact(&mut b).map_err(|e| e.to_string())?;
        }
        0x04 => {
            let mut b = [0u8; 18];
            stream.read_exact(&mut b).map_err(|e| e.to_string())?;
        }
        _ => return Err(format!("不支持的 ATYP: {}", head[3])),
    }

    stream.set_read_timeout(None).ok();
    stream.set_write_timeout(None).ok();
    stream.set_nonblocking(true).ok();
    Ok(stream)
}

/// 通过 SOCKS5 通道把 DNS 查询用 TCP 形式发给上游（RFC 1035 的 2 字节长度前缀）。
fn dns_over_tcp(proxy_port: u16, query: &[u8]) -> Option<Vec<u8>> {
    let upstream = IpEndpoint::new(
        IpAddress::Ipv4(Ipv4Address::new(
            DNS_UPSTREAM[0],
            DNS_UPSTREAM[1],
            DNS_UPSTREAM[2],
            DNS_UPSTREAM[3],
        )),
        53,
    );
    let mut stream = socks5_connect(proxy_port, upstream).ok()?;
    stream.set_nonblocking(false).ok();
    stream.set_read_timeout(Some(Duration::from_secs(5))).ok();

    let mut req = Vec::with_capacity(query.len() + 2);
    req.extend_from_slice(&(query.len() as u16).to_be_bytes());
    req.extend_from_slice(query);
    stream.write_all(&req).ok()?;

    let mut len_buf = [0u8; 2];
    stream.read_exact(&mut len_buf).ok()?;
    let len = u16::from_be_bytes(len_buf) as usize;
    if len == 0 || len > 8192 {
        return None;
    }
    let mut resp = vec![0u8; len];
    stream.read_exact(&mut resp).ok()?;
    Some(resp)
}

// ==================== 主循环 ====================

fn ensure_listener(
    sockets: &mut SocketSet<'static>,
    flows: &mut HashMap<(u16, u16), Flow>,
    syn: &SynInfo,
) {
    // key = (服务端端口, 客户端源端口)，同一端口上的多条连接互不冲突
    let key = (syn.dst_port, syn.src_port);
    if flows.contains_key(&key) || flows.len() >= MAX_FLOWS {
        return;
    }

    let mut socket = tcp::Socket::new(
        tcp::SocketBuffer::new(vec![0u8; TCP_BUF]),
        tcp::SocketBuffer::new(vec![0u8; TCP_BUF]),
    );
    let listen_ep = IpListenEndpoint {
        addr: None,
        port: syn.dst_port,
    };
    if socket.listen(listen_ep).is_err() {
        return;
    }
    let handle = sockets.add(socket);
    flows.insert(
        key,
        Flow {
            handle,
            target: IpEndpoint::new(IpAddress::Ipv4(syn.dst_ip), syn.dst_port),
            stream: None,
            connecting: false,
            to_proxy: Vec::new(),
            to_tun: Vec::new(),
        },
    );
}

fn pump_flows(
    sockets: &mut SocketSet<'static>,
    flows: &mut HashMap<(u16, u16), Flow>,
    evt_tx: &Sender<Evt>,
    proxy_port: u16,
) {
    let mut dead: Vec<(u16, u16)> = Vec::new();
    let mut tmp = vec![0u8; 16 * 1024];

    for (key, flow) in flows.iter_mut() {
        let socket = sockets.get_mut::<tcp::Socket>(flow.handle);

        if socket.state() == tcp::State::Closed {
            dead.push(*key);
            continue;
        }

        // 握手完成后启动 SOCKS5 连接（放到独立线程，避免阻塞主循环）
        if socket.state() == tcp::State::Established && flow.stream.is_none() && !flow.connecting {
            flow.connecting = true;
            let tx = evt_tx.clone();
            let target = flow.target;
            let k = *key;
            thread::spawn(move || {
                let result = socks5_connect(proxy_port, target);
                let _ = tx.send(Evt::ProxyReady { key: k, result });
            });
        }

        if flow.stream.is_some() {
            // TUN → 代理
            while socket.may_recv() {
                match socket.recv_slice(&mut tmp) {
                    Ok(0) => break,
                    Ok(n) => flow.to_proxy.extend_from_slice(&tmp[..n]),
                    Err(_) => break,
                }
            }
            if !flow.to_proxy.is_empty() {
                let stream = flow.stream.as_mut().unwrap();
                match stream.write(&flow.to_proxy) {
                    Ok(n) => {
                        flow.to_proxy.drain(0..n);
                    }
                    Err(ref e) if e.kind() == std::io::ErrorKind::WouldBlock => {}
                    Err(_) => {
                        socket.abort();
                        dead.push(*key);
                        continue;
                    }
                }
            }

            // 代理 → TUN
            loop {
                match flow.stream.as_mut().unwrap().read(&mut tmp) {
                    Ok(0) => {
                        socket.close();
                        break;
                    }
                    Ok(n) => flow.to_tun.extend_from_slice(&tmp[..n]),
                    Err(ref e) if e.kind() == std::io::ErrorKind::WouldBlock => break,
                    Err(_) => {
                        socket.abort();
                        dead.push(*key);
                        break;
                    }
                }
            }
            while !flow.to_tun.is_empty() {
                match socket.send_slice(&flow.to_tun) {
                    Ok(0) => break,
                    Ok(n) => {
                        flow.to_tun.drain(0..n);
                    }
                    Err(_) => break,
                }
            }

            // 对端已发 FIN（CloseWait）且上行数据已全部转出：主动关掉本侧，
            // 否则旧连接会一直占用套接字，直到 MAX_FLOWS 耗尽。
            if socket.state() == tcp::State::CloseWait && flow.to_proxy.is_empty() {
                socket.close();
            }
        }
    }

    for key in dead {
        if let Some(flow) = flows.remove(&key) {
            sockets.remove(flow.handle);
        }
    }
}

/// 启动 TUN 转发循环。返回后由调用方负责 stop。
pub fn run(fd: RawFd, proxy_port: u16, running: Arc<AtomicBool>) {
    let start = StdInstant::now();

    let mut device = TunDevice { fd, pending: None };
    let mut iface = Interface::new(
        IfaceConfig::new(HardwareAddress::Ip),
        &mut device,
        Instant::from_millis(0),
    );
    iface.update_ip_addrs(|addrs| {
        let _ = addrs.push(IpCidr::new(
            IpAddress::Ipv4(Ipv4Address::new(TUN_IP[0], TUN_IP[1], TUN_IP[2], TUN_IP[3])),
            24,
        ));
        let _ = addrs.push(IpCidr::new(
            IpAddress::Ipv4(Ipv4Address::new(
                DNS_VIRTUAL_IP[0],
                DNS_VIRTUAL_IP[1],
                DNS_VIRTUAL_IP[2],
                DNS_VIRTUAL_IP[3],
            )),
            32,
        ));
    });
    let _ = iface.routes_mut().add_default_ipv4_route(Ipv4Address::new(
        TUN_GATEWAY[0],
        TUN_GATEWAY[1],
        TUN_GATEWAY[2],
        TUN_GATEWAY[3],
    ));
    // TUN 里的报文目标是任意公网地址，必须允许协议栈接收"非本机地址"的包，
    // 否则除了发往 10.0.0.x 的包以外都会被直接丢弃。
    iface.set_any_ip(true);

    let mut sockets = SocketSet::new(vec![]);

    let mut dns_socket = udp::Socket::new(
        udp::PacketBuffer::new(vec![udp::PacketMetadata::EMPTY; 16], vec![0u8; 4096]),
        udp::PacketBuffer::new(vec![udp::PacketMetadata::EMPTY; 16], vec![0u8; 4096]),
    );
    let dns_ep = IpListenEndpoint {
        addr: Some(IpAddress::Ipv4(Ipv4Address::new(
            DNS_VIRTUAL_IP[0],
            DNS_VIRTUAL_IP[1],
            DNS_VIRTUAL_IP[2],
            DNS_VIRTUAL_IP[3],
        ))),
        port: 53,
    };
    let dns_handle = match dns_socket.bind(dns_ep) {
        Ok(()) => sockets.add(dns_socket),
        Err(e) => {
            eprintln!("[VPN] DNS 套接字绑定失败: {:?}", e);
            return;
        }
    };

    let (evt_tx, evt_rx): (Sender<Evt>, Receiver<Evt>) = channel();
    let mut flows: HashMap<(u16, u16), Flow> = HashMap::new();
    let mut tun_buf = vec![0u8; 2048];
    let mut reject_buf: Vec<u8> = Vec::new();

    println!("[VPN] tun2socks 已启动，代理端口 {}", proxy_port);

    while running.load(Ordering::Relaxed) {
        let now_ms = start.elapsed().as_millis() as i64;
        let now = Instant::from_millis(now_ms);

        // 1. 取一个 TUN 包（最多等 5ms，保证重传/定时器能推进）
        if let Some(n) = read_tun(fd, &mut tun_buf, 5) {
            let pkt = &tun_buf[..n];
            if let Some(syn) = parse_syn(pkt) {
                ensure_listener(&mut sockets, &mut flows, &syn);
            } else if build_icmp_port_unreachable(pkt, &mut reject_buf) {
                // 不支持的 UDP 立即拒绝，避免 QUIC 静默超时
                unsafe {
                    libc::write(
                        fd,
                        reject_buf.as_ptr() as *const libc::c_void,
                        reject_buf.len(),
                    );
                }
            }
            device.pending = Some(pkt.to_vec());
        }

        // 2. 让协议栈处理收发包
        iface.poll(now, &mut device, &mut sockets);

        // 3. 代理连接结果 / DNS 结果
        while let Ok(evt) = evt_rx.try_recv() {
            match evt {
                Evt::ProxyReady { key, result } => {
                    if let Some(flow) = flows.get_mut(&key) {
                        match result {
                            Ok(stream) => flow.stream = Some(stream),
                            Err(e) => {
                                eprintln!("[VPN] 目标 {}:{} 连接失败: {}", key.0, key.1, e);
                                sockets.get_mut::<tcp::Socket>(flow.handle).abort();
                            }
                        }
                    }
                }
                Evt::DnsDone { endpoint, payload } => {
                    let sock = sockets.get_mut::<udp::Socket>(dns_handle);
                    let _ = sock.send_slice(&payload, endpoint);
                }
            }
        }

        // 4. 搬运数据
        pump_flows(&mut sockets, &mut flows, &evt_tx, proxy_port);

        // 5. DNS：从 TUN 里取出查询，丢给独立线程走 TCP 上游
        {
            let sock = sockets.get_mut::<udp::Socket>(dns_handle);
            loop {
                match sock.recv() {
                    Ok((payload, meta)) => {
                        let query = payload.to_vec();
                        let endpoint = meta.endpoint;
                        let tx = evt_tx.clone();
                        let port = proxy_port;
                        thread::spawn(move || {
                            if let Some(resp) = dns_over_tcp(port, &query) {
                                let _ = tx.send(Evt::DnsDone {
                                    endpoint,
                                    payload: resp,
                                });
                            }
                        });
                    }
                    Err(_) => break,
                }
            }
        }

        // 6. 再 poll 一次，把刚写入的应答立即发出去
        iface.poll(now, &mut device, &mut sockets);
    }

    println!("[VPN] tun2socks 已停止");
}
