#include <napi/native_api.h>

// 声明 Rust 导出的 C 函数
extern "C" {
    int aldux_version();
    int aldux_add(int a, int b);
    int aldux_generate_padding_len();
    void* aldux_mux_create();
    unsigned int aldux_mux_open_stream(void* session);
    void aldux_mux_destroy(void* session);
    void* aldux_vpn_create(int fd, int proxy_port);
    void aldux_vpn_start(void* processor);
    void aldux_vpn_stop(void* processor);
    void aldux_vpn_destroy(void* processor);
}

// NAPI 包装：获取版本号
static napi_value GetVersion(napi_env env, napi_callback_info info) {
    napi_value result;
    napi_create_int32(env, aldux_version(), &result);
    return result;
}

// NAPI 包装：计算两个数的和
static napi_value Add(napi_env env, napi_callback_info info) {
    size_t argc = 2;
    napi_value args[2] = {nullptr};
    napi_get_cb_info(env, info, &argc, args, nullptr, nullptr);

    int32_t a, b;
    napi_get_value_int32(env, args[0], &a);
    napi_get_value_int32(env, args[1], &b);

    napi_value result;
    napi_create_int32(env, aldux_add(a, b), &result);
    return result;
}

// NAPI 包装：获取随机填充长度
static napi_value GetPaddingLen(napi_env env, napi_callback_info info) {
    napi_value result;
    napi_create_int32(env, aldux_generate_padding_len(), &result);
    return result;
}

// NAPI 包装：创建 mux 会话
static napi_value MuxCreate(napi_env env, napi_callback_info info) {
    void* session = aldux_mux_create();
    napi_value result;
    napi_create_external(env, session, nullptr, nullptr, &result);
    return result;
}

// NAPI 包装：打开 mux 流
static napi_value MuxOpenStream(napi_env env, napi_callback_info info) {
    size_t argc = 1;
    napi_value args[1] = {nullptr};
    napi_get_cb_info(env, info, &argc, args, nullptr, nullptr);

    void* session;
    napi_get_value_external(env, args[0], &session);

    uint32_t stream_id = aldux_mux_open_stream(session);

    napi_value result;
    napi_create_uint32(env, stream_id, &result);
    return result;
}

// NAPI 包装：销毁 mux 会话
static napi_value MuxDestroy(napi_env env, napi_callback_info info) {
    size_t argc = 1;
    napi_value args[1] = {nullptr};
    napi_get_cb_info(env, info, &argc, args, nullptr, nullptr);

    void* session;
    napi_get_value_external(env, args[0], &session);

    aldux_mux_destroy(session);

    napi_value result;
    napi_get_undefined(env, &result);
    return result;
}

// NAPI 包装：创建 VPN 处理器
static napi_value VpnCreate(napi_env env, napi_callback_info info) {
    size_t argc = 2;
    napi_value args[2] = {nullptr};
    napi_get_cb_info(env, info, &argc, args, nullptr, nullptr);

    int32_t fd = -1;
    int32_t proxyPort = 0;
    napi_get_value_int32(env, args[0], &fd);
    napi_get_value_int32(env, args[1], &proxyPort);

    void* processor = aldux_vpn_create(fd, proxyPort);
    napi_value result;
    napi_create_external(env, processor, nullptr, nullptr, &result);
    return result;
}

// NAPI 包装：启动 VPN 流量处理
static napi_value VpnStart(napi_env env, napi_callback_info info) {
    size_t argc = 1;
    napi_value args[1] = {nullptr};
    napi_get_cb_info(env, info, &argc, args, nullptr, nullptr);

    void* processor;
    napi_get_value_external(env, args[0], &processor);

    aldux_vpn_start(processor);

    napi_value result;
    napi_get_undefined(env, &result);
    return result;
}

// NAPI 包装：停止 VPN 流量处理
static napi_value VpnStop(napi_env env, napi_callback_info info) {
    size_t argc = 1;
    napi_value args[1] = {nullptr};
    napi_get_cb_info(env, info, &argc, args, nullptr, nullptr);

    void* processor;
    napi_get_value_external(env, args[0], &processor);

    aldux_vpn_stop(processor);

    napi_value result;
    napi_get_undefined(env, &result);
    return result;
}

// NAPI 包装：销毁 VPN 处理器
static napi_value VpnDestroy(napi_env env, napi_callback_info info) {
    size_t argc = 1;
    napi_value args[1] = {nullptr};
    napi_get_cb_info(env, info, &argc, args, nullptr, nullptr);

    void* processor;
    napi_get_value_external(env, args[0], &processor);

    aldux_vpn_destroy(processor);

    napi_value result;
    napi_get_undefined(env, &result);
    return result;
}

// 模块注册
static napi_value Init(napi_env env, napi_value exports) {
    napi_property_descriptor desc[] = {
        {"getVersion", nullptr, GetVersion, nullptr, nullptr, nullptr, napi_default, nullptr},
        {"add", nullptr, Add, nullptr, nullptr, nullptr, napi_default, nullptr},
        {"getPaddingLen", nullptr, GetPaddingLen, nullptr, nullptr, nullptr, napi_default, nullptr},
        {"muxCreate", nullptr, MuxCreate, nullptr, nullptr, nullptr, napi_default, nullptr},
        {"muxOpenStream", nullptr, MuxOpenStream, nullptr, nullptr, nullptr, napi_default, nullptr},
        {"muxDestroy", nullptr, MuxDestroy, nullptr, nullptr, nullptr, napi_default, nullptr},
        {"vpnCreate", nullptr, VpnCreate, nullptr, nullptr, nullptr, napi_default, nullptr},
        {"vpnStart", nullptr, VpnStart, nullptr, nullptr, nullptr, napi_default, nullptr},
        {"vpnStop", nullptr, VpnStop, nullptr, nullptr, nullptr, napi_default, nullptr},
        {"vpnDestroy", nullptr, VpnDestroy, nullptr, nullptr, nullptr, napi_default, nullptr}
    };
    napi_define_properties(env, exports, sizeof(desc) / sizeof(desc[0]), desc);
    return exports;
}

// 注册模块
NAPI_MODULE(aldux_napi, Init)
