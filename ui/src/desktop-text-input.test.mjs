import assert from "node:assert/strict";
import test from "node:test";
import { commitDesktopText } from "./desktop-text-input.mjs";

test("committed Pinyin can use VNC when the editor has no native context", async () => {
  const paste = [];
  const request = () => assert.fail("no input session should start without a context");
  await commitDesktopText(request, { available: false }, "你好", () => true, text => paste.push(text));
  await assert.rejects(commitDesktopText(request, { available: false }, "不要输入", () => false, text => paste.push(text)));
  assert.deepEqual(paste, ["你好"]);
});

test("a failed native text commit never plays back through VNC", async () => {
  const requests = [];
  const request = async value => {
    requests.push(value);
    return { available: value.mode === "begin" };
  };
  await assert.rejects(commitDesktopText(request, { available: true, context: "current" }, "你好", () => true,
    () => assert.fail("the native attempt may already have reached the editor")));
  assert.deepEqual(requests.map(({ mode }) => mode), ["begin", "commit"]);
  assert.equal(requests[1].text, "你好");
});
