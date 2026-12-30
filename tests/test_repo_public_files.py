"""检查 Git 忽略规则与路径检查器的公开文件例外。"""
from pathlib import Path
import subprocess
import tempfile
import unittest

from scripts.check_repo import allowed


class PublicFiles(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        subprocess.run(['git', 'init', '-q'], cwd=self.root, check=True)
        rules = Path(__file__).resolve().parents[1] / '.gitignore'
        (self.root / '.gitignore').write_bytes(rules.read_bytes())

    def test_root_files(self):
        for name in ('README.md', 'README.en.md', 'LICENSE'):
            with self.subTest(name=name):
                self.assertTrue(allowed(name))
                self.assertEqual(subprocess.run(
                    ['git', 'check-ignore', '-q', '--no-index', name],
                    cwd=self.root,
                ).returncode, 1)

    def test_private_documents(self):
        for name in ('AGENTS.md', 'draft.md', 'web/README.md', 'docs/LICENSE',
                     'records/README.en.md', 'private/family.sqlite'):
            with self.subTest(name=name):
                self.assertFalse(allowed(name))
