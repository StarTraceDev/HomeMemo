"""Exercise the Compose lifecycle with a disposable, synthetic archive."""
import json
import os
from pathlib import Path
import secrets
import shutil
import subprocess
import tempfile
import urllib.request


def main():
    if not shutil.which("docker"):
        raise SystemExit("Docker Compose unavailable; container verification did not run")
    root = Path(__file__).resolve().parents[1]
    project = "hmtest" + secrets.token_hex(6)
    with tempfile.TemporaryDirectory(prefix="hm-compose-") as directory:
        store = Path(directory) / "store"
        store.mkdir(mode=0o700)
        env = dict(os.environ, HOMEMEMO_DATA=str(store), HOMEMEMO_UID=str(os.getuid()),
                   HOMEMEMO_GID=str(os.getgid()))
        command = ["docker", "compose", "-p", project, "-f", str(root / "deploy/compose.yaml")]

        def compose(*args, data=None, check=True):
            return subprocess.run(command + list(args), env=env, check=check, input=data)

        compose("config", "--quiet")
        compose("build")
        try:
            password = secrets.token_urlsafe(24)
            compose("run", "--rm", "-T", "homememo", "-init", "/store/archive",
                    data=((password + "\n") * 2).encode())
            identity = json.loads((store / "settings/location.json").read_text())["id"]
            client = urllib.request.build_opener(urllib.request.ProxyHandler({}))
            for _ in range(2):
                compose("up", "-d", "--force-recreate", "--wait", "--wait-timeout", "100")
                with client.open("http://127.0.0.1:8787/healthz", timeout=5) as reply:
                    if reply.status != 204:
                        raise RuntimeError("unexpected health response")
                if (store / "archive/.homememo-id").read_text() != identity:
                    raise RuntimeError("archive identity changed")
            compose("down")
            store.rename(store.with_name("detached"))
            if compose("up", "-d", "--wait", "--wait-timeout", "15", check=False).returncode == 0 or store.exists():
                raise RuntimeError("absent mount accepted or recreated")
        finally:
            compose("down")


if __name__ == "__main__":
    main()
