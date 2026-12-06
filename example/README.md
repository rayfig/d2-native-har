# d2-native 示例应用

示例将 D2 文本渲染为 SVG，预览生成的图，并演示排队取消、运行中取消和取消后再次渲染。`@wenfolio/d2-native` 指向仓内的 `d2/` 源码目录，构建示例时会一并编译原生库。

## HarmonyOS

按[构建说明](../BUILDING.md)配置工具链，再从仓库根目录运行示例。

```powershell
Push-Location example
devecocli run --module entry@default --product default --device '<设备序列号>' --build-mode release
Pop-Location
```

在真机上运行时，给示例 App 配置调试签名。页面加载后会自动运行，也可以点「重新验证」再次生成图。

## OpenHarmony

脚本在 `.build-cache/openharmony-source-example/` 里准备同一套源码，并配置为 OpenHarmony API 26。构建时用 `D2_NATIVE_GO_ARCHIVE` 的绝对路径复用同一份 Go 工具链归档。下面的命令适用于默认的归档位置。

```powershell
$env:D2_NATIVE_GO_ARCHIVE = (Resolve-Path .build-cache/toolchain/go1.27.3.windows-amd64.zip).Path
$probe = ./example/prepare-openharmony.ps1
Push-Location $probe
devecocli run --module entry@default --product default --device '<OpenHarmony 设备序列号>' --build-mode release
Pop-Location
```

设备需要运行 OpenHarmony 标准系统。真机或镜像要求签名时，请使用对应环境接受的 OpenHarmony 调试签名。

## 许可证

保留华为版权头的 DevEco 模板派生代码采用 [Apache-2.0](LICENSE-APACHE-2.0)，并附有[版权声明](NOTICE)。示例的新图标采用仓库根目录的 [MPL-2.0](../LICENSE)。
