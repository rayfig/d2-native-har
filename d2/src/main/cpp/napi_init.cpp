#include "napi/native_api.h"

napi_value RenderNativeD2(napi_env env, napi_callback_info info);
napi_value CancelNativeD2(napi_env env, napi_callback_info info);
napi_status EnsureNativeD2EnvCleanup(napi_env env);

namespace {
napi_value Init(napi_env env, napi_value exports)
{
    napi_property_descriptor methods[] = {
        {"renderNativeD2", nullptr, RenderNativeD2, nullptr, nullptr, nullptr, napi_default, nullptr},
        {"cancelNativeD2", nullptr, CancelNativeD2, nullptr, nullptr, nullptr, napi_default, nullptr}
    };
    if (EnsureNativeD2EnvCleanup(env) != napi_ok ||
        napi_define_properties(env, exports, sizeof(methods) / sizeof(methods[0]), methods) != napi_ok) {
        napi_throw_error(env, nullptr, "d2-unavailable");
        return nullptr;
    }
    return exports;
}

napi_module module = {1, 0, nullptr, Init, "d2_native_bridge", nullptr, {0}};
} // namespace

extern "C" __attribute__((constructor)) void RegisterWenfolioD2Module()
{
    napi_module_register(&module);
}
