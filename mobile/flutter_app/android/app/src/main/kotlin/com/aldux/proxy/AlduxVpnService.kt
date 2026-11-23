package com.aldux.proxy

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.VpnService
import android.os.Build
import android.os.ParcelFileDescriptor
import android.util.Log

/**
 * Aldux VPN 服务
 *
 * 继承 VpnService，负责：
 * 1. 建立 TUN 虚拟网卡（接管全局流量）
 * 2. 管理前台服务通知
 * 3. 将 TUN fd 传递给 VpnManager（供 Go 核心使用）
 */
class AlduxVpnService : VpnService() {

    companion object {
        /** 前台服务通知渠道 ID */
        const val CHANNEL_ID = "aldux_vpn"
        private const val NOTIFICATION_ID = 1
        private const val TAG = "AlduxVpnService"

        /** Intent Action：启动 VPN */
        const val ACTION_START = "START"
        /** Intent Action：停止 VPN */
        const val ACTION_STOP = "STOP"
    }

    /** TUN 虚拟网卡文件描述符 */
    private var tunInterface: ParcelFileDescriptor? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_START -> startVpn()
            ACTION_STOP -> {
                stopVpn()
                return START_NOT_STICKY
            }
            else -> startVpn()
        }
        // 进程被系统杀掉后不重启：Go 侧连接与转发状态已随进程消失，
        // 重启服务只会留下一个没有转发器的 TUN。
        return START_NOT_STICKY
    }

    /**
     * 启动 VPN
     *
     * 流程：
     * 1. 创建前台通知
     * 2. 建立 TUN 虚拟网卡（接管所有流量）
     * 3. 将 fd 传递给 VpnManager（供 Go 核心通过 FFI 读取）
     */
    private fun startVpn() {
        // 注册服务实例到 VpnManager
        VpnManager.setService(this)

        // 创建前台通知并启动前台服务
        createNotificationChannel()
        val notification = buildNotification("Aldux Proxy VPN 运行中")
        startForegroundCompat(notification)

        try {
            // 建立 TUN 虚拟网卡
            val builder = Builder()
            builder.setSession("Aldux Proxy VPN")
            builder.addAddress("10.0.0.2", 24)       // VPN 虚拟 IP
            builder.addRoute("0.0.0.0", 0)            // 接管所有流量
            builder.addDnsServer("8.8.8.8")           // DNS 服务器
            builder.setMtu(1500)                      // MTU

            // 关键：把本应用排除在 VPN 之外。
            // 否则 Go 核心到 manager / 节点的 TCP 连接也会被路由回自己的 TUN，
            // 形成回环，导致节点连不上、流量全部黑洞。
            try {
                builder.addDisallowedApplication(packageName)
            } catch (e: Exception) {
                Log.w(TAG, "排除本应用失败: ${e.message}")
            }

            tunInterface = builder.establish()

            if (tunInterface == null) {
                Log.e(TAG, "TUN 建立失败")
                VpnManager.onVpnError("TUN 建立失败")
                stopForegroundCompat()
                stopSelf()
                return
            }

            // 从 ParcelFileDescriptor 中分离 fd
            // 这样 fd 的所有权将转移给 Go 核心，由 Go 核心负责关闭
            val fd = tunInterface?.detachFd() ?: -1
            Log.i(TAG, "TUN 已建立, fd: $fd")

            // 将 fd 传递给 VpnManager（单例，供 Go 核心通过 FFI 读取）
            VpnManager.onTunEstablished(fd)

        } catch (e: Exception) {
            Log.e(TAG, "VPN 启动错误: ${e.message}", e)
            VpnManager.onVpnError(e.message ?: "未知错误")
            stopForegroundCompat()
            stopSelf()
        }
    }

    /**
     * 停止 VPN
     *
     * 清理 TUN 网卡资源并停止前台服务
     * 注意：fd 已 detach 给 Go 核心，由 Go 核心负责关闭
     */
    fun stopVpn() {
        Log.i(TAG, "正在停止 VPN...")

        // fd 已 detach 给 Go 核心，这里不关闭 fd
        tunInterface = null

        VpnManager.onVpnStopped()
        stopForegroundCompat()
        stopSelf()
    }

    /**
     * 创建通知渠道（Android 8.0+ 需要）
     */
    private fun createNotificationChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val channel = NotificationChannel(
                CHANNEL_ID,
                "Aldux VPN 服务",
                NotificationManager.IMPORTANCE_LOW
            ).apply {
                description = "Aldux Proxy VPN 服务运行通知"
                setShowBadge(false)
            }
            val manager = getSystemService(NotificationManager::class.java)
            manager.createNotificationChannel(channel)
        }
    }

    /**
     * 构建前台服务通知
     */
    private fun buildNotification(text: String): Notification {
        val intent = Intent(this, MainActivity::class.java)
        val flags =
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) PendingIntent.FLAG_IMMUTABLE else 0
        val pendingIntent = PendingIntent.getActivity(this, 0, intent, flags)

        val builder =
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                Notification.Builder(this, CHANNEL_ID)
            } else {
                @Suppress("DEPRECATION")
                Notification.Builder(this)
            }

        return builder
            .setContentTitle("Aldux Proxy")
            .setContentText(text)
            .setSmallIcon(android.R.drawable.ic_lock_lock)
            .setContentIntent(pendingIntent)
            .setOngoing(true)
            .build()
    }

    /**
     * 兼容方式启动前台服务
     * Android 14+（API 34）需要指定 foregroundServiceType
     */
    private fun startForegroundCompat(notification: Notification) {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(
                NOTIFICATION_ID,
                notification,
                ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE
            )
        } else {
            startForeground(NOTIFICATION_ID, notification)
        }
    }

    /**
     * 兼容方式停止前台服务
     */
    private fun stopForegroundCompat() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
            stopForeground(STOP_FOREGROUND_REMOVE)
        } else {
            @Suppress("DEPRECATION")
            stopForeground(true)
        }
    }

    override fun onDestroy() {
        super.onDestroy()
        Log.i(TAG, "VPN 服务销毁")
        tunInterface = null
        VpnManager.setService(null)
        VpnManager.onVpnStopped()
    }

    /**
     * VPN 权限被系统撤销时调用
     * 例如用户在系统设置中取消了 VPN 授权
     */
    override fun onRevoke() {
        Log.w(TAG, "VPN 权限被撤销")
        stopVpn()
    }
}
