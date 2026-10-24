//! HarmonyOS 客户端的 native 扩展。
//!
//! 目前只保留两类能力：
//! - 混淆参数（`aldux_generate_padding_len`）
//! - VPN 流量处理（`tun2socks`，见 `tun2socks.rs`）
//!
//! smux 多路复用已完全由 ArkTS 侧 `protocol/Smux.ets` 实现，这里不再重复。

pub mod tun2socks;

use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::thread::JoinHandle;

/// 混淆协议
pub mod obfuscation {
    use rand::Rng;

    const MAX_PADDING: usize = 512;

    /// 生成随机填充
    pub fn generate_random_padding() -> Vec<u8> {
        let mut rng = rand::thread_rng();
        let len = rng.gen_range(0..MAX_PADDING);
        let mut padding = vec![0u8; len];
        rng.fill(&mut padding[..]);
        padding
    }
}

/// 简单的 mux 会话骨架（保留给旧 NAPI 接口，实际多路复用由 ArkTS 实现）
pub mod mux {
    use std::collections::HashMap;

    pub struct MuxSession {
        next_stream_id: u32,
        streams: HashMap<u32, Vec<u8>>,
    }

    impl MuxSession {
        pub fn new() -> Self {
            MuxSession {
                next_stream_id: 1,
                streams: HashMap::new(),
            }
        }

        pub fn open_stream(&mut self) -> u32 {
            let id = self.next_stream_id;
            self.next_stream_id += 1;
            self.streams.insert(id, Vec::new());
            id
        }
    }
}

/// 简单的测试函数，返回版本号
#[no_mangle]
pub extern "C" fn aldux_version() -> i32 {
    1
}

/// 测试函数，计算两个数的和
#[no_mangle]
pub extern "C" fn aldux_add(a: i32, b: i32) -> i32 {
    a + b
}

/// 生成随机填充长度（混淆用）
#[no_mangle]
pub extern "C" fn aldux_generate_padding_len() -> i32 {
    obfuscation::generate_random_padding().len() as i32
}

/// 创建 mux 会话
#[no_mangle]
pub extern "C" fn aldux_mux_create() -> *mut mux::MuxSession {
    Box::into_raw(Box::new(mux::MuxSession::new()))
}

/// 打开 mux 流
#[no_mangle]
pub extern "C" fn aldux_mux_open_stream(session: *mut mux::MuxSession) -> u32 {
    if session.is_null() {
        return 0;
    }
    unsafe { &mut *session }.open_stream()
}

/// 释放 mux 会话
#[no_mangle]
pub extern "C" fn aldux_mux_destroy(session: *mut mux::MuxSession) {
    if !session.is_null() {
        unsafe {
            let _ = Box::from_raw(session);
        }
    }
}

// ==================== VPN（TUN）流量处理 ====================

/// VPN 处理器：持有 TUN fd、后台线程和停止标志。
pub struct VpnProcessor {
    fd: i32,
    proxy_port: u16,
    running: Arc<AtomicBool>,
    thread: Mutex<Option<JoinHandle<()>>>,
}

/// 创建 VPN 处理器。
/// `fd` 是 VpnConnection.create 返回的虚拟网卡 fd，
/// `proxy_port` 是 ArkTS 侧本地 SOCKS5/HTTP 代理端口。
#[no_mangle]
pub extern "C" fn aldux_vpn_create(fd: i32, proxy_port: i32) -> *mut VpnProcessor {
    if fd < 0 || proxy_port <= 0 || proxy_port > 65535 {
        return std::ptr::null_mut();
    }
    let processor = VpnProcessor {
        fd,
        proxy_port: proxy_port as u16,
        running: Arc::new(AtomicBool::new(false)),
        thread: Mutex::new(None),
    };
    Box::into_raw(Box::new(processor))
}

/// 启动流量处理（后台线程，不阻塞 UI/扩展线程）。
#[no_mangle]
pub extern "C" fn aldux_vpn_start(processor: *mut VpnProcessor) {
    if processor.is_null() {
        return;
    }
    let p = unsafe { &mut *processor };
    if p.running.load(Ordering::Relaxed) {
        return;
    }
    p.running.store(true, Ordering::Relaxed);
    let fd = p.fd;
    let port = p.proxy_port;
    let running = p.running.clone();
    let handle = std::thread::Builder::new()
        .name("aldux-tun2socks".to_string())
        .spawn(move || tun2socks::run(fd, port, running))
        .ok();
    *p.thread.lock().unwrap() = handle;
}

/// 停止流量处理。
#[no_mangle]
pub extern "C" fn aldux_vpn_stop(processor: *mut VpnProcessor) {
    if processor.is_null() {
        return;
    }
    let p = unsafe { &mut *processor };
    p.running.store(false, Ordering::Relaxed);
    if let Some(handle) = p.thread.lock().unwrap().take() {
        let _ = handle.join();
    }
}

/// 销毁 VPN 处理器。
#[no_mangle]
pub extern "C" fn aldux_vpn_destroy(processor: *mut VpnProcessor) {
    if processor.is_null() {
        return;
    }
    aldux_vpn_stop(processor);
    unsafe {
        let _ = Box::from_raw(processor);
    }
}
