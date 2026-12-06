# 从源码构建

构建环境为 Windows x64、Python 3.11+、Git、DevEco CLI 和带 OpenHarmony Native SDK `26.0.0.105` 的 DevEco Studio。

1. 下载 [OHOS Go 1.27.3 Windows amd64 归档](https://github.com/openharmony-command-package/go-patch/releases/download/v1.27.3/go1.27.3.windows-amd64.zip)，将其放到 `.build-cache/toolchain/go1.27.3.windows-amd64.zip`，也可以用 `D2_NATIVE_GO_ARCHIVE` 指定其他路径。构建脚本会校验归档的 SHA-256。
2. 将 `DEVECO_HOME` 指向 DevEco Studio 的安装目录。也可以用 `D2_NATIVE_NDK` 指定包含 `oh-uni-package.json` 的 Native SDK 目录。
3. 从仓库根目录运行下面的命令。

   ```powershell
   devecocli build --product default --modules d2@default --build-mode release
   ```

Hvigor 会先编译 Go 引擎，为两个 ABI 生成 `libd2_native_engine.so`，再编译 C++ 桥接库 `libd2_native_bridge.so` 并打包。构建产物位于 `d2/build/default/outputs/default/d2.har`。首次构建会下载锁定的 Go 模块。已有完整 Go 模块代理缓存时，可将 `D2_NATIVE_GO_PROXY` 指向缓存根目录。

## 上游源码

D2、Dagro 和 elk-go 的版本锁定在 [`engine/go.mod`](engine/go.mod)，可复现补丁在 [`engine/patches/`](engine/patches/)。以下命令生成应用补丁后的完整上游源码归档。

```powershell
python engine/source-archive.py .build-cache/source
```

如需从本地 Go 模块代理生成归档，给脚本添加 `--proxy-dir <路径>`。第三方许可见 [`engine/licenses/`](engine/licenses/) 和[第三方声明](d2/THIRD_PARTY_NOTICES.txt)。
