// Run against the UI development server. The guest is a small RFB fixture.
import assert from "node:assert/strict";
import { setTimeout as delay } from "node:timers/promises";
import { chooseInline, createWorkbench } from "./workbench-fixture.mjs";

const agents = new Map(["codex", "opencode", "cursor", "antigravity", "linux-desktop"].map((id, index) => [id, {
  id: String(index + 1).repeat(24), opens: 0, closes: 0, statusReads: 0, running: true,
  frame: index + 1, updates: [], keys: [], samples: [], sizes: [],
}]));

function connectDisplay(socket, agent) {
  agent.opens++;
  socket.onClose(() => agent.closes++);
  let initialization = 0;
  const frame = (kind) => {
    const received = Date.now();
    if (kind) agent.frame += 4;
    // RFB FramebufferUpdate containing one raw RGBX pixel at (0, 0).
    const pixel = Buffer.from([0, 0, 0, 1, 0, 0, 0, 0, 0, 1, 0, 1, 0, 0, 0, 0, agent.frame, 0, 0, 0]);
    socket.send(pixel);
    if (kind) agent.samples.push({ kind, received, sent: Date.now(), red: agent.frame });
  };
  agent.frameForInput = frame;
  socket.onMessage(message => {
    const bytes = Buffer.from(message);
    agent.messages ??= [];
    if (agent.messages.length < 12) agent.messages.push([bytes[0], bytes.length]);
    if (initialization++ < 3) {
      if (initialization === 1) socket.send(Buffer.from([1, 1])); // RFB None, fixture only.
      if (initialization === 2) socket.send(Buffer.alloc(4));
      if (initialization === 3) {
        const init = Buffer.alloc(28);
        init.writeUInt16BE(32, 0);
        init.writeUInt16BE(24, 2);
        init.set([32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 0, 8, 16], 4);
        init.writeUInt32BE(4, 20);
        init.write("test", 24);
        socket.send(init);
      }
      return;
    }
    if (bytes[0] === 3 && bytes[1] === 0) {
      frame();
      socket.send(Buffer.from([150]));
      socket.send(Buffer.from([248, 0, 0, 0, 128, 0, 0, 1, 0]));
    } else if (bytes[0] === 150) {
      agent.updates.push(bytes[1]);
      if (!bytes[1]) socket.send(Buffer.from([150]));
    } else if (bytes[0] === 248 && bytes[4] & 128) {
      bytes[4] = 0;
      socket.send(bytes);
    } else if (bytes[0] === 4) {
      agent.keys.push([bytes[1], bytes.readUInt32BE(4)]);
      if (bytes[1] && bytes.readUInt32BE(4) === 97) frame("English");
    }
  });
  socket.send(Buffer.from("RFB 003.008\n"));
}

const diagnostics = [];
const fixture = await createWorkbench({ deviceScaleFactor: 2, waitForReady: false, beforeNavigate: async (page, state) => {
  await page.addInitScript(() => Object.defineProperty(navigator, "platform", { value: "Win32" }));
  page.on("console", message => {
    if (["warning", "error"].includes(message.type())) diagnostics.push(message.text());
  });
  Object.assign(state.status, { vm_running: true, ready: true, account_desktops_supported: false, keyboard: "native" });
  for (const cli of Object.values(state.agentCLIs)) Object.assign(cli, { installed: true, version: "fixture-cli-version" });
  state.status.job = { id: "vm-start", kind: "start", running: false, log: "Previous VM startup log" };
  await page.route(/\/api\/desktop-apps\/orvo(?:-system)?\/[^/]+\/(status|vnc-credentials|resize|stop)$/, route => {
    const [id, action] = new URL(route.request().url()).pathname.split("/").slice(-2);
    const agent = agents.get(id);
    if (!agent) return route.fallback();
    if (action === "status") {
      agent.statusReads++;
      return route.fulfill({ json: { id: agent.id, installed: true, running: agent.running, error: agent.error, log: agent.log } });
    }
    if (action === "stop") {
      agent.running = false;
      return route.fulfill({ json: { local: true } });
    }
    if (action === "resize") {
      const size = route.request().postDataJSON();
      agent.sizes.push(size);
      return route.fulfill({ json: size });
    }
    return route.fulfill({ json: { password: "", native_input: true, display_scale: 2, dynamic_scale: true } });
  });
  await page.routeWebSocket(/\/api\/desktop-apps\/orvo(?:-system)?\/[^/]+\/(vnc|input)(?:\?|$)/, socket => {
    const [id, endpoint] = new URL(socket.url()).pathname.split("/").slice(-2);
    const agent = agents.get(id);
    if (!agent) return socket.close();
    if (endpoint === "vnc") return connectDisplay(socket, agent);
    socket.onMessage(message => {
      const value = JSON.parse(message.toString());
      socket.send(JSON.stringify({ available: true, context: "1".repeat(32), rect: [5, 5, 1, 2] }) + "\n");
      if (value.mode === "commit" && value.text === "你") agent.frameForInput("Pinyin commit");
    });
  });
}});

try {
  const { page, errors } = fixture;
  // Playwright supplies an extra prototype level. Expose the channel methods
  // and event hooks as own properties so noVNC recognizes the mock channel.
  await page.evaluate(() => {
    window.WebSocket = class extends window.WebSocket {
      constructor(...args) {
        super(...args);
        for (const method of ["send", "close"]) this[method] = this[method].bind(this);
        for (const property of ["binaryType", "onerror", "onmessage", "onopen"]) {
          Object.defineProperty(this, property, {
            enumerable: true,
            get: () => super[property],
            set: value => { super[property] = value; },
          });
        }
      }
    };
  });
  const nav = page.getByRole("group", { name: "Agents", exact: true });
  const select = name => nav.getByRole("button", { name, exact: true }).click();
  const pixel = (name, red) => page.waitForFunction(([title, expected]) => {
    const pane = [...document.querySelectorAll(".plugin-desktop-app:not([hidden])")]
      .find(node => node.getAttribute("aria-label") === title);
    const canvas = pane?.querySelector("canvas");
    return canvas?.getContext("2d").getImageData(0, 0, 1, 1).data[0] === expected ? Date.now() : 0;
  }, [name, red], { timeout: 6000 }).then(async handle => {
    const time = await handle.jsonValue();
    await handle.dispose();
    return time;
  });
  const codex = agents.get("codex"), opencode = agents.get("opencode");
  await select("Codex");
  await pixel("Codex", codex.frame);
  await select("OpenCode");
  await pixel("OpenCode", opencode.frame);
  assert.deepEqual(codex.updates.slice(0, 2), [1, 0]);
  await select("Cursor");
  await pixel("Cursor", agents.get("cursor").frame);
  const backgroundReads = opencode.statusReads;
  for (let i = 0; i < 3; i++) {
    await select("Codex");
    await pixel("Codex", codex.frame);
    await select("Cursor");
    await pixel("Cursor", agents.get("cursor").frame);
  }
  assert.equal(opencode.statusReads, backgroundReads, "switching pages must not restart background status refresh");
  assert.equal(codex.opens, 1);
  assert.equal(codex.closes, 0);
  assert.equal(opencode.opens, 1);
  assert.equal(opencode.closes, 0);

  const waitForSize = (id, larger, previousWidth = 0) => page.waitForResponse(response => {
    if (!response.ok() || !new URL(response.url()).pathname.endsWith(`/${id}/resize`)) return false;
    const { width, height } = response.request().postDataJSON();
    return width > previousWidth && (width * height > 1920 * 1080) === larger;
  });
  const desktopQuality = page.getByRole("combobox", { name: "桌面画质", exact: true });
  const openAppearance = async () => {
    await page.getByRole("button", { name: /^设置/ }).click();
    await page.getByRole("button", { name: "外观", exact: true }).click();
    await desktopQuality.waitFor();
  };
  const back = page.getByRole("button", { name: "返回工作台", exact: true });
  const cliTools = page.getByRole("region", { name: "命令行工具", exact: true });
  await select("Codex");
  await cliTools.getByRole("button", { name: "运行 CLI", exact: true }).waitFor();
  assert.equal(await cliTools.getByText(/fixture-cli-version/).count(), 0);
  assert.equal(await desktopQuality.count(), 0);
  await openAppearance();
  assert.equal(await desktopQuality.getAttribute("value"), "smooth");
  const backgroundSizes = opencode.sizes.length;
  await chooseInline(desktopQuality, "sharp");
  await Promise.all([waitForSize("codex", true), back.click()]);
  assert.equal(await page.evaluate(() => JSON.parse(localStorage.getItem("orvo-desktop-quality"))), "sharp");
  assert.equal(opencode.sizes.length, backgroundSizes, "changing quality must keep background displays idle");
  assert.deepEqual([codex.opens, codex.closes], [1, 0], "changing quality must preserve the VNC connection");

  const linux = agents.get("linux-desktop");
  await page.getByRole("button", { name: "打开 Linux 桌面", exact: true }).click();
  await Promise.all([waitForSize("linux-desktop", true), page.getByRole("button", { name: "进入桌面", exact: true }).click()]);
  await pixel("Linux 桌面", linux.frame);
  assert.equal(await desktopQuality.count(), 0);
  await Promise.all([waitForSize("linux-desktop", true, linux.sizes.at(-1).width), page.setViewportSize({ width: 1920, height: 1020 })]);
  const paneSize = await page.locator('.plugin-desktop-app[aria-label="Linux 桌面"] .account-desktop-screen').boundingBox();
  const physicalSize = linux.sizes.at(-1);
  assert.ok(Math.abs(physicalSize.width - paneSize.width * 2) < 2);
  assert.ok(Math.abs(physicalSize.height - paneSize.height * 2) < 2);
  await openAppearance();
  assert.equal(await desktopQuality.getAttribute("value"), "sharp");
  await chooseInline(desktopQuality, "smooth");
  await Promise.all([waitForSize("linux-desktop", false), back.click()]);
  assert.deepEqual([linux.opens, linux.closes], [1, 0]);
  await select("Codex");
  assert.equal(await desktopQuality.count(), 0);

  await page.getByRole("button", { name: "打开 Tailscale", exact: true }).click();
  await page.locator(".plugin-desktop-app:not([hidden])").waitFor({ state: "hidden" });

  await select("Codex");
  await pixel("Codex", codex.frame);
  assert.deepEqual([codex.opens, codex.closes], [1, 0], "visiting Tailscale must preserve the Agent connection");
  const input = page.getByLabel("Codex 输入", { exact: true });
  await input.focus();
  await page.evaluate(() => {
    window.lastInputTime = 0;
    window.frameTimes = {};
    const canvas = document.querySelector(".plugin-desktop-app:not([hidden]) canvas");
    const context = canvas.getContext("2d");
    const observe = () => {
      const red = context.getImageData(0, 0, 1, 1).data[0];
      window.frameTimes[red] ??= Date.now();
      if (canvas.isConnected) requestAnimationFrame(observe);
    };
    requestAnimationFrame(observe);
    document.addEventListener("keydown", event => { if (event.key === "a") window.lastInputTime = Date.now(); }, true);
    document.addEventListener("compositionend", () => { window.lastInputTime = Date.now(); }, true);
  });
  const cdp = await page.context().newCDPSession(page);
  const times = [];
  for (const kind of ["English", "Pinyin commit"]) {
    for (let i = 0; i < 5; i++) {
      const expected = codex.frame + 4;
      if (kind === "English") await page.keyboard.press("a");
      else {
        await cdp.send("Input.imeSetComposition", { text: "ni", selectionStart: 2, selectionEnd: 2 });
        await cdp.send("Input.insertText", { text: "你" });
      }
      await pixel("Codex", expected);
      const timing = await page.waitForFunction(red => window.frameTimes[red] && {
        displayed: window.frameTimes[red], inputTime: window.lastInputTime,
      }, expected);
      const { displayed, inputTime } = await timing.jsonValue();
      await timing.dispose();
      const sample = codex.samples.at(-1);
      assert.equal(sample.kind, kind);
      assert(sample.received >= inputTime && inputTime > 0);
      times.push({ kind, inputToRelayMs: sample.received - inputTime, relayToFrameMs: sample.sent - sample.received, frameToCanvasMs: displayed - sample.sent });
    }
  }
  await cdp.detach();
  assert.deepEqual(opencode.keys, [], "hidden desktop received keyboard input");

  await select("Antigravity");
  await pixel("Antigravity", agents.get("antigravity").frame);
  await page.waitForFunction(() => document.querySelectorAll('.plugin-desktop-app:not([aria-label="Linux 桌面"]) canvas').length === 3);
  await select("OpenCode");
  await pixel("OpenCode", opencode.frame);
  assert.equal(opencode.opens, 2, "the least-recently-used viewer reconnects on demand");
  const close = nav.getByRole("button", { name: "关闭 Codex", exact: true });
  await close.click();
  await page.getByRole("dialog", { name: "关闭 Codex？" }).getByRole("button", { name: "关闭应用", exact: true }).click();
  await close.waitFor({ state: "hidden" });
  await pixel("OpenCode", opencode.frame);
  await delay(70);
  assert.deepEqual([codex.opens, codex.closes], [1, 1]);

  codex.error = "操作 Codex失败：桌面会话仍在关闭。等桌面退出后再打开。";
  codex.log = "Codex service is deactivating";
  await select("Codex");
  await cliTools.getByRole("button", { name: "运行 CLI", exact: true }).waitFor();
  assert.equal(await cliTools.getByText(/fixture-cli-version/).count(), 0);
  await page.getByRole("alert").getByRole("button", { name: "操作详情", exact: true }).click();
  const details = page.getByRole("dialog", { name: "操作详情" });
  await details.getByText(codex.log, { exact: true }).waitFor();
  assert.equal(await details.getByText("Previous VM startup log", { exact: true }).count(), 0);
  assert.deepEqual(errors, []);
  console.log("PASS: shared quality in settings, hidden CLI version text, cached frames, update pause/resume, input isolation, eviction, explicit close and app failure details");
  console.table(times);
} catch (error) {
  console.error(await fixture.page.locator(".plugin-desktop-app:not([hidden])").allTextContents());
  console.error(fixture.errors, diagnostics.slice(-8), [...agents].map(([name, agent]) => ({
    name, opens: agent.opens, closes: agent.closes, updates: agent.updates, messages: agent.messages, samples: agent.samples.length,
  })));
  throw error;
} finally {
  await fixture.browser.close();
}
