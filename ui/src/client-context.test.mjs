import test from "node:test";
import assert from "node:assert/strict";
import { api, native } from "./api.js";
import { clientKeyboard, clientStorageKey, runtimeURL, setClientContext } from "./client-context.mjs";

function environment(t) {
  const saved = { fetch: globalThis.fetch, window: globalThis.window, location: globalThis.location };
  globalThis.location = new URL("http://localhost:17777/");
  globalThis.window = { webkit: { messageHandlers: { orvo: { postMessage: async () => true } } } };
  setClientContext({ mode: "remote", connection_id: "first", instance_id: "instance-one" });
  t.after(() => {
    setClientContext({ mode: "local", connection_id: "local" });
    for (const [key, value] of Object.entries(saved)) {
      if (value === undefined) delete globalThis[key]; else globalThis[key] = value;
    }
  });
}

test("an old API result cannot continue an action in a new remote environment", async (t) => {
  environment(t);
  let release;
  globalThis.fetch = (path, options) => {
    assert.equal(path, "/api/input/files/create");
    assert.equal(options.headers["X-Orvo-Connection"], "first");
    return new Promise((resolve) => { release = resolve; });
  };
  const pending = api("/input/files/create", { target: "browser" });
  setClientContext({ mode: "remote", connection_id: "second", instance_id: "instance-two" });
  release(new Response(JSON.stringify({ id: "old-upload" })));
  await assert.rejects(pending, (error) => error.code === "connection_changed");
});

test("a native picker finishing after a host switch cannot yield an upload handle", async (t) => {
  environment(t);
  let release;
  window.webkit.messageHandlers.orvo.postMessage = (request) => {
    assert.equal(request.connection_id, "first");
    return new Promise((resolve) => { release = resolve; });
  };
  const pending = native("chooseUploadFiles", { multiple: true });
  setClientContext({ mode: "remote", connection_id: "second" });
  release({ fileSelection: "old-file-handle", count: 1 });
  await assert.rejects(pending, (error) => error.code === "connection_changed");
});

test("quitting a remote client never calls a Orvo account endpoint", async (t) => {
  environment(t);
  globalThis.fetch = () => { throw new Error("quit must not call a runtime API"); };
  let request;
  window.webkit.messageHandlers.orvo.postMessage = async (value) => { request = value; return true; };
  await native("quitNow");
  assert.deepEqual(request, { action: "quitNow", connection_id: "first" });
});

const localGateway = (state) => ({
  mode: "local", desktop_gateway: true, connection_id: "local-view",
  connection: { state, error_code: state === "failed" ? "connection_lost" : "" },
});

test("quit reaches the desktop whether the selected CLI controller is connected or failed", async (t) => {
  environment(t);
  const calls = [];
  globalThis.fetch = () => assert.fail("quit must not depend on a controller HTTP request");
  window.webkit.messageHandlers.orvo.postMessage = ({ action }) => calls.push(action);
  for (const state of ["connected", "failed"]) {
    setClientContext(localGateway(state));
    calls.length = 0;
    await native("quitNow");
    assert.deepEqual(calls, ["quitNow"]);
  }
});

test("a native quit result from another connection generation is rejected", async (t) => {
  environment(t);
  setClientContext(localGateway("connected"));
  let release;
  window.webkit.messageHandlers.orvo.postMessage = () => new Promise((resolve) => { release = resolve; });
  globalThis.fetch = async () => Response.json({});
  const quitting = native("quitNow");
  setClientContext({ ...localGateway("failed"), connection_id: "replacement" });
  release(true);
  await assert.rejects(quitting, { code: "connection_changed" });
});

test("quit still reaches the desktop when the CLI HTTP listener is gone", async (t) => {
  environment(t);
  setClientContext({ mode: "local", connection_id: "local" });
  let requests = 0;
  globalThis.fetch = async () => { requests++; throw new TypeError("Failed to fetch"); };
  const actions = [];
  window.webkit.messageHandlers.orvo.postMessage = ({ action }) => actions.push(action);
  await native("quitNow");
  assert.deepEqual(actions, ["quitNow"]);
  assert.equal(requests, 0);
});

test("a native quit failure remains visible without calling a removed account endpoint", async (t) => {
  environment(t);
  setClientContext(localGateway("connected"));
  globalThis.fetch = async (path) => {
    assert.equal(path, "/api/diagnostics/events");
    return Response.json({});
  };
  window.webkit.messageHandlers.orvo.postMessage = async () => { throw new Error("native quit rejected"); };
  await assert.rejects(native("quitNow"), (error) => (error.cause || error).message === "native quit rejected");
});

test("quit uses the current connection after switching between local and remote views", async (t) => {
  environment(t);
  const calls = [];
  globalThis.fetch = () => assert.fail("quit must not call a Orvo account endpoint");
  window.webkit.messageHandlers.orvo.postMessage = (request) => calls.push(request);
  for (const context of [localGateway("connected"), { mode: "remote", connection_id: "remote-view" }]) {
    setClientContext(context);
    await native("quitNow");
  }
  assert.deepEqual(calls, [
    { action: "quitNow", connection_id: "local-view" },
    { action: "quitNow", connection_id: "remote-view" },
  ]);
});

test("an account device operation retains its host generation and rejects a late result", async (t) => {
  environment(t);
  let release;
  window.webkit.messageHandlers.orvo.postMessage = (request) => {
    assert.deepEqual(request, { action: "accountDevice", operation: "unlock", kind: "automatic", connection_id: "first" });
    return new Promise((resolve) => { release = resolve; });
  };
  const pending = native("accountDevice", { operation: "unlock", kind: "automatic" });
  setClientContext({ mode: "remote", connection_id: "second" });
  release({ unlocked: true });
  await assert.rejects(pending, (error) => error.code === "connection_changed");
});

test("stream URLs carry the generation while layout follows the persistent instance", (t) => {
  environment(t);
  assert.equal(runtimeURL("/browser/events?after=1"), "/api/browser/events?after=1&connection=first");
  const key = clientStorageKey("orvo-tab-layout");
  setClientContext({ mode: "remote", connection_id: "reconnected", instance_id: "instance-one" });
  assert.equal(clientStorageKey("orvo-tab-layout"), key);
  setClientContext({ mode: "remote", connection_id: "other", instance_id: "instance-two" });
  assert.notEqual(clientStorageKey("orvo-tab-layout"), key);
});

test("remote keyboard defaults follow the client and a saved choice does not alter server settings", (t) => {
  environment(t);
  const previous = globalThis.localStorage;
  const values = new Map();
  globalThis.localStorage = { getItem: (key) => values.get(key) ?? null };
  t.after(() => { if (previous === undefined) delete globalThis.localStorage; else globalThis.localStorage = previous; });
  const mac = { mode: "remote", client_platform: "darwin", instance_id: "linux-server" };
  const windows = { mode: "remote", client_platform: "windows", instance_id: "linux-server" };
  assert.equal(clientKeyboard("native", mac), "mac");
  assert.equal(clientKeyboard("mac", windows), "native");
  values.set(clientStorageKey("orvo-keyboard", mac), "native");
  assert.equal(clientKeyboard("mac", mac), "native");
  assert.equal(clientKeyboard("native", { ...mac, instance_id: "other-server" }), "mac");
  assert.equal(clientKeyboard("native", { mode: "local", client_platform: "darwin" }), "native");
});

test("remote plugin sync and bridge endpoints bind to the active connection header", async (t) => {
  environment(t);
  const headers = [];
  globalThis.fetch = async (path, options) => {
    headers.push([path, options.headers["X-Orvo-Connection"]]);
    return Response.json({ state: "done" });
  };
  await api("/client/plugins/sync");
  await api("/client/plugins/bridge", { plugin: "clock", shared: true });
  assert.deepEqual(headers, [
    ["/api/client/plugins/sync", "first"],
    ["/api/client/plugins/bridge", "first"],
  ]);
});
