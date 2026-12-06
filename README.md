# d2-native

面向 HarmonyOS 和 OpenHarmony 的原生 [D2](https://d2lang.com/) 渲染库。输入 D2 文本，返回 SVG。解析、布局和渲染都在设备上运行，应用无需申请联网权限。

- 支持 Dagre、ELK 和 TALA 布局。
- 可取消排队中或运行中的渲染任务。
- 同一 HAR 包含 `arm64-v8a` 和 `x86_64` 原生库。

## 安装

在应用模块目录安装依赖。

```sh
ohpm install @wenfolio/d2-native@1.0.0
```

## 快速开始

```typescript
import { renderNativeD2 } from '@wenfolio/d2-native';

const svg = await renderNativeD2('diagram-1', 'Start -> End', false, () => {});
```

如需取消，调用 `cancelNativeD2('diagram-1')`。渲染参数、错误和输入限制见 [API 文档](d2/README.md)。

[示例应用](example/) · [从源码构建](BUILDING.md) · [更新记录](d2/CHANGELOG.md)

## 许可证

本库原创源码采用 [MPL-2.0](LICENSE)。D2、布局引擎和其他依赖保留各自的许可及版权声明，详见[第三方声明](d2/THIRD_PARTY_NOTICES.txt)。
