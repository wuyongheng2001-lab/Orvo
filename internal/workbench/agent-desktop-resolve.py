"""Resolve official Linux desktop releases; no installation or credentials.

Invoked by the existing guest desktop installer with architecture and provider.
Remote responses only select from fixed official HTTPS sources.
"""
import json
import re
import sys
import urllib.request
from urllib.error import URLError
from urllib.parse import urlsplit


def read_json(url):
    request = urllib.request.Request(url, headers={"User-Agent": "Orvo-Agents/0.2", "Accept": "application/json"})
    with urllib.request.urlopen(request, timeout=30) as response:
        data = response.read(2 * 1024 * 1024 + 1)
    if len(data) > 2 * 1024 * 1024:
        raise ValueError("release response too large")
    return json.loads(data)


def grok_release(arch):
    # Grok's official download page currently links Cursor-hosted Grok Build
    # packages. Follow that page, rather than silently substituting Cursor.
    request = urllib.request.Request("https://grok.com/product/download", headers={"User-Agent": "Orvo/0.2"})
    with urllib.request.urlopen(request, timeout=30) as response:
        raw = response.read(2 * 1024 * 1024 + 1)
    if len(raw) > 2 * 1024 * 1024:
        raise ValueError("release response too large")
    platform = "linux-x64-deb" if arch == "amd64" else "linux-arm64-deb"
    links = re.findall(r"https://api2\.cursor\.sh/updates/download/golden/" + platform + r"/cursor/(\d+(?:\.\d+){1,3})(?=[\s\"'<\\])", raw.decode("utf-8"))
    if not links:
        raise ValueError("Grok's official page has no supported Linux package")
    track = max(links, key=lambda v: tuple(map(int, v.split("."))))
    # The vendor CDN rejects HEAD. A one-byte range obtains the resolved URL
    # without downloading the application during release discovery.
    request = urllib.request.Request(f"https://api2.cursor.sh/updates/download/golden/{platform}/cursor/{track}", headers={"User-Agent": "Orvo/0.2", "Range": "bytes=0-0"})
    with urllib.request.urlopen(request, timeout=30) as response:
        url = response.url
        response.read(1)
    parts = urlsplit(url)
    match = re.search(r"/cursor_(\d+(?:\.\d+){1,3})_" + arch + r"\.deb$", parts.path)
    if parts.scheme != "https" or parts.hostname != "downloads.cursor.com" or parts.username or parts.password or parts.port not in (None, 443) or not match:
        raise ValueError("Grok returned an unexpected Linux package")
    # Extract only the payload into this app's private release directory. Its
    # package name is 'cursor'; installing it globally would replace Cursor.
    return {"version": match[1], "url": url, "format": "deb"}


def resolve(arch, provider):
    if arch not in ("amd64", "arm64"):
        raise ValueError("unsupported Linux architecture")
    if provider in ("opencode", "copilot"):
        repo = "anomalyco/opencode" if provider == "opencode" else "github/app"
        release = read_json(f"https://api.github.com/repos/{repo}/releases/latest")
        platform = "x64" if arch == "amd64" else "arm64"
        name = f"opencode-desktop-linux-{arch}.deb" if provider == "opencode" else f"GitHub-Copilot-linux-{platform}.deb"
        asset = next(a for a in release["assets"] if a["name"] == name)
        result = {"version": release["tag_name"].lstrip("v"), "url": asset["browser_download_url"]}
        digest = asset.get("digest", "")
        if digest.startswith("sha256:"):
            result["sha256"] = digest.split(":", 1)[1]
        return result
    if provider == "grok":
        return grok_release(arch)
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
    except (KeyError, ValueError, IndexError, StopIteration, URLError) as error:
        sys.exit(f"Could not resolve the official Linux release: {error}")
