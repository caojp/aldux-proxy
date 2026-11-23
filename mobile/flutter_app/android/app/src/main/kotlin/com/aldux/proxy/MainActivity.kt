package com.aldux.proxy

import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.VpnService
import android.os.Build
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.EventChannel
import io.flutter.plugin.common.MethodChannel
import mobilecore.mobile_core.CoreClient
import mobilecore.mobile_core.LogCallback
import mobilecore.mobile_core.MobileLoginResult
import mobilecore.mobile_core.MobileUserInfo
import mobilecore.mobile_core.Mobile_core
import mobilecore.mobile_core.StatusCallback
import org.json.JSONArray
import java.io.File
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors

/**
 * Flutter 主 Activity
 * 处理 Flutter ↔ Android 原生 ↔ Go 核心 三层通信
 *
 * MethodChannel: "aldux_proxy/vpn" - 接收 Flutter 调用，转发给 Go 核心
 * EventChannel: "aldux_proxy/vpn/events" - 向 Flutter 推送状态和流量更新
 *
 * 约束：Go 核心的调用都是阻塞式网络操作，一律串行投递到 goExecutor，
 * 结果再切换回主线程回传，避免 NetworkOnMainThreadException 与 ANR。
 */
class MainActivity : FlutterActivity() {

    companion object {
        private const val CHANNEL = "aldux_proxy/vpn"
        private const val EVENT_CHANNEL = "aldux_proxy/vpn/events"
        private const val VPN_PERMISSION_REQUEST_CODE = 1001

        /**
         * Go 核心客户端放在伴生对象里：Activity 因旋转/重建被销毁后
         * 已建立的节点连接与 VPN 不能跟着丢，重进界面仍可继续操作。
         */
        @Volatile
        private var coreClient: CoreClient? = null

        @Volatile
        private var coreManagerAddr: String? = null
    }

    private lateinit var channel: MethodChannel
    private lateinit var eventChannel: EventChannel
    private var eventSink: EventChannel.EventSink? = null

    /** 串行执行 Go 调用，保证同一时刻只有一个阻塞式 FFI 调用 */
    private val goExecutor: ExecutorService = Executors.newSingleThreadExecutor()

    /** startVPN 的等待回调：TUN 建立且 Go 启动成功后才回传 */
    @Volatile
    private var pendingResult: MethodChannel.Result? = null

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)

        channel = MethodChannel(flutterEngine.dartExecutor.binaryMessenger, CHANNEL)
        channel.setMethodCallHandler { call, result ->
            when (call.method) {
                // ==================== 认证相关 ====================
                "login" -> {
                    val managerAddr = call.argument<String>("managerAddr") ?: ""
                    val username = call.argument<String>("username") ?: ""
                    val password = call.argument<String>("password") ?: ""
                    runOnGoThread("LOGIN_FAILED", result) {
                        loginResultToMap(ensureCoreClient(managerAddr).login(username, password))
                    }
                }

                "loginWithToken" -> {
                    val managerAddr = call.argument<String>("managerAddr") ?: ""
                    val token = call.argument<String>("token") ?: ""
                    runOnGoThread("TOKEN_AUTH_FAILED", result) {
                        loginResultToMap(ensureCoreClient(managerAddr).loginWithToken(token))
                    }
                }

                // ==================== 滑块验证码 ====================
                "getCaptcha" -> {
                    val managerAddr = call.argument<String>("managerAddr") ?: ""
                    runOnGoThread("CAPTCHA_FAILED", result) {
                        val captcha = ensureCoreClient(managerAddr).getCaptcha()
                        hashMapOf<String, Any>(
                            "captchaId" to captcha.captchaID,
                            "background" to captcha.background,
                            "slider" to captcha.slider,
                            "sliderX" to captcha.sliderX,
                            "sliderY" to captcha.sliderY,
                            "sliderWidth" to captcha.sliderWidth,
                            "sliderHeight" to captcha.sliderHeight,
                        )
                    }
                }

                "verifyCaptcha" -> {
                    val managerAddr = call.argument<String>("managerAddr") ?: ""
                    val captchaId = call.argument<String>("captchaId") ?: ""
                    val sliderX = (call.argument<Number>("sliderX") ?: 0).toInt()
                    runOnGoThread("CAPTCHA_VERIFY_FAILED", result) {
                        ensureCoreClient(managerAddr).verifyCaptcha(captchaId, sliderX)
                    }
                }

                "loginWithCaptcha" -> {
                    val managerAddr = call.argument<String>("managerAddr") ?: ""
                    val username = call.argument<String>("username") ?: ""
                    val password = call.argument<String>("password") ?: ""
                    val captchaToken = call.argument<String>("captchaToken") ?: ""
                    runOnGoThread("LOGIN_FAILED", result) {
                        loginResultToMap(
                            ensureCoreClient(managerAddr)
                                .loginWithCaptcha(username, password, captchaToken)
                        )
                    }
                }

                // ==================== 账户 ====================
                "getProfile" -> runOnGoThread("PROFILE_FAILED", result) {
                    userInfoToMap(requireClient().getProfile())
                }

                "changePassword" -> {
                    val oldPassword = call.argument<String>("oldPassword") ?: ""
                    val newPassword = call.argument<String>("newPassword") ?: ""
                    runOnGoThread("CHANGE_PASSWORD_FAILED", result) {
                        requireClient().changePassword(oldPassword, newPassword)
                        true
                    }
                }

                "checkAppUpdate" -> {
                    val managerAddr = call.argument<String>("managerAddr") ?: ""
                    val currentVersion = call.argument<String>("currentVersion") ?: "1.0.0"
                    runOnGoThread("UPDATE_CHECK_FAILED", result) {
                        ensureCoreClient(managerAddr).checkAppUpdate(currentVersion)
                    }
                }

                // ==================== 网络探测 ====================
                "probe" -> runOnGoThread("PROBE_FAILED", result) {
                    val client = requireClient()
                    hashMapOf<String, Any>(
                        "tunnel" to client.probeTunnel(),
                        "dns" to client.probeDNS("www.baidu.com"),
                        "localProxy" to client.probeLocalProxy(),
                    )
                }

                "networkCheck" -> runOnGoThread("NETWORK_CHECK_FAILED", result) {
                    runNativeNetworkCheck()
                }

                "repairNetwork" -> runOnGoThread("NETWORK_REPAIR_FAILED", result) {
                    repairNetworkNow()
                }

                "getAppVersion" -> {
                    try {
                        val info = packageManager.getPackageInfo(packageName, 0)
                        result.success(info.versionName ?: "1.0.0")
                    } catch (t: Throwable) {
                        result.success("1.0.0")
                    }
                }

                "exportLogs" -> {
                    val content = call.argument<String>("content") ?: ""
                    runOnGoThread("EXPORT_LOGS_FAILED", result) {
                        exportLogsToFile(content)
                    }
                }

                // ==================== 反馈 ====================
                "createFeedback" -> {
                    val title = call.argument<String>("title") ?: ""
                    val description = call.argument<String>("description") ?: ""
                    val filePaths = call.argument<String>("filePaths") ?: "[]"
                    runOnGoThread("FEEDBACK_CREATE_FAILED", result) {
                        requireClient().createFeedback(title, description, filePaths)
                    }
                }

                "listFeedbacks" -> runOnGoThread("FEEDBACK_LIST_FAILED", result) {
                    requireClient().listFeedbacks()
                }

                "getFeedback" -> {
                    val id = (call.argument<Number>("id") ?: 0).toLong()
                    runOnGoThread("FEEDBACK_DETAIL_FAILED", result) {
                        requireClient().getFeedback(id)
                    }
                }

                "replyFeedback" -> {
                    val id = (call.argument<Number>("id") ?: 0).toLong()
                    val content = call.argument<String>("content") ?: ""
                    val filePaths = call.argument<String>("filePaths") ?: "[]"
                    runOnGoThread("FEEDBACK_REPLY_FAILED", result) {
                        requireClient().replyFeedback(id, content, filePaths)
                    }
                }

                "downloadFeedbackAttachment" -> {
                    val id = (call.argument<Number>("id") ?: 0).toLong()
                    val destDir = call.argument<String>("destDir")?.takeIf { it.isNotBlank() }
                        ?: java.io.File(cacheDir, "feedback").absolutePath
                    runOnGoThread("FEEDBACK_DOWNLOAD_FAILED", result) {
                        requireClient().downloadFeedbackAttachment(id, destDir)
                    }
                }

                // ==================== 节点相关 ====================
                "getNodes" -> runOnGoThread("GET_NODES_FAILED", result) {
                    val client = coreClient
                    if (client == null) emptyList<Map<String, Any>>()
                    else parseNodesJson(client.getNodes())
                }

                "connectNode" -> {
                    val nodeId = call.argument<String>("nodeId") ?: ""
                    runOnGoThread("CONNECT_FAILED", result) {
                        requireClient().connectNode(nodeId)
                        true
                    }
                }

                "disconnect" -> runOnGoThread("DISCONNECT_FAILED", result) {
                    coreClient?.disconnect()
                    true
                }

                // ==================== VPN 相关 ====================
                "startVPN" -> {
                    // fd 由原生 VpnService 建立，Flutter 传什么值都忽略。
                    if (pendingResult != null) {
                        result.error("VPN_BUSY", "上一次 VPN 启动尚未完成", null)
                    } else {
                        pendingResult = result
                        requestVpnPermission()
                    }
                }

                "stopVPN" -> runOnGoThread("STOP_VPN_FAILED", result) {
                    coreClient?.stopVPN()
                    VpnManager.stopVPN()
                    true
                }

                "getStats" -> runOnGoThread("GET_STATS_FAILED", result) {
                    val stats = coreClient?.getStats()
                    if (stats == null) {
                        null
                    } else {
                        hashMapOf<String, Any>(
                            "upload" to stats.totalUpload,
                            "download" to stats.totalDownload,
                            "isActive" to stats.isActive,
                            "connectedAt" to stats.connectedAt,
                        )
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
                // TUN fd 已就绪：在后台把 fd 交给 Go 核心，成功后才回传 Flutter
                goExecutor.execute {
                    val client = coreClient
                    if (client == null) {
                        failPending("CORE_NOT_READY", "核心未初始化，请先登录并连接节点")
                        return@execute
                    }
                    try {
                        // fd 所有权转移给 Go，失败时也由 Go 负责关闭
                        client.startVPN(fd)
                        runOnUiThread {
                            pendingResult?.success(true)
                            pendingResult = null
                            emitEvent(mapOf("type" to "vpnStarted", "fd" to fd))
                        }
                    } catch (t: Throwable) {
                        failPending("START_VPN_FAILED", t.message ?: "VPN 启动失败")
                    }
                }
            }

            override fun onVpnStopped() {
                runOnUiThread { emitEvent(mapOf("type" to "vpnStopped")) }
            }

            override fun onVpnError(message: String) {
                failPending("VPN_SERVICE_FAILED", message)
            }
        }
    }

    /**
     * 把阻塞的 Go 调用投递到后台线程执行，结果切回主线程回传。
     */
    private fun runOnGoThread(
        errorCode: String,
        result: MethodChannel.Result,
        action: () -> Any?,
    ) {
        goExecutor.execute {
            try {
                val value = action()
                runOnUiThread { result.success(value) }
            } catch (t: Throwable) {
                val message = t.message ?: t.toString()
                runOnUiThread { result.error(errorCode, message, null) }
            }
        }
    }

    private fun requireClient(): CoreClient =
        coreClient ?: throw IllegalStateException("not logged in")

    /**
     * 确保 Go 核心客户端已创建，并绑定当前 Activity 的回调。
     */
    private fun ensureCoreClient(managerAddr: String): CoreClient {
        val existing = coreClient
        if (existing == null || (managerAddr.isNotEmpty() && managerAddr != coreManagerAddr)) {
            val created = Mobile_core.newClient(managerAddr)
            coreClient = created
            coreManagerAddr = managerAddr
        }

        val client = coreClient!!
        client.setCallbacks(
            object : StatusCallback {
                override fun onStatusChanged(status: String) {
                    runOnUiThread { emitEvent(mapOf("type" to "status", "status" to status)) }
                }

                override fun onTrafficUpdate(upload: Long, download: Long) {
                    runOnUiThread {
                        emitEvent(
                            mapOf("type" to "traffic", "upload" to upload, "download" to download)
                        )
                    }
                }
            },
            object : LogCallback {
                override fun onLog(level: String, message: String) {
                    runOnUiThread {
                        emitEvent(mapOf("type" to "log", "level" to level, "message" to message))
                    }
                }
            },
        )
        return client
    }

    /** 向 Flutter 推送事件，必须在主线程调用 */
    private fun emitEvent(event: Map<String, Any?>) {
        eventSink?.success(event)
    }

    /** 失败时结束等待中的 startVPN 调用，并拆掉已建立的 TUN */
    private fun failPending(code: String, message: String) {
        runOnUiThread {
            pendingResult?.error(code, message, null)
            pendingResult = null
            emitEvent(mapOf("type" to "vpnError", "error" to message))
            VpnManager.stopVPN()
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
     * 启动 VPN 服务；真正的结果由 onVpnStarted / onVpnError 回调回传
     */
    private fun startVpnService() {
        try {
            VpnManager.startVPN(this)
        } catch (t: Throwable) {
            failPending("START_SERVICE_FAILED", t.message ?: "无法启动 VPN 服务")
        }
    }

    // ==================== 网络检查 / 修复 ====================

    /**
     * 原生侧网络检查：系统网络、VPN 授权、VPN 服务、TUN 接口。
     * 节点隧道 / DNS / 本地代理由 Dart 调用 Go 的 probe 合并展示。
     */
    private fun runNativeNetworkCheck(): List<Map<String, Any>> {
        val started = System.currentTimeMillis()
        val items = ArrayList<Map<String, Any>>()

        var netOk = false
        var netValue = "无活动网络"
        try {
            val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
                val caps = cm.activeNetwork?.let { cm.getNetworkCapabilities(it) }
                netOk = caps?.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) == true
                netValue = when {
                    caps == null -> "无活动网络"
                    caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> "Wi-Fi"
                    caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> "移动网络"
                    caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> "以太网"
                    else -> "其他网络"
                }
            } else {
                @Suppress("DEPRECATION")
                netOk = cm.activeNetworkInfo?.isConnected == true
                netValue = if (netOk) "已连接" else "无活动网络"
            }
        } catch (t: Throwable) {
            netValue = t.message ?: "检测失败"
        }
        items.add(
            checkItem(
                "system_network", "系统网络",
                if (netOk) "success" else "error", netValue,
                if (netOk) "系统网络可用" else "未检测到可用的互联网连接，请检查 Wi-Fi / 移动数据",
                false, System.currentTimeMillis() - started,
            )
        )

        val authorized = VpnService.prepare(this) == null
        items.add(
            checkItem(
                "vpn_permission", "VPN 授权",
                if (authorized) "success" else "warning",
                if (authorized) "已授权" else "未授权",
                if (authorized) "应用已获得系统 VPN 权限" else "需要重新授予 VPN 权限",
                true,
            )
        )

        val serviceRunning = VpnManager.isRunning && VpnManager.vpnService != null
        items.add(
            checkItem(
                "vpn_service", "VPN 服务",
                if (serviceRunning) "success" else "info",
                if (serviceRunning) "运行中" else "未运行",
                if (serviceRunning) "前台服务运行正常" else "VPN 未启动，不会接管流量",
                serviceRunning,
            )
        )

        val tunOk = VpnManager.tunFd > 0
        val tunStatus = when {
            tunOk -> "success"
            serviceRunning -> "error"
            else -> "info"
        }
        items.add(
            checkItem(
                "tun_interface", "TUN 虚拟网卡", tunStatus,
                if (tunOk) "fd=${VpnManager.tunFd}" else "未建立",
                when {
                    tunOk -> "TUN 接口已建立"
                    serviceRunning -> "服务在运行但没有有效 TUN，可能存在流量黑洞"
                    else -> "VPN 未启动，TUN 未建立"
                },
                tunOk || serviceRunning,
            )
        )

        return items
    }

    /**
     * 一键修复：停止 VPN、断开节点、清空 TUN 状态，再重新检查。
     *
     * 划杀应用后若系统仍保留了失效的 VPN 会话，这里会把它彻底拆掉，
     * 避免手机继续把流量送进不存在的隧道。
     */
    private fun repairNetworkNow(): List<Map<String, Any>> {
        try {
            coreClient?.stopVPN()
        } catch (_: Throwable) {
        }
        try {
            coreClient?.disconnect()
        } catch (_: Throwable) {
        }
        try {
            VpnManager.stopVPN()
        } catch (_: Throwable) {
        }
        VpnManager.reset()
        return runNativeNetworkCheck()
    }

    /** 把日志写入应用外部私有目录，返回绝对路径。 */
    private fun exportLogsToFile(content: String): String {
        val base = getExternalFilesDir(null) ?: filesDir
        val dir = File(base, "logs")
        if (!dir.exists()) dir.mkdirs()
        val stamp = SimpleDateFormat("yyyyMMdd-HHmmss", Locale.US).format(Date())
        val file = File(dir, "aldux-$stamp.log")
        file.writeText(content, Charsets.UTF_8)
        return file.absolutePath
    }

    private fun checkItem(
        id: String,
        name: String,
        status: String,
        value: String,
        message: String,
        fixable: Boolean,
        durationMs: Long = 0,
    ): Map<String, Any> = hashMapOf(
        "id" to id,
        "name" to name,
        "status" to status,
        "value" to value,
        "message" to message,
        "fixable" to fixable,
        "durationMs" to durationMs,
    )

    // ==================== 数据转换工具方法 ====================

    /** 将 Go 用户信息转为 Map */
    private fun userInfoToMap(user: MobileUserInfo): Map<String, Any> = hashMapOf(
        "id" to user.id,
        "username" to user.username,
        "email" to user.email,
        "trafficTotal" to user.trafficTotal,
        "trafficUsed" to user.trafficUsed,
        "enabled" to user.enabled,
        "expiresAt" to user.expiresAt,
    )

    /** 将 Go 登录结果转为 Map */
    private fun loginResultToMap(result: MobileLoginResult): Map<String, Any> {
        val map = HashMap<String, Any>()
        map["token"] = result.token
        map["expiresAt"] = result.expiresAt

        result.user?.let { user ->
            map["user"] = hashMapOf<String, Any>(
                "id" to user.id,
                "username" to user.username,
                "email" to user.email,
                "trafficTotal" to user.trafficTotal,
                "trafficUsed" to user.trafficUsed,
                "enabled" to user.enabled,
                "expiresAt" to user.expiresAt,
            )
        }

        result.nodes?.takeIf { it.isNotEmpty() }?.let { map["nodes"] = parseNodesJson(it) }

        return map
    }

    /**
     * 解析 Go 端返回的节点 JSON 字符串为 List<Map>。
     * Go 端因 gomobile 限制把 []MobileNodeInfo 序列化为 JSON 字符串返回，
     * 这里还原为 Flutter 端 Node.fromMap 期望的小写键 Map 列表。
     */
    private fun parseNodesJson(json: String): List<Map<String, Any>> {
        val list = ArrayList<Map<String, Any>>()
        try {
            val arr = JSONArray(json)
            for (i in 0 until arr.length()) {
                val obj = arr.getJSONObject(i)
                val map = HashMap<String, Any>()
                map["id"] = obj.optString("id")
                map["name"] = obj.optString("name")
                map["address"] = obj.optString("address")
                map["port"] = obj.optInt("port")
                map["location"] = obj.optString("location")
                map["status"] = obj.optString("status")
                list.add(map)
            }
        } catch (e: Exception) {
            // JSON 非法时返回空列表，避免崩溃
        }
        return list
    }

    override fun onDestroy() {
        // 只解除与当前界面的绑定：Go 核心与 VPN 服务要继续运行，
        // 这样用户切到浏览器上网时不会被中断。
        VpnManager.callback = null
        eventSink = null
        goExecutor.shutdown()
        super.onDestroy()
    }
}
