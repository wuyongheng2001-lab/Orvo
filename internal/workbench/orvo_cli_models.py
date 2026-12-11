"""Read model catalogues without starting any conversations."""
import http.client
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile


def codex_models(binary, env, cwd):
    args = [binary, "-c", "features.hooks=false", "-c", "features.plugins=false",
            "app-server", "--listen", "stdio://"]
    with subprocess.Popen(args, cwd=cwd, env=env, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL, text=True, encoding="utf-8") as child:
        def send(method, params, request_id=None):
            request = {"method": method, "params": params}
            if request_id is not None:
                request["id"] = request_id
            child.stdin.write(json.dumps(request) + "\n")
            child.stdin.flush()

        def receive(request_id):
            for _ in range(128):
                line = child.stdout.readline(2 * 1024 * 1024)
                if not line:
                    break
                reply = json.loads(line)
                if reply.get("id") == request_id and not reply.get("method"):
                    return reply["result"]
            raise ValueError("model catalogue unavailable")

        try:
            send("initialize", {"clientInfo": {"name": "orvo", "version": "1"}}, 1)
            receive(1)
            send("initialized", {})
            options = []
            params = {"includeHidden": False, "limit": 100}
            for request_id in range(2, 5):
                send("model/list", params, request_id)
                result = receive(request_id)
                options.extend({"id": row["model"], "label": row.get("displayName") or row["model"]}
                               for row in result["data"] if not row.get("hidden"))
                cursor = result.get("nextCursor")
                if not cursor:
                    break
                params["cursor"] = cursor
            return options
        finally:
            if child.poll() is None:
                child.kill()


def copilot_models(binary, env, cwd):
    # Use the SDK's model-list RPC without creating a chat session or prompt.
    request = b'{"jsonrpc":"2.0","id":1,"method":"models.list","params":{}}'
    frame = b"Content-Length: %d\r\n\r\n" % len(request) + request
    with subprocess.Popen([binary, "--headless", "--stdio"], cwd=cwd, env=env,
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL) as child:
        try:
            child.stdin.write(frame)
            child.stdin.flush()
            for _ in range(32):
                headers = http.client.parse_headers(child.stdout)
                size = int(headers.get("Content-Length", 0))
                if not 0 < size <= 2 * 1024 * 1024:
                    raise ValueError("invalid model catalogue response size")
                reply = json.loads(child.stdout.read(size))
                if reply.get("id") == 1:
                    return [{"id": row["id"], "label": row.get("name") or row["id"]}
                            for row in reply["result"]["models"]]
            raise ValueError("model catalogue unavailable")
        finally:
            if child.poll() is None:
                child.kill()


def command_models(agent, binary, env, cwd):
    args = {
        "antigravity": ["models"],
        "opencode": ["models"],
        "cursor": ["--list-models"],
    }[agent]
    result = subprocess.run([binary, *args], cwd=cwd, env=env, stdin=subprocess.DEVNULL,
                            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, check=True,
                            timeout=7, text=True, encoding="utf-8")
    options = []
    for line in result.stdout.splitlines():
        line = re.sub(r"\x1b\[[0-?]*[ -/]*[@-~]", "", line).strip()
        if agent == "antigravity":
            model, found, label = line.partition("\t")
        elif agent == "opencode":
            model, found, label = line, "/" in line, line
        else:
            line = line.removeprefix("- ").removeprefix("• ")
            model, found, label = line.partition(" - ")
        if found and re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.:/+@-]{0,127}", model.strip()):
            options.append({"id": model.strip(), "label": label.strip() or model.strip()})
    return options


def main():
    agent, command = sys.argv[1:]
    binary = shutil.which(command)
    if not binary:
        print("[]")
        return
    env = {**os.environ, "DISABLE_AUTOUPDATER": "1", "CI": "1", "NO_COLOR": "1", "TERM": "dumb"}
    rpc_catalogs = {"codex": codex_models, "copilot": copilot_models}
    try:
        with tempfile.TemporaryDirectory(prefix="orvo-models-") as cwd:
            options = (rpc_catalogs[agent](binary, env, cwd) if agent in rpc_catalogs
                       else command_models(agent, binary, env, cwd))
    except (KeyError, OSError, TypeError, ValueError, http.client.HTTPException, subprocess.SubprocessError):
        options = []
    print(json.dumps(options[:300], ensure_ascii=False))


if __name__ == "__main__":
    main()
