import hashlib
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

from scripts import package_desktop as package


class PackagingTests(unittest.TestCase):
    def setUp(self):
        work = tempfile.TemporaryDirectory()
        self.addCleanup(work.cleanup)
        self.folder = Path(work.name)

    def test_offline_tool_licenses(self):
        module = self.folder / "example"
        module.mkdir()
        with self.assertRaises(FileNotFoundError):
            package.tool_notices({"sample v1": module})
        (module / "LICENSE").write_text("sample license", encoding="utf-8")
        notices = package.tool_notices({"sample v1": module})
        self.assertIn("sample v1", notices)
        self.assertIn("sample license", notices)

    def test_reject_missing_or_online_webview(self):
        path = self.folder / "runtime.exe"
        with self.assertRaises(FileNotFoundError):
            package.check_webview(path, "a" * 64)
        path.write_bytes(b"MZ" + bytes(2000000))
        with self.assertRaisesRegex(ValueError, "standalone"):
            package.check_webview(path, package.sha256(path))

    def test_require_matching_webview_digest(self):
        path = self.folder / "runtime.exe"
        path.write_bytes(b"MZ" + bytes(100))
        with patch.object(package, "MIN_RUNTIME_SIZE", 100):
            with self.assertRaisesRegex(ValueError, "SHA-256"):
                package.check_webview(path, "a" * 64)
            package.check_webview(path, hashlib.sha256(path.read_bytes()).hexdigest())

    def test_reject_unexpected_version_input(self):
        for version in ("", "../app", "0.1", "1.2.3\n", "1.2.3;echo", "v1.0.0"):
            with self.subTest(version=version), self.assertRaises(ValueError):
                package.version_number(version)
        self.assertEqual(package.version_number("0.1.0"), "0.1.0")

    def test_linux_package_layout(self):
        binary = self.folder / "binary"
        binary.write_bytes(b"test")
        stage = self.folder / "linux"
        package.linux_layout(stage, binary, "0.1.0")
        entry = (stage / "usr/share/applications/homememo.desktop").read_text()
        self.assertIn("Exec=/usr/bin/homememo\n", entry)
        self.assertTrue((stage / "usr/bin/homememo").stat().st_mode & 0o111)
        self.assertTrue((stage / "usr/share/icons/hicolor/scalable/apps/homememo.svg").is_file())
        control = (stage / "DEBIAN/control").read_text()
        for name in ("Architecture: amd64", "libgtk-3-0t64", "libwebkit2gtk-4.1-0"):
            self.assertIn(name, control)

    def test_linux_requires_supported_build_host(self):
        release = self.folder / "os-release"
        release.write_text('ID=ubuntu\nVERSION_ID="24.04"\n')
        self.assertTrue(package.ubuntu_2404(release))
        for source in ('ID=debian\nVERSION_ID="24.04"', 'ID=ubuntu\nVERSION_ID=22.04', ''):
            release.write_text(source)
            self.assertFalse(package.ubuntu_2404(release))

    def test_windows_cli_requires_offline_runtime_and_digest(self):
        for extra in ([], ["--webview2", "runtime.exe"], ["--sha256", "a" * 64]):
            result = subprocess.run(
                [sys.executable, package.__file__, "windows", "--out", self.folder, *extra],
                capture_output=True, text=True, check=False)
            self.assertEqual(result.returncode, 2)
            self.assertIn("provide --webview2", result.stderr)
            self.assertEqual(list(self.folder.iterdir()), [])

    def test_package_output_cannot_be_tracked(self):
        with self.assertRaises(ValueError):
            package.output_folder(package.ROOT / "deploy")
        self.assertEqual(package.output_folder(self.folder), self.folder.resolve())

    def test_desktop_embeds_native_sqlite(self):
        for target, arch in (("darwin", "arm64"), ("darwin", "amd64"), ("windows", "amd64"), ("linux", "amd64")):
            with self.subTest(target=target, arch=arch), patch.object(package, "run") as run:
                package.compile_app(self.folder / "app", target, arch)
                args, kwargs = run.call_args
                self.assertEqual(kwargs["env"]["CGO_ENABLED"], "1")
                self.assertIn("sqlite_fts5", args[args.index("-tags") + 1].split(","))

    def test_mac_metadata(self):
        info = package.mac_info("0.1.0")
        self.assertEqual(info["CFBundleExecutable"], "HomeMemo")
        self.assertEqual(info["CFBundleShortVersionString"], "0.1.0")
        self.assertEqual(info["CFBundlePackageType"], "APPL")
        self.assertEqual(info["LSMinimumSystemVersion"], "13.0")
