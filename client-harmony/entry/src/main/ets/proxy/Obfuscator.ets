export interface Obfuscator {
  // 混淆数据：把原始数据伪装成其他协议
  obfuscate(data: ArrayBuffer): ArrayBuffer;
  
  // 解混淆：把伪装的数据还原成原始数据
  deobfuscate(data: ArrayBuffer): ArrayBuffer;
}

// HTTP 混淆协议：把数据伪装成 HTTP 请求/响应
export class HttpObfuscator implements Obfuscator {
  obfuscate(data: ArrayBuffer): ArrayBuffer {
    // 把原始数据放在 HTTP 请求体里
    const header = `POST /api/v1/data HTTP/1.1\r\nHost: www.aldus.cn\r\nContent-Length: ${data.byteLength}\r\nContent-Type: application/octet-stream\r\n\r\n`;
    const headerBytes = new TextEncoder().encode(header);
    
    const combined = new Uint8Array(headerBytes.byteLength + data.byteLength);
    combined.set(headerBytes, 0);
    combined.set(new Uint8Array(data), headerBytes.byteLength);
    
    return combined.buffer;
  }

  deobfuscate(data: ArrayBuffer): ArrayBuffer {
    // 从 HTTP 请求体里提取原始数据
    const view = new Uint8Array(data);
    const text = new TextDecoder().decode(view);
    
    // 找到 \r\n\r\n 的位置
    const sepIndex = text.indexOf('\r\n\r\n');
    if (sepIndex === -1) {
      return data; // 不是 HTTP 格式，直接返回
    }
    
    // 提取 body
    const bodyStart = sepIndex + 4;
    const bodyBytes = view.slice(bodyStart);
    
    return bodyBytes.buffer;
  }
}

// TLS 混淆协议：把数据伪装成 TLS 握手
export class TlsObfuscator implements Obfuscator {
  obfuscate(data: ArrayBuffer): ArrayBuffer {
    // 简化实现：在前面加 TLS 记录头
    // 格式：[type(1字节=0x16)] [version(2字节=0x0303)] [length(2字节)] [data]
    const header = new Uint8Array(5);
    header[0] = 0x16; // Handshake
    header[1] = 0x03; // TLS 1.0
    header[2] = 0x03; // TLS 1.2
    new DataView(header.buffer).setUint16(3, data.byteLength);
    
    const combined = new Uint8Array(5 + data.byteLength);
    combined.set(header, 0);
    combined.set(new Uint8Array(data), 5);
    
    return combined.buffer;
  }

  deobfuscate(data: ArrayBuffer): ArrayBuffer {
    // 简化实现：去掉 TLS 记录头
    if (data.byteLength < 5) {
      return data;
    }
    
    const view = new Uint8Array(data);
    if (view[0] !== 0x16) {
      return data; // 不是 TLS 格式，直接返回
    }
    
    const length = new DataView(data).getUint16(3);
    const bodyStart = 5;
    const bodyEnd = Math.min(bodyStart + length, data.byteLength);
    
    return data.slice(bodyStart, bodyEnd);
  }
}

// 不混淆
export class NoObfuscator implements Obfuscator {
  obfuscate(data: ArrayBuffer): ArrayBuffer {
    return data;
  }

  deobfuscate(data: ArrayBuffer): ArrayBuffer {
    return data;
  }
}

// 混淆协议工厂
export class ObfuscatorFactory {
  static create(type: string): Obfuscator {
    switch (type) {
      case 'http':
        return new HttpObfuscator();
      case 'tls':
        return new TlsObfuscator();
      default:
        return new NoObfuscator();
    }
  }
}
