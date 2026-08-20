package com.aldux.proxy

import android.content.Intent
import android.net.VpnService
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.EventChannel
import io.flutter.plugin.common.MethodChannel
import mobilecore.Coreclient
import mobilecore.Mobileloginresult
import mobilecore.Mobilenodeinfo
import mobilecore.Statuscallback
import mobilecore.Logcallback

/**
 * Flutter 主 Activity
 * 处理 Flutter ↔ Android 原生 ↔ Go 核心 三层通信
 *
 * MethodChannel: "aldux_proxy/vpn" - 接收 Flutter 调用，转发给 Go 核心
 * EventChannel: "aldux_proxy/vpn/events" - 向 Flutter 推送状态和流量更新
 */
class MainActivity : FlutterActivity() {

    companion object {
        private const val CHANNEL = "aldux_proxy/vpn"
        private const val EVENT_CHANNEL = "aldux_proxy/vpn/events"
        private const val VPN_PERMISSION_REQUEST_CODE = 1001
    }

    private lateinit var channel: MethodChannel
    private lateinit var eventChannel: EventChannel
    private var eventSink: EventChannel.EventSink? = null

    /** Go 核心客户端实例 */
    private var coreClient: Coreclient? = null

    /** 等待 VPN 权限请求结果 */
    private var pendingResult: MethodChannel.Result? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)

        // 设置 MethodChannel
        channel = MethodChannel(flutterEngine.dartExecutor.binaryMessenger, CHANNEL)
        channel.setMethodCallHandler { call, result ->
            when (call.method) {
                // ==================== 认证相关 ====================
                "login" -> {
                    val managerAddr = call.argument<String>("managerAddr") ?: ""
                    val username = call.argument<String>("username") ?: ""
                    val password = call.argument<String>("password") ?: ""
                    try {
                        ensureCoreClient(managerAddr)
                        val loginResult = coreClient!!.login(username, password)
                        result.success(loginResultToMap(loginResult))
                    } catch (e: Exception) {
                        result.error("LOGIN_FAILED", e.message, null)
                    }
                }

                "loginWithToken" -> {
                    val managerAddr = call.argument<String>("managerAddr") ?: ""
                    val token = call.argument<String>("token") ?: ""
                    try {
                        ensureCoreClient(managerAddr)
                        val loginResult = coreClient!!.loginWithToken(token)
                        result.success(loginResultToMap(loginResult))
                    } catch (e: Exception) {
                        result.error("TOKEN_AUTH_FAILED", e.message, null)
                    }
                }

                // ==================== 节点相关 ====================
                "getNodes" -> {
                    try {
                        val nodes = coreClient?.getNodes() ?: emptyArray<Mobilenodeinfo>()
                        result.success(nodesToList(nodes))
                    } catch (e: Exception) {
                        result.error("GET_NODES_FAILED", e.message, null)
                    }
                }

                "connectNode" -> {
                    val nodeId = call.argument<String>("nodeId") ?: ""
                    try {
                        coreClient?.connectNode(nodeId)
                        result.success(true)
                    } catch (e: Exception) {
                        result.error("CONNECT_FAILED", e.message, null)
                    }
                }

                "disconnect" -> {
                    try {
                        coreClient?.disconnect()
                        result.success(true)
                    } catch (e: Exception) {
                        result.error("DISCONNECT_FAILED", e.message, null)
                    }
                }

                // ==================== VPN 相关 ====================
                "startVPN" -> {
                    // 先请求 VPN 权限，权限通过后 Android 创建 TUN，
                    // 然后调用 Go 核心的 startVPN(fd)
                    pendingResult = result
                    requestVpnPermission()
                }

                "stopVPN" -> {
                    try {
                        coreClient?.stopVPN()
                        VpnManager.stopVPN()
                        result.success(true)
                    } catch (e: Exception) {
                        result.error("STOP_VPN_FAILED", e.message, null)
                    }
                }

                "getStats" -> {
                    try {
                        val stats = coreClient?.getStats()
                        if (stats != null) {
                            val map = HashMap<String, Any>()
                            map["totalUpload"] = stats.totalUpload
                            map["totalDownload"] = stats.totalDownload
                            map["isActive"] = stats.isActive
                            result.success(map)
                        } else {
                            result.success(null)
                        }
                    } catch (e: Exception) {
                        result.error("GET_STATS_FAILED", e.message, null)
                    }
                }

                else -> result.notImplemented()
            }
        }

        // 设置 EventChannel（向 Flutter 推送状态/流量更新）
        eventChannel = EventChannel(flutterEngine.dartExecutor.binaryMessenger, EVENT_CHANNEL)
        eventChannel.setStreamHandler(object : EventChannel.StreamHandler {
            override fun onListen(arguments: Any?, sink: EventChannel.EventSink?) {
                eventSink = sink
            }
            override fun onCancel(arguments: Any?) {
                eventSink = null
            }
        })

        // 设置 VPN 状态回调（Android VpnService 层）
        VpnManager.callback = object : VpnManager.VpnCallback {
            override fun onVpnStarted(fd: Int) {
                // TUN fd 已就绪，调用 Go 核心启动 VPN
                try {
                    coreClient?.startVPN(fd.toLong())
                    runOnUiThread {
                        val event = HashMap<String, Any>()
                        event["type"] = "vpnStarted"
                        event["fd"] = fd
                        eventSink?.success(event)
                    }
                } catch (e: Exception) {
                    runOnUiThread {
                        val event = HashMap<String, Any>()
                        event["type"] = "vpnError"
                        event["error"] = e.message ?: "Go 核心 startVPN 失败"
                        eventSink?.success(event)
                    }
                }
            }

            override fun onVpnStopped() {
                runOnUiThread {
                    val event = HashMap<String, Any>()
                    event["type"] = "vpnStopped"
                    eventSink?.success(event)
                }
            }

            override fun onVpnError(message: String) {
                runOnUiThread {
                    val event = HashMap<String, Any>()
                    event["type"] = "vpnError"
                    event["error"] = message
                    eventSink?.success(event)
                }
            }
        }
    }

    /**
     * 确保 Go 核心客户端已创建
     */
    private fun ensureCoreClient(managerAddr: String) {
        if (coreClient == null) {
            coreClient = Coreclient.newClient(managerAddr)
            // 设置 Go 核心的状态和日志回调
            coreClient!!.setCallbacks(
                object : Statuscallback {
                    override fun onStatusChanged(status: String) {
                        runOnUiThread {
                            val event = HashMap<String, Any>()
                            event["type"] = "status"
                            event["status"] = status
                            eventSink?.success(event)
                        }
                    }
                    override fun onTrafficUpdate(upload: Long, download: Long) {
                        runOnUiThread {
                            val event = HashMap<String, Any>()
                            event["type"] = "traffic"
                            event["upload"] = upload
                            event["download"] = download
                            eventSink?.success(event)
                        }
                    }
                },
                object : Logcallback {
                    override fun onLog(level: String, message: String) {
                        runOnUiThread {
                            val event = HashMap<String, Any>()
                            event["type"] = "log"
                            event["level"] = level
                            event["message"] = message
                            eventSink?.success(event)
                        }
                    }
                }
            )
        }
    }

    /**
     * 请求 VPN 权限
     */
    private fun requestVpnPermission() {
        val intent = VpnService.prepare(this)
        if (intent != null) {
            startActivityForResult(intent, VPN_PERMISSION_REQUEST_CODE)
        } else {
            startVpnService()
        }
    }

    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode == VPN_PERMISSION_REQUEST_CODE) {
            if (resultCode == RESULT_OK) {
                startVpnService()
            } else {
                pendingResult?.error("PERMISSION_DENIED", "VPN 权限被拒绝", null)
                pendingResult = null
            }
        }
    }

    /**
     * 启动 VPN 服务
     */
    private fun startVpnService() {
        VpnManager.startVPN(this)
        pendingResult?.success(true)
        pendingResult = null
    }

    // ==================== 数据转换工具方法 ====================

    /** 将 Go 登录结果转为 Map */
    private fun loginResultToMap(result: Mobileloginresult): Map<String, Any> {
        val map = HashMap<String, Any>()
        map["token"] = result.token
        map["expiresAt"] = result.expiresAt

        val user = result.user
        if (user != null) {
            val userMap = HashMap<String, Any>()
            userMap["id"] = user.id
            userMap["username"] = user.username
            userMap["email"] = user.email
            userMap["trafficTotal"] = user.trafficTotal
            userMap["trafficUsed"] = user.trafficUsed
            userMap["enabled"] = user.enabled
            userMap["expiresAt"] = user.expiresAt
            map["user"] = userMap
        }

        val nodes = result.nodes
        if (nodes != null) {
            map["nodes"] = nodesToList(nodes)
        }

        return map
    }

    /** 将 Go 节点数组转为 List<Map> */
    private fun nodesToList(nodes: Array<Mobilenodeinfo>): List<Map<String, Any>> {
        val list = ArrayList<Map<String, Any>>()
        for (node in nodes) {
            val map = HashMap<String, Any>()
            map["id"] = node.id
            map["name"] = node.name
            map["address"] = node.address
            map["port"] = node.port
            map["location"] = node.location
            map["status"] = node.status
            list.add(map)
        }
        return list
    }

    override fun onDestroy() {
        VpnManager.callback = null
        coreClient?.disconnect()
        eventSink = null
        super.onDestroy()
    }
}
