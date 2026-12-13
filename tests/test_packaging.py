from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))
from metadata import check, load, validate


class PackagingTests(unittest.TestCase):
    def test_manifest(self):
        check()
        for invalid in ("tos-demo", "../escape", "-app", "abc;touch", "UPPER", "a" * 25, "last-", "root", "admin", "docker"):
            with self.subTest(invalid=invalid), self.assertRaises(ValueError):
                validate(dict(load(), id=invalid))

    def test_metadata_injection_and_types(self):
        for key, value in (("version", "01.0.0"), ("publisher", "Owner\nDepends: evil"), ("email", "a@b.com\nx"), ("help", "https://user:secret@example.com"), ("beta", "false"), ("name", {})):
            with self.subTest(key=key), self.assertRaises(ValueError):
                validate(dict(load(), **{key: value}))

    def test_installer_keeps_data_and_rejects_symlinks(self):
        with tempfile.TemporaryDirectory(prefix="tos-install-test-") as temp:
            root = Path(temp)
            app = root / "app"
            app.mkdir()
            (app / "data").mkdir()
            (app / "data/keep").write_text("user data")
            (app / "webui").mkdir()
            (app / "webui" / "index.html").write_text("old")
            (app / "webui" / "stale.js").write_text("old resource")
            (root / "web").mkdir()
            (root / "web/index.html").write_text("new")
            subprocess.run(["tar", "-cjf", str(app / "webui.bz2"), "-C", str(root / "web"), "."], check=True)
            fake_bin = root / "bin"
            fake_bin.mkdir()
            for name, script in (("systemctl", "exit 0"), ("id", "exit 1"), ("getent", "echo test-app:x:823:"), ("groupadd", "exit 99")):
                path = fake_bin / name
                path.write_text("#!/bin/sh\n" + script + "\n")
                path.chmod(0o755)
            import os
            env = dict(os.environ, PATH=str(fake_bin) + os.pathsep + os.environ["PATH"])
            source = (ROOT / "packaging/debian/postinst.in").read_text().replace("@APP_ID@", "test-app").replace("app=/usr/local/test-app", "app='" + str(app) + "'")
            installer = root / "postinst"
            installer.write_text(source)
            subprocess.run(["/bin/bash", str(installer), "configure"], check=True, env=env, capture_output=True)
            self.assertEqual((app / "webui/index.html").read_text(), "new")
            self.assertFalse((app / "webui/stale.js").exists())
            self.assertEqual((app / "data/keep").read_text(), "user data")
            if (app / "webui").exists():
                (app / "webui" / "index.html").unlink()
                (app / "webui").rmdir()
            (app / "webui").symlink_to(root / "web", target_is_directory=True)
            result = subprocess.run(["/bin/bash", str(installer), "configure"], env=env, capture_output=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertEqual((root / "web/index.html").read_text(), "new")
            (app / "webui").unlink()
            (app / "webui").mkdir()
            (app / "webui" / "index.html").write_text("new")


if __name__ == "__main__":
    unittest.main()
