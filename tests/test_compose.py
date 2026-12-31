"""Check local-only publication and fail-closed storage defaults without Docker."""
from pathlib import Path
import unittest

from scripts.check_repo import allowed

ROOT = Path(__file__).resolve().parents[1]


class Compose(unittest.TestCase):
    def test_paths(self):
        for name in ("deploy/compose.yaml", "deploy/Dockerfile", "deploy/Dockerfile.dockerignore"):
            self.assertTrue(allowed(name))
        self.assertFalse(allowed("deploy/production.env"))

    def test_mount_and_network(self):
        config = (ROOT / "deploy/compose.yaml").read_text()
        self.assertIn('127.0.0.1:8787:8787', config)
        self.assertIn('create_host_path: false', config)
        self.assertIn('read_only: true', config)
        self.assertNotIn('-init', config)
        self.assertNotIn('network_mode: host', config)
        self.assertIn('HOMEMEMO_DATA:?', config)

    def test_image(self):
        rules = (ROOT / "deploy/Dockerfile.dockerignore").read_text().splitlines()
        self.assertEqual(rules[0], '**')
        self.assertNotIn('!web/**', rules)
        docker = (ROOT / "deploy/Dockerfile").read_text()
        self.assertNotIn("COPY . ", docker)
        self.assertIn("USER 1000:1000", docker)
        self.assertIn("-settings", docker)
