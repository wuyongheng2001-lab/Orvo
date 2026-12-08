import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";
import test from "node:test";

// Execute the actual controller functions without a browser, package manager,
// or systemd. Missing applications must be rejected before privileged actions.
const source = readFileSync(new URL("./browser-agent.mjs", import.meta.url), "utf8");
const functions = source.slice(source.indexOf("async function ensureEditor()"), source.indexOf("async function restartEditor("));
const restart = source.slice(source.indexOf("async function restartEditor("), source.indexOf("\n}", source.indexOf("async function restartEditor(")) + 2);
function fixture(installed, failActivation = false) {
  const calls = [];
  const context = vm.createContext({
    existsSync: () => installed,
    runFile: async (file, args) => {
      calls.push([file, ...args]);
      if (failActivation) throw new Error("activation failed");
    },
    config: { workspace: "/work", editorPassword: "fixture-secret" },
    targets: new Map(),
    fetch: async () => {
      calls.push(["http"]);
      return { ok: true, headers: { getSetCookie: () => ["session=fixture; HttpOnly"] } };
    },
    cdp: async () => {},
    newTab: async url => { calls.push(["tab", url]); return { id: "editor" }; },
    URLSearchParams, AbortSignal, Date,
  });
  vm.runInContext(functions + "\n" + restart, context);
  return { context, calls };
}

test("opening or restarting a missing editor gives manual installation guidance without system changes", async () => {
  for (const action of ["editor", "restartEditor"]) {
    const { context, calls } = fixture(false);
    await assert.rejects(context[action]("/work"), /尚未安装 code-server.*自行安装/);
    assert.deepEqual(calls, []);
  }
});

test("a manually installed editor activates its private listener and opens the requested project", async () => {
  const { context, calls } = fixture(true);
  assert.equal((await context.editor("/work/my project")).id, "editor");
  assert.deepEqual(calls, [
    ["/usr/bin/sudo", "/usr/bin/systemctl", "start", "code-editor.socket"],
    ["http"],
    ["tab", "http://127.0.0.1:18080/?folder=%2Fwork%2Fmy%20project"],
  ]);
});

test("editor activation errors remain visible without navigation or installation", async () => {
  const { context, calls } = fixture(true, true);
  await assert.rejects(context.editor("/work"), /activation failed/);
  assert.equal(calls.length, 1);
});
