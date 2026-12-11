"""Read version metadata from the official sources used by the built-in agents."""
import gzip
import io
import json
import re
import subprocess
import sys
import urllib.request
from functools import cmp_to_key
from urllib.error import HTTPError, URLError
from urllib.parse import quote


def read(url, limit=2 * 1024 * 1024):
    request = urllib.request.Request(url, headers={"User-Agent": "Orvo-Agents/0.2"})
    with urllib.request.urlopen(request, timeout=8) as response:
        data = response.read(limit + 1)
    if len(data) > limit:
        raise ValueError("version metadata is too large")
    return data


def apt_compare(left, right):
    if left == right:
        return 0
    return 1 if subprocess.run(["dpkg", "--compare-versions", left, "gt", right]).returncode == 0 else -1


def apt_latest(arch, repository, suite, components, package):
    versions = []
    for component in components.split():
        url = f"{repository.rstrip('/')}/dists/{suite}/{component}/binary-{arch}/Packages"
        try:
            with gzip.GzipFile(fileobj=io.BytesIO(read(url + ".gz"))) as archive:
                index = archive.read(8 * 1024 * 1024 + 1)
        except HTTPError as error:
            if error.code != 404:
                raise
            index = read(url)
        if len(index) > 8 * 1024 * 1024:
            raise ValueError("package index is too large")
        for record in re.split(r"\n\s*\n", index.decode("utf-8").replace("\r\n", "\n")):
            fields = re.findall(r"^(Package|Version): (\S+)$", record, re.MULTILINE)
            fields = dict(fields)
            version = fields.get("Version", "")
            if fields.get("Package") == package and re.fullmatch(r"[0-9][A-Za-z0-9.+:~_-]{0,95}", version):
                versions.append(version)
    return max(versions, key=cmp_to_key(apt_compare), default="")


def cli_latest(arch, agent, package, installer):
    if package:
        return json.loads(read("https://registry.npmjs.org/" + quote(package, safe="@") + "/latest"))["version"]
    if agent == "antigravity":
        manifest = "https://antigravity-cli-auto-updater-974169037036.us-central1.run.app/manifests"
        return json.loads(read(f"{manifest}/linux_{arch}.json"))["version"]
    if agent == "grok":
        try:
            return read("https://x.ai/cli/unified/latest", 512).decode().strip()
        except URLError:
            return read("https://storage.googleapis.com/grok-build-public-artifacts/cli/unified/latest", 512).decode().strip()
    if agent == "cursor":
        script = read(installer, 128 * 1024).decode()
        match = re.search(r'https://downloads\.cursor\.com/lab/([0-9][A-Za-z0-9.-]+)/', script)
        return match[1] if match else ""
    return ""


if __name__ == "__main__":
    try:
        source, arch, *arguments = sys.argv[1:]
        if arch not in ("amd64", "arm64"):
            raise ValueError("unsupported architecture")
        version = (apt_latest if source == "apt" else cli_latest)(arch, *arguments)
        if not isinstance(version, str) or not re.fullmatch(r"[0-9][A-Za-z0-9.+:~_-]{0,95}", version):
            version = ""
    except (KeyError, OSError, ValueError):
        version = ""
    print(json.dumps({"version": version}))
