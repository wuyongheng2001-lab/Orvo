"""Offline contract checks for official release selection and private payloads."""
import importlib.util
import io
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).parent
spec = importlib.util.spec_from_file_location("agent_releases", ROOT / "agent-desktop-resolve.py")
resolver = importlib.util.module_from_spec(spec)
spec.loader.exec_module(resolver)


class Response(io.BytesIO):
    def __init__(self, text=b"", url=""):
        super().__init__(text)
        self.url = url


class Releases(unittest.TestCase):
    def test_copilot_uses_official_repository_and_matching_cpu_and_digest(self):
        for arch, platform in [("amd64", "x64"), ("arm64", "arm64")]:
            asset = {"name": f"GitHub-Copilot-linux-{platform}.deb", "browser_download_url": "https://github.com/github/app/releases/download/v1.2.3/test.deb", "digest": "sha256:" + "a" * 64}
            with patch.object(resolver, "read_json", return_value={"tag_name": "v1.2.3", "assets": [asset]}) as read:
                result = resolver.resolve(arch, "copilot")
            read.assert_called_once_with("https://api.github.com/repos/github/app/releases/latest")
            self.assertEqual(result, dict(version="1.2.3", url=asset["browser_download_url"], sha256="a" * 64))

    def test_grok_page_selects_its_package_and_does_not_install_cursor(self):
        for arch, platform in [("amd64", "x64"), ("arm64", "arm64")]:
            url = f"https://downloads.cursor.com/production/hash/linux/{platform}/deb/cursor_3.33.23_{arch}.deb"
            page = f'<a href="https://api2.cursor.sh/updates/download/golden/linux-{platform}-deb/cursor/3.33">Linux</a>'.encode()
            with patch.object(resolver.urllib.request, "urlopen", side_effect=[Response(page), Response(url=url)]) as opened:
                result = resolver.resolve(arch, "grok")
            self.assertEqual(opened.call_args_list[0].args[0].full_url, "https://grok.com/product/download")
            self.assertEqual(opened.call_args_list[1].args[0].get_method(), "GET")
            self.assertEqual(opened.call_args_list[1].args[0].get_header("Range"), "bytes=0-0")
            self.assertEqual(result, dict(version="3.33.23", url=url, format="deb"))

    def test_grok_rejects_missing_release_and_unexpected_redirects(self):
        with patch.object(resolver.urllib.request, "urlopen", return_value=Response(b"No Linux")):
            with self.assertRaises(ValueError): resolver.resolve("amd64", "grok")
        page = b'<a href="https://api2.cursor.sh/updates/download/golden/linux-x64-deb/cursor/3.33">Linux</a>'
        for url in ["https://attacker.example/cursor_3.33.23_amd64.deb", "https://downloads.cursor.com/cursor_3.33.23_arm64.deb", "https://user@downloads.cursor.com/cursor_3.33.23_amd64.deb"]:
            with patch.object(resolver.urllib.request, "urlopen", side_effect=[Response(page), Response(url=url)]):
                with self.assertRaises(ValueError): resolver.resolve("amd64", "grok")

    def test_no_unknown_platform_or_provider(self):
        for arch, provider in [("riscv64", "grok"), ("amd64", "unknown")]:
            with self.assertRaises(ValueError): resolver.resolve(arch, provider)

    def test_package_layout_preserved_but_tar_container_folder_removed(self):
        script = (ROOT / "linux-app-install.sh").read_text(encoding="utf8")
        place = script.split("<<'PLACE'\n", 1)[1].split("\nPLACE", 1)[0]
        for archive_format in ["deb", "tar"]:
            with tempfile.TemporaryDirectory() as directory:
                base = Path(directory)
                program = base / "staging/usr/share/cursor/grokbuild"
                program.parent.mkdir(parents=True)
                program.write_text("fixture")
                result = subprocess.run([sys.executable, "-X", "utf8", "-I", "-", str(base / "staging"), str(base / "release"), archive_format], input=place, text=True, encoding="utf8", errors="replace", capture_output=True)
                self.assertEqual(result.returncode, 0, result.stderr)
                relative = "usr/share/cursor/grokbuild" if archive_format == "deb" else "share/cursor/grokbuild"
                self.assertEqual((base / "release" / relative).read_text(), "fixture")

    def test_release_format_is_validated_before_extraction(self):
        script = (ROOT / "linux-app-install.sh").read_text(encoding="utf8")
        check = script.split("<<'CHECK'\n", 1)[1].split("\nCHECK", 1)[0]
        for archive_format, code in [("deb", 0), ("tar", 0), ("../deb", 1), ([], 1)]:
            with tempfile.TemporaryDirectory() as directory:
                path = Path(directory) / "release.json"
                path.write_text(json.dumps(dict(version="1.2.3", url="https://downloads.cursor.com/app.deb", format=archive_format)))
                result = subprocess.run([sys.executable, "-X", "utf8", "-I", "-", str(path), "downloads.cursor.com"], input=check, text=True, encoding="utf8", errors="replace", capture_output=True)
                self.assertEqual(result.returncode, code, result.stderr)


if __name__ == "__main__":
    unittest.main()
