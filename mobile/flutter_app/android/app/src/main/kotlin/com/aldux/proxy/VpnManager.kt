package com.aldux.proxy

import android.content.Context
import android.content.Intent
import android.os.Build
import android.util.Log

/**
 * VPN 管理器（单例模式）
 *
 * 职责：
 * 1. 管理 VpnService 实例
 * 2. 管理 TUN fd（作为 Android 与 Go 核心之间的桥梁）
 * 3. 提供启动/停止 VPN 的方法
 * 4. 管理 VPN 状态回调
 *
 * fd 传递流程：
 * VpnService.establish() -> detachFd() -> VpnManager.tunFd
 * -> MethodChannel 回调 -> Flutter -> Go FFI StartVPN(fd)
 */
object VpnManager {

    private const val TAG = "VpnManager"

    /**
     * VPN 状态回调接口
     * 由 MainActivity 实现，将事件转发给 Flutter
     */
    interface VpnCallback {
        /** VPN 已启动，fd 为 TUN 文件描述符 */
        fun onVpnStarted(fd: Int)
        /** VPN 已停止 */
        fun onVpnStopped()
        /** VPN 发生错误 */
        fun onVpnError(message: String)
    }

    /** TUN 文件描述符（-1 表示未建立） */
    @Volatile
    var tunFd: Int = -1
        private set

    /** VpnService 实例 */
    @Volatile
    var vpnService: AlduxVpnService? = null
        private set

    /** VPN 是否正在运行 */
    @Volatile
    var isRunning: Boolean = false
        private set

    /** VPN 状态回调 */
    @Volatile
    var callback: VpnCallback? = null

    /**
     * 启动 VPN 服务
     * @param context 上下文（通常是 MainActivity）
     */
    fun startVPN(context: Context) {
        Log.i(TAG, "启动 VPN 服务...")
        val intent = Intent(context, AlduxVpnService::class.java)
        intent.action = AlduxVpnService.ACTION_START
        // 8.0+ 必须走 startForegroundService，否则服务在后台会被直接拒绝
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            context.startForegroundService(intent)
        } else {
            context.startService(intent)
        }
    }

    /**
     * 停止 VPN 服务
     */
    fun stopVPN() {
        Log.i(TAG, "停止 VPN 服务...")
        vpnService?.stopVpn()
    }

    /**
     * TUN 网卡已建立
     * 由 AlduxVpnService 调用，将 fd 传递给管理器
     * @param fd TUN 文件描述符
     */
    fun onTunEstablished(fd: Int) {
        tunFd = fd
        isRunning = true
        Log.i(TAG, "TUN 已建立, fd: $fd")
        callback?.onVpnStarted(fd)
    }

    /**
     * VPN 已停止
     * 由 AlduxVpnService 调用
     */
    fun onVpnStopped() {
        tunFd = -1
        isRunning = false
        Log.i(TAG, "VPN 已停止")
        callback?.onVpnStopped()
    }

    /**
     * VPN 发生错误
     * @param message 错误信息
     */
    fun onVpnError(message: String) {
        Log.e(TAG, "VPN 错误: $message")
        callback?.onVpnError(message)
    }

    /**
     * 设置 VpnService 实例
     * @param service VpnService 实例（null 表示服务已销毁）
     */
    fun setService(service: AlduxVpnService?) {
        vpnService = service
    }

    /**
     * 重置 VPN 状态
     *
     * 用于「网络检查 → 一键修复」：确保停止后 fd / 运行标记 / 服务引用
     * 全部回到初始值，不会残留一个指向已关闭 TUN 的 fd。
     */
    fun reset() {
        tunFd = -1
        isRunning = false
        vpnService = null
        Log.i(TAG, "VPN 状态已重置")
    }

    /**
     * 获取 VPN 状态
     * @return "running" 或 "stopped"
     */
    fun getStatus(): String {
        return if (isRunning) "running" else "stopped"
    }
}
