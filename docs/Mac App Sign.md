# macOS 应用正式分发完整指南：从 Ad-Hoc 测试到公证发布

**适用对象**：Electron + Go 混合架构的 macOS 应用开发者（如代理工具、VPN 客户端）  
**目标**：理解并完成从本地自测包到可对外分发的正式 macOS `.dmg` 或 `.app` 的全流程

---

## 一、核心概念速览（必读）

| 术语 | 含义 | 是否必需（正式分发） |
|------|------|----------------------|
| **Ad-Hoc 签名** | 使用本地生成的临时证书（或 `-` 签名）对应用签名，仅限本机运行 | ❌ 不可对外 |
| **Developer ID 证书** | Apple 开发者计划颁发的身份证书，用于标识开发者 | ✅ 必需 |
| **Team ID** | 开发者团队唯一标识，嵌入签名中 | ✅ 必需 |
| **Hardened Runtime** | 运行时保护机制（防注入、防内存破坏） | ✅ 强制（自 macOS 10.14.5+） |
| **Entitlements** | 应用声明需要访问的系统权限（如网络、文件、VPN） | ✅ 必需 |
| **Apple 公证（Notarization）** | Apple 自动扫描恶意代码并颁发“通过”票据 | ✅ 强制（自 macOS 10.15+） |
| **Gatekeeper** | macOS 安全策略，阻止未签名或未公证应用运行 | ✅ 需通过公证规避 |
| **Network Extension** | macOS 系统级 VPN/防火墙扩展框架（需特殊 entitlement） | ⚠️ 仅全局 VPN 需要 |

---

## 二、你的当前状态 vs 正式分发目标

| 当前状态（开发测试包） | 正式分发要求 |
|------------------------|--------------|
| 临时签名（无 Team ID） | Developer ID Application 证书 |
| 未硬化运行时 | Hardened Runtime 开启 |
| 无 entitlements 文件 | 明确声明所有权限（如 `com.apple.security.network.client`） |
| 未经公证 | 必须通过 `notarytool` 提交并公证 |
| 用户会看到“无法验证开发者” | 用户双击即可安装，无警告 |
| 仅支持系统代理（HTTP/SOCKS） | 若需全局 VPN，必须添加 NEPacketTunnelProvider 扩展 |

---

## 三、正式分发的前置条件（必须完成）

### 1. 注册 Apple Developer Program
- 访问 [developer.apple.com/programs](https://developer.apple.com/programs)
- 年费：**99 美元**（个人）或 **299 美元**（公司）
- 注册后获得 **Team ID**（可在 Member Center 查看）

### 2. 生成并导出 Developer ID 证书
- 在 **Keychain Access** → 证书助理 → 从证书颁发机构请求证书
- 登录 [Apple Developer Portal](https://developer.apple.com/account)，创建 **Developer ID Application** 证书
- 下载并安装到钥匙串，然后导出为 `.p12` 文件（含私钥）

```bash
# 导出为 p12（需设置密码）
openssl pkcs12 -export -in developer_id.cer -inkey private.key -out developer_id.p12
```

> ⚠️ 该 `.p12` 文件及其密码**绝不可提交到 Git**，建议通过环境变量传入构建流程。

---

## 四、签名与硬化运行时配置（针对 Electron + Go 混合应用）

### 4.1 创建 Entitlements 文件（PLIST）

位置示例：`desktop/build/entitlements.mac.plist`

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>com.apple.security.cs.allow-unsigned-executable-memory</key>
    <true/>
    <key>com.apple.security.network.client</key>
    <true/>
    <key>com.apple.security.files.user-selected.read-write</key>
    <true/>
    <key>com.apple.security.device.audio-input</key>
    <false/>
</dict>
</plist>
```

> 若使用 **Network Extension**，需额外添加：
> ```xml
> <key>com.apple.developer.networking.networkextension</key>
> <array>
>     <string>packet-tunnel-provider</string>
> </array>
> ```

### 4.2 配置 Electron Builder 签名环境

在 `.env` 或 CI 脚本中：

```bash
export CSC_LINK="/absolute/path/to/developer_id.p12"
export CSC_KEY_PASSWORD="your-p12-password"
export CSC_NAME="Developer ID Application: Your Name (TEAMID)"
```

在 `package.json` 或 `electron-builder.yml` 中指定：

```yaml
mac:
  target: ["dmg", "zip"]
  entitlements: "build/entitlements.mac.plist"
  hardenedRuntime: true
  gatekeeperAssess: false
  provisioningProfile: "embedded.provisionprofile"  # 仅 Network Extension 需要
```

### 4.3 多组件签名（Go backend / client / Extension）

如果你的应用包含多个可执行体（如 Go 二进制、Helper 工具、Extension），**每个都必须独立签名**。Electron Builder 可通过 `extraFiles` 和 `postBuild` 脚本实现：

```bash
# 示例：手动签名 Go 二进制
codesign --force --sign "$CSC_NAME" --entitlements build/entitlements.helper.plist ./dist/mac/Aldux\ Proxy.app/Contents/Resources/go-backend
```

> Extension 必须使用 **`embedded.provisionprofile`**（从 Developer Portal 下载），且签名命令需加 `--entitlements` 和 `--options runtime`。

---

## 五、Apple 公证（Notarization）完整流程

### 5.1 生成 App-Specific Password 或 Keychain Profile

推荐使用 `notarytool` 配合 keychain profile：

```bash
xcrun notarytool store-credentials "aldux-notary" \
  --apple-id "your@email.com" \
  --team-id "TEAMID" \
  --password "app-specific-password"
```

### 5.2 提交公证

```bash
xcrun notarytool submit "Aldux Proxy-1.0.0-arm64.dmg" \
  --keychain-profile "aldux-notary" \
  --wait
```

成功后输出类似：`status: Accepted`

### 5.3 粘合公证票据（Staple）

```bash
xcrun stapler staple "Aldux Proxy-1.0.0-arm64.dmg"
```

此步骤将公证票据嵌入 DMG，使得**离线环境**也能通过 Gatekeeper 验证。

---

## 六、正式分发的验证清单（必须逐项通过）

### 6.1 本地验证命令

```bash
# 验证签名完整性
codesign --verify --deep --strict --verbose=2 "Aldux Proxy.app"

# 验证公证状态
spctl --assess --type open --context context:primary "Aldux Proxy.app"
```

### 6.2 在**全新 Mac（无开发工具）** 上测试

- 下载 DMG → 拖入 `/Applications`
- 双击启动 → 首次权限弹窗应正常
- 卸载并重装 → 确认无残留配置冲突
- 系统代理切换 → 检查网络流量是否按预期路由
- **若含 Network Extension**：需验证 VPN 连接建立、断开、系统流量转发

---

## 七、系统代理 vs 全局 VPN（Network Extension）工程差异

| 功能 | 系统代理（当前） | 全局 VPN（需要扩展） |
|------|------------------|----------------------|
| 实现方式 | Electron 设置系统网络代理（PAC/手动） | NEPacketTunnelProvider（内核级隧道） |
| 权限声明 | `com.apple.security.network.client` | `com.apple.developer.networking.networkextension` + `packet-tunnel-provider` |
| 签名要求 | 仅主 App 签名 | 主 App + Extension 各自签名（需同一 Team ID） |
| 额外配置 | 无 | Provisioning Profile + App Groups（共享配置） |
| 用户感知 | 部分应用（如 Chrome）遵循系统代理 | 所有应用流量强制进入隧道（含 UDP/ICMP） |

### 7.1 如果目标是全局 VPN，下一步工程动作

1. 在 Xcode 中新建 **Network Extension Target**（类型：Packet Tunnel）
2. 实现 `NEPacketTunnelProvider` 子类（Go 可通过 cgo 或 socket 与 Extension 通信）
3. 在 Developer Portal 中为 App ID 开启 **Network Extension** 能力
4. 下载并嵌入 **`embedded.provisionprofile`** 到 Extension
5. 主 App 和 Extension 共享同一个 **App Groups**（用于传递配置或状态）

---

## 八、推荐实施顺序（路线图）

| 阶段 | 任务 | 产出 |
|------|------|------|
| **阶段 1** | 注册 Apple Developer Program | Team ID |
| **阶段 2** | 生成 Developer ID 证书并导出 p12 | 签名材料 |
| **阶段 3** | 为当前系统代理版配置 entitlements + 硬化运行时 | 可签名的配置文件 |
| **阶段 4** | 使用 Electron Builder 完成签名 + 构建 DMG | 签名 DMG |
| **阶段 5** | 提交公证并 staple | 正式可分发 DMG |
| **阶段 6** | 在纯净 Mac 上执行完整安装测试 | 验证通过报告 |
| **阶段 7（可选）** | 创建 Network Extension 工程，配置 App Groups/Provisioning Profile | 全局 VPN 版本 |
| **阶段 8（可选）** | 为 Extension 单独签名、公证，更新主 App 打包流程 | 含 VPN 的正式包 |

---

## 九、常见错误与解决

| 错误提示 | 原因 | 解决方案 |
|----------|------|----------|
| `The application is not signed` | 未使用 Developer ID 证书 | 检查 `CSC_NAME` 和证书有效性 |
| `Hardened Runtime is not enabled` | 缺少 `--options runtime` | 在 builder 配置中开启 `hardenedRuntime: true` |
| `The binary is not notarized` | 未提交公证或未 staple | 执行 `notarytool submit` + `stapler` |
| `Network Extension entitlement not found` | App ID 未配置 Extension 能力 | 在 Developer Portal 开启并重新生成 Provisioning Profile |
| `Extension and app have different Team IDs` | 签名证书不一致 | 确保所有组件使用同一个 Developer ID 证书 |

---

## 十、结论与最终提醒

> **你的当前 DMG 是“开发测试包”，无法对外分发。**  
> 要将它变为正式 macOS 包，你必须完成：  
> **Apple Developer 注册 → Developer ID 证书 → Hardened Runtime + Entitlements → 公证 → 验证**。  
>  
> 若你的产品定位是“全局 VPN”，则在上述基础上，还必须额外集成 **NEPacketTunnelProvider** 并进行单独签名与公证。

**关键原则**：
- 私钥和密码永远不进入版本控制
- 每个二进制组件都必须签名（包括 Go 后端和 Extension）
- 公证是 Gatekeeper 信任的前提，不是可选项
- 正式发布前，必须在一台从未开发过的 Mac 上进行全流程安装测试

---

如果你已经准备好进入阶段 4（Electron Builder 签名配置），我可以为你提供具体的 `electron-builder.yml` 和 CI（如 GitHub Actions）示例脚本。如果需要，请告诉我你的构建环境和目标架构（Intel / Apple Silicon）。