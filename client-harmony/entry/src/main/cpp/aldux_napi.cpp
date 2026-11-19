#include <napi/native_api.h>

// 临时占位实现：Rust 动态库（libaldux_core.so）尚未接入时先保证能编译。
// 注意：mux / vpn 相关导出必须显式失败（抛错），不能返回 nullptr external 或 0，
// 否则上层拿到"看起来成功"的值后会在无感知的情况下继续运行（VPN 实际不生效）。
// 恢复 Rust 库链接后请把下面这些占位实现改回真实调用。

// 抛错并返回 null：用于尚未实现的能力。
static napi_value Unsupported(napi_env env, const char* what) {
    napi_throw_error(env, nullptr, what);
    napi_value result;
    napi_get_null(env, &result);
    return result;
}

// NAPI 包装：获取版本号
static napi_value GetVersion(napi_env env, napi_callback_info info) {
    napi_value result;
    napi_create_int32(env, 1, &result);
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
    napi_create_int32(env, a + b, &result);
    return result;
}

// NAPI 包装：获取随机填充长度
static napi_value GetPaddingLen(napi_env env, napi_callback_info info) {
    napi_value result;
    napi_create_int32(env, 0, &result);
    return result;
}

// NAPI 包装：创建 mux 会话
static napi_value MuxCreate(napi_env env, napi_callback_info info) {
    return Unsupported(env, "mux is unavailable: libaldux_core.so is not linked");
}

// NAPI 包装：打开 mux 流
static napi_value MuxOpenStream(napi_env env, napi_callback_info info) {
    return Unsupported(env, "mux is unavailable: libaldux_core.so is not linked");
}

// NAPI 包装：销毁 mux 会话
static napi_value MuxDestroy(napi_env env, napi_callback_info info) {
    napi_value result;
    napi_get_undefined(env, &result);
    return result;
}

// NAPI 包装：创建 VPN 处理器
static napi_value VpnCreate(napi_env env, napi_callback_info info) {
    return Unsupported(env, "vpn is unavailable: libaldux_core.so is not linked");
}

// NAPI 包装：启动 VPN 处理器
static napi_value VpnStart(napi_env env, napi_callback_info info) {
    return Unsupported(env, "vpn is unavailable: libaldux_core.so is not linked");
}

// NAPI 包装：停止 VPN 处理器
static napi_value VpnStop(napi_env env, napi_callback_info info) {
    napi_value result;
    napi_get_undefined(env, &result);
    return result;
}

// NAPI 包装：销毁 VPN 处理器
static napi_value VpnDestroy(napi_env env, napi_callback_info info) {
    napi_value result;
    napi_get_undefined(env, &result);
    return result;
}

// 注册函数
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
        {"vpnDestroy", nullptr, VpnDestroy, nullptr, nullptr, nullptr, napi_default, nullptr},
    };
    napi_define_properties(env, exports, sizeof(desc) / sizeof(desc[0]), desc);
    return exports;
}

extern "C" __attribute__((visibility("default"))) napi_value napi_register_module_v1(napi_env env, napi_value exports) {
    return Init(env, exports);
}
