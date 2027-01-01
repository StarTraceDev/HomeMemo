"""Build local HomeMemo prototypes. Run npm ci and npm run build in web first."""

import argparse
import hashlib
import os
from pathlib import Path
import platform
import plistlib
import re
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
ICON = ROOT / "web/public/homememo.svg"
TAGS = "sqlite_fts5,production,wv2runtime.error,webkit2_41"
MIN_RUNTIME_SIZE = 50 * 1024 * 1024


def run(*args, env=None):
    subprocess.run(args, cwd=ROOT, env=env, check=True)


def sha256(path):
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for block in iter(lambda: stream.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def version_number(value):
    if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", value):
        raise ValueError("expected a numeric version such as 0.1.0")
    return value


def output_folder(folder):
    folder = folder.resolve()
    if folder.is_relative_to(ROOT):
        raise ValueError("choose an output folder outside the repository")
    return folder


def compile_app(binary, system, arch):
    env = dict(os.environ, GOOS=system, GOARCH=arch, CGO_ENABLED="1")
    flags = "-s -w"
    if system == "darwin":
        env.update(CGO_CFLAGS="-mmacosx-version-min=13.0",
                   CGO_LDFLAGS="-mmacosx-version-min=13.0")
    if system == "windows":
        flags += " -H windowsgui"
    run("go", "build", "-trimpath", "-tags", TAGS, "-ldflags", flags,
        "-o", binary, "./cmd/desktop", env=env)


def tool_notices(modules):
    """保留独立解密工具及其模块的许可，缺失时停止打包。"""
    return "\n\n".join(name + "\n" + (folder / "LICENSE").read_text(encoding="utf-8")
                       for name, folder in sorted(modules.items()))


def compile_age(binary, system, arch, notices):
    env = dict(os.environ, GOOS=system, GOARCH=arch, CGO_ENABLED="0")
    tool = "filippo.io/age/cmd/age"
    run("go", "build", "-trimpath", "-ldflags", "-s -w", "-o", binary, tool, env=env)
    template = "{{if .Module}}{{.Module.Path}} {{.Module.Version}}\t{{.Module.Dir}}{{end}}"
    deps = subprocess.check_output(["go", "list", "-deps", "-f", template, tool],
                                   cwd=ROOT, env=env, text=True)
    modules = {"Go": Path(subprocess.check_output(["go", "env", "GOROOT"], text=True).strip())}
    for line in deps.splitlines():
        if line:
            name, folder = line.split("\t", 1)
            modules[name] = Path(folder)
    notices.write_text(tool_notices(modules), encoding="utf-8")


def mac_info(version):
    return dict(CFBundleIdentifier="dev.startrace.homememo.preview",
                CFBundleName="HomeMemo", CFBundleExecutable="HomeMemo",
                CFBundleShortVersionString=version, CFBundleVersion=version,
                CFBundleIconFile="HomeMemo.icns", CFBundlePackageType="APPL",
                NSMicrophoneUsageDescription="仅在你点击录制时采集故事讲述。Record a story only when you start recording.",
                LSMinimumSystemVersion="13.0", NSHighResolutionCapable=True)


def macos(work, version):
    volume = work / "volume"
    app = volume / "HomeMemo.app"
    contents = app / "Contents"
    binary = contents / "MacOS/HomeMemo"
    binary.parent.mkdir(parents=True)
    (contents / "Resources").mkdir()
    (contents / "Info.plist").write_bytes(plistlib.dumps(mac_info(version)))
    icons = work / "HomeMemo.iconset"
    icons.mkdir()
    run("swift", "-module-cache-path", work / "modules",
        "deploy/macos/icon.swift", ICON, icons)
    run("iconutil", "-c", "icns", "-o", contents / "Resources/HomeMemo.icns", icons)
    for cpu in ("arm64", "amd64"):
        compile_app(work / cpu, "darwin", cpu)
        compile_age(work / ("age-" + cpu), "darwin", cpu, volume / "age-licenses.txt")
    run("lipo", "-create", work / "age-arm64", work / "age-amd64", "-output", volume / "age")
    run("codesign", "--force", "--sign", "-", "--timestamp=none", volume / "age")
    run("lipo", "-create", work / "arm64", work / "amd64", "-output", binary)
    run("lipo", binary, "-verify_arch", "arm64", "x86_64")
    # 原型仅使用本机临时签名，不读取开发者证书或公证凭据。
    run("codesign", "--force", "--sign", "-", "--timestamp=none", app)
    run("codesign", "--verify", "--strict", app)
    (volume / "Applications").symlink_to("/Applications", target_is_directory=True)
    dmg = work / f"HomeMemo-{version}-macos-universal.dmg"
    run("hdiutil", "create", "-volname", "HomeMemo", "-fs", "HFS+",
        "-format", "UDZO", "-srcfolder", volume, dmg)
    run("hdiutil", "verify", dmg)
    return dmg


def check_webview(path, digest):
    with path.open("rb") as stream:
        if stream.read(2) != b"MZ" or path.stat().st_size < MIN_RUNTIME_SIZE:
            raise ValueError("expected the standalone WebView2 x64 installer")
    if sha256(path) != digest.lower():
        raise ValueError("WebView2 SHA-256 mismatch")


def windows(work, version, runtime, digest):
    # 只读入已核对的离线副本。安装时不再获取任何网络资源。
    bundled = work / "WebView2.exe"
    shutil.copyfile(runtime, bundled)
    check_webview(bundled, digest)
    compile_app(work / "HomeMemo.exe", "windows", "amd64")
    compile_age(work / "age.exe", "windows", "amd64", work / "age-licenses.txt")
    shutil.copyfile(ROOT / "deploy/windows/setup.nsi", work / "setup.nsi")
    subprocess.run(["makensis", "setup.nsi"], cwd=work, check=True)
    return (work / "HomeMemo-Offline.exe").rename(work / f"HomeMemo-{version}-windows-x64-offline.exe")


def linux_layout(stage, binary, version):
    control = stage / "DEBIAN/control"
    control.parent.mkdir(parents=True)
    control.write_text(f"""Package: homememo
Version: {version}
Architecture: amd64
Maintainer: HomeMemo <noreply@users.noreply.github.com>
Depends: libgtk-3-0t64, libwebkit2gtk-4.1-0
Description: HomeMemo offline family archive preview
""", encoding="utf-8")
    executable = stage / "usr/bin/homememo"
    executable.parent.mkdir(parents=True)
    shutil.copyfile(binary, executable)
    executable.chmod(0o755)
    icon = stage / "usr/share/icons/hicolor/scalable/apps/homememo.svg"
    icon.parent.mkdir(parents=True)
    shutil.copyfile(ICON, icon)
    entry = stage / "usr/share/applications/homememo.desktop"
    entry.parent.mkdir(parents=True)
    entry.write_text("""[Desktop Entry]
Type=Application
Name=HomeMemo
Name[zh_CN]=家忆空间
Exec=/usr/bin/homememo
Icon=homememo
Terminal=false
Categories=Utility;
""", encoding="utf-8")


def ubuntu_2404(release):
    fields = {}
    for line in release.read_text(encoding="utf-8").splitlines():
        key, _, value = line.partition("=")
        fields[key] = value.strip('"')
    return fields.get("ID") == "ubuntu" and fields.get("VERSION_ID") == "24.04"


def linux(work, version):
    if (platform.system() != "Linux" or platform.machine() != "x86_64"
            or not ubuntu_2404(Path("/etc/os-release"))):
        raise ValueError("build on Ubuntu 24.04 x64 with Docker available")
    binary = work / "homememo"
    compile_app(binary, "linux", "amd64")
    stage = work / "package"
    linux_layout(stage, binary, version)
    run("desktop-file-validate", stage / "usr/share/applications/homememo.desktop")
    bundle = work / "HomeMemo"
    repo = bundle / "packages"
    repo.mkdir(parents=True)
    compile_age(bundle / "age", "linux", "amd64", bundle / "age-licenses.txt")
    run("dpkg-deb", "--root-owner-group", "--build", stage, repo / "homememo.deb")
    run("bash", "deploy/linux/bundle.sh", bundle)
    archive = work / f"HomeMemo-{version}-ubuntu-24.04-x64.tar.gz"
    run("tar", "-czf", archive, "-C", work, bundle.name)
    return archive


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("target", choices=["macos", "windows", "linux"])
    parser.add_argument("--version", type=version_number, default="0.1.0")
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--webview2", type=Path)
    parser.add_argument("--sha256")
    args = parser.parse_args()
    if args.target == "windows" and not (args.webview2 and args.sha256):
        parser.error("provide --webview2 and its verified --sha256")
    out = output_folder(args.out)
    out.mkdir(exist_ok=True, parents=True)
    with tempfile.TemporaryDirectory(dir=out) as folder:
        work = Path(folder)
        if args.target == "macos":
            artifact = macos(work, args.version)
        elif args.target == "windows":
            artifact = windows(work, args.version, args.webview2, args.sha256)
        else:
            artifact = linux(work, args.version)
        checksum = sha256(artifact)
        result = out / artifact.name
        manifest = out / (artifact.name + ".sha256")
        if result.exists() or manifest.exists():
            raise FileExistsError(f"choose a fresh output folder or version: {result}")
        artifact.rename(result)
        manifest.write_text(f"{checksum}  {artifact.name}\n", encoding="utf-8")
        print(result)


if __name__ == "__main__":
    try:
        main()
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        sys.exit(f"Packaging failed: {error}")
