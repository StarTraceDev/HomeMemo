"""检查 Git 索引中的路径与文件类型。提交前仍需人工复核内容。"""

from pathlib import PurePosixPath
import subprocess
import sys


FILES = {
    "README.md", "README.en.md", "LICENSE",
    ".gitignore", "go.mod", "go.sum",
    ".github/workflows/repository.yml", ".github/workflows/verify.yml",
    "contracts/fixtures/family.json", "contracts/openapi.json", "migrations/embed.go",
    "cmd/desktop/dialog_darwin.m",
    "deploy/compose.yaml", "deploy/Dockerfile", "deploy/Dockerfile.dockerignore",
    "deploy/macos/icon.swift", "deploy/windows/setup.nsi",
    "deploy/linux/bundle.sh", "deploy/linux/install.sh",
    "web/assets.go", "web/index.html", "web/package.json", "web/package-lock.json",
    "web/tsconfig.json", "web/eslint.config.js", "web/vite.config.ts",
    "web/playwright.config.ts", "web/public/homememo.svg",
}
SOURCE_TYPES = {
    "cmd": {".go"},
    "internal": {".go"},
    "migrations": {".sql"},
    "scripts": {".py"},
    "tests": {".py", ".go"},
    "web/src": {".ts", ".tsx", ".css"},
    "web/e2e": {".ts"},
}


def allowed(name):
    if name in FILES:
        return True
    path = PurePosixPath(name)
    if any(part.startswith(".") or part in {"docs", "records", "node_modules", "private"}
           for part in path.parts):
        return False
    return any(name.startswith(folder + "/") and path.suffix in suffixes
               for folder, suffixes in SOURCE_TYPES.items())


def main():
    index = subprocess.check_output(["git", "ls-files", "--stage", "-z"])
    if not index:
        sys.exit("Git 索引为空，尚无可检查的文件")
    failed = False
    for entry in index.rstrip(b"\0").split(b"\0"):
        metadata, raw_name = entry.split(b"\t", 1)
        mode, _, stage = metadata.split()
        name = raw_name.decode("utf-8", errors="replace")
        if mode not in (b"100644", b"100755") or stage != b"0" or not allowed(name):
            print(f"不允许的路径或文件类型：{name!r}", file=sys.stderr)
            failed = True
    if failed:
        sys.exit(1)
    print("Git 索引中的路径和文件类型检查通过。")


if __name__ == "__main__":
    main()
