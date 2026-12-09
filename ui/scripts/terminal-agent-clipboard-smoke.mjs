import assert from "node:assert/strict";
import { setTimeout as delay } from "node:timers/promises";
import { createWorkbench } from "./workbench-fixture.mjs";
import { desktopAgents } from "../src/agent-desktops.mjs";

const writes = [], streams = new Map();
const text = "fixture-code-中文123";
const linkFor = id => `https://accounts.example.test/${id}/oauth?state=${"fixture".repeat(48)}`;
const { page, browser, errors } = await createWorkbench({
  mockWebSockets: false,
  waitForReady: false,
  clientContext: { mode: "local", connection_id: "local", client_platform: "windows", server_platform: "windows" },
  nativeRequest({ action, text: selection }) {
    if (action === "clipboardWrite") writes.push(selection);
    if (action === "clipboardReadContent") return { text };
  },
  beforeNavigate: async (page, state) => {
    Object.assign(state.status, { vm_running: true, ready: true, keyboard: "native" });
    for (const { id } of desktopAgents) Object.assign(state.agentCLIs[id], { installed: true, version: "1.0" });
    await page.addInitScript(() => Object.defineProperty(navigator, "platform", { value: "Win32" }));
    await page.routeWebSocket("**/api/**", socket => {
      const terminalId = new URL(socket.url()).pathname.match(/\/terminals\/([^/]+)\/stream$/)?.[1];
      if (!terminalId) return socket.close();
      const inputs = [];
      streams.set(terminalId, inputs);
      socket.onMessage(message => {
        const packet = JSON.parse(message.toString());
        if (packet.type === "input") inputs.push(packet.data);
      });
      const { agent_id } = state.terminals.find(terminal => terminal.id === terminalId);
      socket.send(Buffer.from(`\x1b[?1002h\x1b[?1006h\x1b[?2004hCopyMe1234\r\n\x1b]8;;${linkFor(agent_id)}\x07Open sign-in\x1b]8;;\x07\r\nauthorization code...`));
    });
  },
});

const wait = async predicate => {
  const deadline = Date.now() + 3000;
  while (!predicate() && Date.now() < deadline) await delay(15);
  assert(predicate(), "Expected terminal clipboard action did not reach its destination");
};

try {
  const nav = page.getByRole("group", { name: "Agents", exact: true });
  for (const { id, label } of desktopAgents) {
    const previousWrites = writes.length;
    await nav.getByRole("button", { name: label, exact: true }).click();
    const created = page.waitForResponse(response => new URL(response.url()).pathname === "/api/terminals" && response.request().method() === "POST");
    await page.getByRole("button", { name: "运行 CLI", exact: true }).click();
    const terminal = await (await created).json();
    assert(terminal.id && terminal.agent_id === id && terminal.kind === "agent", `${label} did not start its Agent terminal`);
    const terminalId = terminal.id;
    const pane = page.locator(`[data-terminal-pane="terminal:${terminalId}"]`);
    const line = await pane.locator(".xterm-rows").getByText("CopyMe1234", { exact: true }).boundingBox();
    const inputs = streams.get(terminalId);
    const y = line.y + line.height / 2;
    // Windows xterm must take over mouse selection while Shift is held.
    await page.keyboard.down("Shift");
    await page.mouse.move(line.x + 1, y);
    await page.mouse.down();
    await page.mouse.move(line.x + line.width * 0.6, y, { steps: 5 });
    await page.mouse.up();
    await page.keyboard.up("Shift");
    await page.keyboard.press("Control+c");
    await wait(() => writes.length === previousWrites + 1);
    assert.equal(writes.at(-1), "CopyMe");
    assert.equal(inputs.join(""), "");

    await page.keyboard.down("Shift");
    await page.mouse.click(line.x + 1, y);
    await page.keyboard.up("Shift");
    await pane.locator(".xterm-helper-textarea").focus();
    await page.keyboard.press("Control+c");
    await wait(() => inputs.join("") === "\x03");
    await page.keyboard.press("Control+v");
    await wait(() => inputs.join("").includes(text));
    assert.equal(inputs.join(""), `\x03\x1b[200~${text}\x1b[201~`);

    const link = await pane.locator(".xterm-rows").getByText("Open sign-in", { exact: true }).boundingBox();
    await page.mouse.move(link.x + 15, link.y + link.height / 2);
    await pane.locator(".xterm-cursor-pointer").waitFor();
    const opened = page.waitForResponse(response => new URL(response.url()).pathname === "/api/browser/new");
    await page.mouse.down();
    await page.mouse.up();
    assert.deepEqual((await opened).request().postDataJSON(), { url: linkFor(id), incognito: false });
    await page.getByRole("tab", { name: "新标签页", selected: true }).waitFor();
    assert.equal(page.context().pages().length, 1);
    console.log(`${label}: internal links, Windows copy/paste and Ctrl+C interruption passed.`);
  }
  assert.deepEqual(errors, []);
} finally { await browser.close(); }
