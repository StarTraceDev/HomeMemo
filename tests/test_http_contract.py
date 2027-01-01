"""Verify the loopback service and browser use the published operation set."""
import json
import re
import unittest
from pathlib import Path

from scripts.check_repo import allowed

ROOT = Path(__file__).resolve().parents[1]


class HostedContract(unittest.TestCase):
    def test_routes(self):
        self.assertTrue(allowed("contracts/openapi.json"))
        self.assertFalse(allowed("contracts/private.json"))
        contract = json.loads((ROOT / "contracts/openapi.json").read_text())
        routes = {p.removeprefix("/api/v1/") for p in contract["paths"]
                  if p.startswith("/api/v1/")}
        upload = (ROOT / "web/src/features/media/upload.ts").read_text()
        handler = (ROOT / "internal/httpapi/upload.go").read_text()
        expected = {"uploads": {"post"}, "uploads/{id}": {"head", "patch"},
                    "uploads/{id}/complete": {"post"}}
        self.assertIn("'/api/v1/uploads'", upload)
        for path, methods in expected.items():
            self.assertEqual(set(contract["paths"]["/api/v1/" + path]), methods)
            for method in methods:
                self.assertIn("request('" + method.upper() + "'", upload)
                self.assertIn('r.Method == "' + method.upper() + '"', handler)
        routes -= expected.keys()
        browser = (ROOT / "web/src/shared/http.ts").read_text()
        self.assertEqual(set(re.findall(r"post(?:<[^>]*>)?\('([^']+)'", browser)), routes)
        server = (ROOT / "internal/httpapi/api.go").read_text()
        cases = server.split("switch path {")[1]
        actual = {path for line in cases.splitlines() if line.strip().startswith("case ")
                  for path in re.findall(r'"([^"]+)"', line)}
        self.assertEqual(actual | {"login", "logout", "recover"}, routes)
        self.assertEqual(contract["paths"]["/api/v1/login"]["post"]["security"], [])
        self.assertIn("session", contract["security"][0])
