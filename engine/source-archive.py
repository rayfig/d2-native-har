"""将正式引擎所用的三个上游模块及修改打包为单独的发行源码附件。"""
import argparse
import tempfile
import zipfile
from pathlib import Path

from build import MODULES, ROOT, prepare_module


def write_file(archive, name, data):
    entry = zipfile.ZipInfo(name, date_time=(2000, 1, 1, 0, 0, 0))
    entry.compress_type = zipfile.ZIP_DEFLATED
    archive.writestr(entry, data)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output_dir", type=Path, help="源码附件输出目录")
    parser.add_argument("--proxy-dir", type=Path, help="构建引擎时使用的离线 Go 模块代理")
    args = parser.parse_args()
    args.output_dir.mkdir(parents=True, exist_ok=True)
    output = args.output_dir.resolve() / "d2-native-1.0.0-upstream-source.zip"
    with tempfile.TemporaryDirectory(dir=output.parent) as temporary:
        stage = Path(temporary)
        with zipfile.ZipFile(stage / output.name, "w") as archive:
            for module, version, digest in MODULES:
                prepare_module(stage, module, version, digest, args.proxy_dir)
                module_root = stage / "deps" / module
                for file in sorted(module_root.rglob("*")):
                    if file.is_file():
                        relative = file.relative_to(module_root).as_posix()
                        write_file(archive, f"src/{module}/{relative}", file.read_bytes())
                patch = ROOT / "patches" / f"{module}.patch"
                write_file(archive, "patches/" + patch.name, patch.read_bytes())
            versions = "\n".join(f"github.com/d2lang/{name} {version}  ZIP SHA-256 {digest}"
                                 for name, version, digest in MODULES)
            readme = ("D2 Native HAR 对应的上游源码\n\nsrc 目录包含发行引擎实际使用的 D2、Dagro、"
                      "elk-go 完整上游模块源码，已应用文序的修改。patches 目录保留相对于以下模块 ZIP "
                      "的修改。每个模块的 LICENSE 与 NOTICE 文件随其源码提供。\n\n" + versions + "\n")
            write_file(archive, "README.txt", readme.encode("utf-8"))
        (stage / output.name).replace(output)
    print(output)


if __name__ == "__main__":
    main()
