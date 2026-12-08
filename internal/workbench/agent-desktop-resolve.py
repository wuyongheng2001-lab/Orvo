"""Resolve official Linux desktop releases; no installation or credentials.

Invoked by the existing guest desktop installer with architecture and provider.
Remote responses only select from fixed official HTTPS sources.
"""
import json
import re
import sys
import urllib.request
from urllib.parse import urlsplit


def read_json(url):
    request = urllib.request.Request(url, headers={"User-Agent": "Cage-Agents/0.2", "Accept": "application/json"})
    with urllib.request.urlopen(request, timeout=30) as response:
        data = response.read(2 * 1024 * 1024 + 1)
    if len(data) > 2 * 1024 * 1024:
        raise ValueError("release response too large")
    return json.loads(data)


def resolve(arch, provider):
    if arch not in ("amd64", "arm64"):
        raise ValueError("unsupported Linux architecture")
    if provider == "opencode":
        release = read_json("https://api.github.com/repos/anomalyco/opencode/releases/latest")
        name = f"opencode-desktop-linux-{arch}.deb"
        asset = next(a for a in release["assets"] if a["name"] == name)
        result = {"version": release["tag_name"].lstrip("v"), "url": asset["browser_download_url"]}
        digest = asset.get("digest", "")
        if digest.startswith("sha256:"):
            result["sha256"] = digest.split(":", 1)[1]
        return result
    if provider == "cursor":
        platform = "linux-x64" if arch == "amd64" else "linux-arm64"
        release = read_json(f"https://cursor.com/api/download?platform={platform}&releaseTrack=stable")
        return {"version": release["version"], "url": release["debUrl"]}
    if provider == "antigravity":
        releases = read_json("https://antigravity-hub-auto-updater-974169037036.us-central1.run.app/releases")
        valid = [r for r in releases if isinstance(r, dict)
                 and re.fullmatch(r"\d+(\.\d+){1,3}", str(r.get("version", "")))
                 and re.fullmatch(r"\d{1,24}", str(r.get("execution_id", "")))]
        if not valid:
            raise ValueError("no Antigravity release listed")
        release = max(valid, key=lambda r: tuple(map(int, r["version"].split("."))))
        folder = "linux-x64" if arch == "amd64" else "linux-arm"
        return {"version": release["version"], "url": "https://storage.googleapis.com/antigravity-public/antigravity-hub/"
                f"{release['version']}-{release['execution_id']}/{folder}/Antigravity.tar.gz"}
    raise ValueError("unknown desktop provider")


if __name__ == "__main__":
    try:
        print(json.dumps(resolve(sys.argv[1], sys.argv[2])))
    except (KeyError, ValueError, IndexError, StopIteration) as error:
        sys.exit(f"Could not resolve the official Linux release: {error}")
