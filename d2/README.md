# @wenfolio/d2-native

HarmonyOS NEXT 的原生 D2 渲染库，支持离线生成 SVG、Dagre／ELK／TALA 三种布局以及取消正在排队或渲染的任务。支持 `arm64-v8a`、`x86_64`，最低构建目标为 HarmonyOS API 23。

## 安装

进入应用模块目录，安装中心仓中的固定版本。

```text
ohpm install @wenfolio/d2-native@1.0.0
```

## 调用

```typescript
import { cancelNativeD2, renderNativeD2 } from '@wenfolio/d2-native';

try {
  const svg = await renderNativeD2('example-1', 'Start -> End', false, () => {});
  // 将 svg 交给宿主界面显示。
} catch (error) {
  console.error('D2 渲染失败', error);
}
```

从取消按钮或宿主的生命周期回调调用 `cancelNativeD2('example-1')`。在同一 ArkTS 环境内，每个未结算任务使用唯一 ID。`onStarted` 在原生任务开始时通知宿主，排队即取消的任务不会调用它。

- `renderNativeD2` 在参数无效、任务 ID 重复或原生任务初始化失败时同步抛错，`Error.message` 分别为 `d2-input`、`d2-duplicate`、`d2-unavailable`。`cancelNativeD2` 收到无效 ID 时也会同步抛出 `d2-input`。
- 成功提交后的错误通过 Promise 拒绝，`Error.message` 为 `d2-cancelled`、`d2-timeout` 或 `d2-render-failed`。用 `try` 和 `await` 可以同时捕获同步异常和 Promise 拒绝。

输入上限为 2048 个 UTF-8 字节和 64 行，输出上限为 512 KiB。渲染的协作超时为 10 秒。返回值是 SVG 文本，显示方式由应用决定。

## 源码与许可

本库使用 MPL-2.0。D2 v0.9.0 和随附 TALA 的修改保留 MPL-2.0，Dagro v0.2.1 和 elk-go v0.2.0 保留各自许可证。第三方许可随包附带。

[1.0.0 对应源码](https://github.com/rayfig/d2-native-har/tree/v1.0.0)包含构建此 HAR 的 ArkTS、C++ 和 Go 源码、依赖版本与补丁。按[上游源码归档说明](https://github.com/rayfig/d2-native-har/blob/v1.0.0/BUILDING.md#%E4%B8%8A%E6%B8%B8%E6%BA%90%E7%A0%81)可生成 D2、Dagro 和 elk-go 应用补丁后的完整源码归档。
