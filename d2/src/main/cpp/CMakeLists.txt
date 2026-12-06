cmake_minimum_required(VERSION 3.5.0)
project(d2_native_bridge)

if(DEFINED PACKAGE_FIND_FILE)
  include(${PACKAGE_FIND_FILE})
endif()

add_library(d2_native_bridge SHARED napi_init.cpp native_d2.cpp)
target_compile_features(d2_native_bridge PRIVATE cxx_std_17)
target_link_libraries(d2_native_bridge PRIVATE libace_napi.z.so libhilog_ndk.z.so dl)
