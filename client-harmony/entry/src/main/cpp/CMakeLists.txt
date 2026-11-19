cmake_minimum_required(VERSION 3.16)
project(aldux_napi)

set(CMAKE_CXX_STANDARD 17)

# Rust 核心库（tun2socks / 混淆等）放在模块级 entry/libs/${OHOS_ARCH}：
# 该目录才会被 hvigor 打进 HAP，src/main/libs 不会。
link_directories(${CMAKE_CURRENT_SOURCE_DIR}/../../../libs/${OHOS_ARCH}/)

# NAPI 包装层：ArkTS 侧 import 'libaldux_napi.so' 加载的就是它
add_library(aldux_napi SHARED
    aldux_napi.cpp
)

# 链接 NAPI 和 Rust 的动态库
target_link_libraries(aldux_napi PUBLIC
    libace_napi.z.so
    # libaldux_core.so  # 暂时注释，先让编译通过
)

target_include_directories(aldux_napi PRIVATE
    ${CMAKE_CURRENT_SOURCE_DIR}
)
