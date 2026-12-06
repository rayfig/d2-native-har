"""从锁定的 Go 模块与 OHOS 工具链构建两种 ABI 的 D2 引擎。"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
from urllib.request import urlopen
import zipfile


ROOT = Path(__file__).resolve().parent
GO_ZIP_SHA256 = "5410c1325a9efd152725031a9f56040a9d9c85f2d250b80a06a9eb786875e883"
MODULES = (
    ("d2", "v0.9.0", "39f3aa81c4c6801a290542cfb77f315d0c404d2b5c47bf1227d1e1ff37c59785"),
    ("dagro", "v0.2.1", "4f9c422ac21fc38eede4e5ae5eef81ee1f8b92254e4bf060e567083602e843e9"),
    ("elk-go", "v0.2.0", "8ae707b90c744c52dac6d1566f3cc52e8486172554445183fa8b254ddacd1b7e"),
)


def file_hash(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def require_hash(path, expected):
    if file_hash(path) != expected:
        raise SystemExit(f"SHA-256 不匹配：{path.name}")


def prepare_module(stage, name, version, digest, proxy_dir):
    relative = f"github.com/d2lang/{name}/@v/{version}.zip"
    if proxy_dir:
        archive = proxy_dir / relative
    else:
        archive = stage / f"{name}.zip"
        with urlopen("https://proxy.golang.org/" + relative, timeout=120) as source:
            with archive.open("wb") as target:
                shutil.copyfileobj(source, target)
    require_hash(archive, digest)
    deps = stage / "deps"
    with zipfile.ZipFile(archive) as bundle:
        bundle.extractall(deps)
    source_dir = deps / f"github.com/d2lang/{name}@{version}"
    target_dir = deps / name
    source_dir.rename(target_dir)
    # The stage may itself live inside a worktree. Apply relative to the module.
    patch_env = dict(os.environ, GIT_CEILING_DIRECTORIES=str(stage))
    subprocess.run(["git", "-c", "core.autocrlf=false", "apply", ROOT / "patches" / f"{name}.patch"],
                   cwd=target_dir, env=patch_env, check=True)


def verify_library(library, ndk, arch):
    readelf = ndk / "llvm/bin/llvm-readelf.exe"
    def read(*flags):
        return subprocess.check_output([readelf, *flags, library], text=True)
    headers = read("-h", "-d")
    symbols = read("--dyn-syms", "--wide")
    for symbol in ("WfD2Render", "WfD2RenderCancelable", "WfD2Free"):
        if not re.search(r"FUNC\s+GLOBAL\s+DEFAULT\s+\d+\s+" + symbol + "$", symbols, re.M):
            raise SystemExit(f"缺少 C ABI 导出：{symbol}")
    machine = {"arm64": "AArch64", "amd64": "X86-64"}[arch]
    if (machine.lower() not in headers.lower() or "ELF64" not in headers or "DYN (" not in headers
            or re.findall(r"\(NEEDED\).*?\[([^\]]+)\]", headers) != ["libc.so"]):
        raise SystemExit(f"ELF 架构、类型或动态依赖与 {arch} 目标不一致")
    relocations = read("-r", "--wide")
    if arch == "arm64":
        tls = set(re.findall(r"R_AARCH64_TLS\w+", relocations))
        dynamic_tls = tls == {"R_AARCH64_TLSDESC"}
    else:
        tls = set(re.findall(r"R_X86_64_(?:DTPMOD|DTPOFF|TPOFF|TLS)\w*", relocations))
        dynamic_tls = tls == {"R_X86_64_TLSDESC"}
    if not dynamic_tls:
        raise SystemExit(f"{arch} 未使用可按需加载的动态 TLS：{sorted(tls)}")


def build(args, stage):
    require_hash(args.go_archive, GO_ZIP_SHA256)
    print("已核对 OHOS Go 归档，正在解压工具链。", flush=True)
    with zipfile.ZipFile(args.go_archive) as toolchain:
        toolchain.extractall(stage)
    goroot = stage / "go"
    ndk = args.ndk.resolve()
    sdk = json.loads((ndk / "oh-uni-package.json").read_bytes())
    if sdk["version"] != "26.0.0.105":
        raise SystemExit(f"需要 Native SDK 26.0.0.105，当前为 {sdk['version']}")
    for name, version, digest in MODULES:
        prepare_module(stage, name, version, digest, args.proxy_dir)
    for source in [ROOT / "go.mod", ROOT / "go.sum", *ROOT.glob("*.go")]:
        shutil.copyfile(source, stage / source.name)

    env = dict(os.environ, GOROOT=str(goroot), GOTOOLCHAIN="local", GOENV="off", GOFLAGS="",
               GOWORK="off", GOTELEMETRY="off",
               GOPROXY=args.proxy_dir.as_uri() if args.proxy_dir else "https://proxy.golang.org",
               PATH=os.pathsep.join([str(goroot / "bin"), str(goroot / "ohos-scripts"),
                                     os.environ["PATH"]]))
    go = goroot / "bin/go.exe"
    flags = ["-mod=readonly", "-trimpath", "-buildvcs=false"]
    if args.test:
        print("已应用三个上游补丁，正在运行宿主渲染测试。", flush=True)
        # x/image/vector on arm64 uses its generic implementation. Select it on
        # the amd64 test host too, without introducing an x86-only dependency.
        subprocess.run([go, "test", *flags, "-tags=noasm", "-count=1", "engine_core.go", "engine_test.go",
                        "overlay_context_api_test.go"], check=True, cwd=stage,
                       env=dict(env, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0"))
    env.update(GOOS="openharmony", CGO_ENABLED="1", OHOS_NDK_HOME=str(ndk),
               AR=str(ndk / "llvm/bin/llvm-ar.exe"))
    soname = "libd2_native_engine.so"
    outputs = {"arm64": args.output} if args.output else {
        "arm64": args.libs / "arm64-v8a" / soname, "amd64": args.libs / "x86_64" / soname}
    for arch in outputs:
        library = stage / arch / soname
        library.parent.mkdir()
        print(f"正在编译 openharmony/{arch} 共享库。", flush=True)
        # On amd64 use the same generic x/image/vector implementation as arm64.
        tags = ["-tags=noasm"] if arch == "amd64" else []
        subprocess.run([go, "build", *flags, *tags, "-p=6", "-buildmode=c-shared", "-ldflags",
                        "-s -w -X github.com/d2lang/d2/lib/version.Version=v0.9.0",
                        "-o", library, "engine.go", "engine_core.go"], check=True, cwd=stage,
                       env=dict(env, GOARCH=arch, CC=f"cc-{arch}.exe", CXX=f"cxx-{arch}.exe"))
        verify_library(library, ndk, arch)
    for arch, target in outputs.items():
        target.parent.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(dir=target.parent) as temp_out:
            verified = Path(temp_out) / soname
            shutil.copyfile(stage / arch / soname, verified)
            verified.replace(target)
        print(f"{file_hash(target)}  {target}  ({target.stat().st_size} bytes)")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--go-archive", type=Path, required=True, help="Windows amd64 的 OHOS Go 1.27.3 ZIP")
    outputs = parser.add_mutually_exclusive_group()
    outputs.add_argument("--libs", type=Path, default=ROOT.parent / "d2/libs",
                         help="双 ABI 输出目录，默认为本仓库的 d2/libs")
    outputs.add_argument("--output", type=Path, help="仅重建 arm64 时指定 .so 的完整文件名")
    parser.add_argument("--proxy-dir", type=Path, help="可选，本地 Go module proxy 的根目录")
    parser.add_argument("--ndk", type=Path, help="OpenHarmony Native SDK 根目录")
    parser.add_argument("--test", action="store_true", help="构建前运行同一组补丁的 Windows 宿主 Go 测试")
    args = parser.parse_args()
    if not args.go_archive.is_file():
        parser.error(f"找不到 OHOS Go 归档 {args.go_archive}。请参阅 BUILDING.md。")
    if args.ndk is None:
        if not os.environ.get("DEVECO_HOME"):
            parser.error("请指定 --ndk 或设置 DEVECO_HOME")
        args.ndk = Path(os.environ["DEVECO_HOME"]) / "sdk/default/openharmony/native"
    if args.proxy_dir:
        args.proxy_dir = args.proxy_dir.resolve()
    with tempfile.TemporaryDirectory(prefix="wf-d2-") as temporary:
        build(args, Path(temporary))


if __name__ == "__main__":
    main()
