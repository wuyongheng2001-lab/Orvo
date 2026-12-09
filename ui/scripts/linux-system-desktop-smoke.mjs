import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";
import { startDisplay } from "./rfb-wire-fixture.mjs";

const folder = "D:/Shared/LinuxDeskFixture";
const target = "orvo-system/linux-desktop";
const path = `/api/desktop-apps/${target}`;
const desktop = { id: "b".repeat(24), installed: false, running: false };
const commands = [];
const desktopSockets = [];
const connectionCounts = () => [desktopSockets.length, desktopSockets.filter(socket => socket.isClosed()).length];
const display = await startDisplay(process.env.ORVO_UI_URL || "http://127.0.0.1:5198", {
  displayPaths: ["/api/vnc", `${path}/vnc`],
});
const { browser, page, state, errors } = await createWorkbench({
  url: display.url,
  mockWebSockets: false,
  waitForReady: false,
  async beforeNavigate(page, state) {
    Object.assign(state.status, { vm_running: true, ready: true });
    state.chosenFolder = folder;
    page.on("websocket", socket => {
      if (new URL(socket.url()).pathname === `${path}/vnc`) desktopSockets.push(socket);
    });
    await page.route(`**${path}/*`, (route) => {
      const action = new URL(route.request().url()).pathname.split("/").at(-1);
      if (action === "status") return route.fulfill({ json: desktop });
      if (action === "vnc-credentials") return route.fulfill({ json: { password: "", display_scale: 1 } });
      if (action === "resize") return route.fulfill({ json: {} });
      commands.push(action);
      if (action === "install") {
        desktop.installed = true;
        state.status.job = { id: "system-install", kind: "desktop-app-install", target, running: false };
        return route.fulfill({ json: state.status.job });
      }
      desktop.running = action === "start";
      return route.fulfill({ json: { local: true } });
    });
  },
}).catch(async error => {
  await display.close();
  throw error;
});

const button = (name) => page.getByRole("button", { name, exact: true });
const sidebar = button("打开 Linux 桌面");
const enter = button("进入桌面");
const share = button("共享本机文件夹");
const stop = button("停止桌面");
const desktopView = page.locator('.plugin-desktop-app[aria-label="Linux 桌面"]');
const canvas = desktopView.locator("canvas");
const waitForDesktop = () => desktopView.locator('canvas[width="640"]').waitFor();

try {
  await sidebar.click();
  await button("安装桌面").click();
  await enter.waitFor();
  assert.deepEqual(commands, ["install"], "install must leave the desktop closed");

  await share.click();
  const dialog = page.getByRole("dialog", { name: "共享本机文件夹" });
  await dialog.getByRole("button", { name: "选择文件夹…", exact: true }).click();
  await dialog.getByRole("button", { name: "共享本机文件夹", exact: true }).click();
  await dialog.waitFor({ state: "hidden" });
  assert.deepEqual(state.requests.find(request => request.path === "/projects/save")?.body.folders, [folder]);
  assert.equal(state.requests.find(request => request.path === "/projects/open")?.body.activate, false);
  assert.equal(await sidebar.getAttribute("aria-current"), "page");
  assert.equal(desktopSockets.length, 0, "the desktop lobby must not connect to VNC");

  await enter.click();
  await waitForDesktop();
  assert.deepEqual(commands, ["install", "start"]);
  const originalCanvas = await canvas.elementHandle();
  for (const otherPage of ["OpenCode", "打开浏览器", "打开 Tailscale"]) {
    await button(otherPage).click();
    await canvas.waitFor({ state: "hidden" });
    assert.equal(await originalCanvas.evaluate(node => node.isConnected), true, `visiting ${otherPage} detached the desktop`);
    await sidebar.click();
    await waitForDesktop();
    assert.equal(await canvas.evaluate((node, original) => node === original, originalCanvas), true);
    assert.equal(await enter.isVisible(), false);
  }
  assert.deepEqual(commands, ["install", "start"], "switching pages must not start or stop the desktop");
  assert.deepEqual(connectionCounts(), [1, 0]);
  await originalCanvas.dispose();

  await stop.click();
  const confirmation = page.getByRole("dialog", { name: "停止 Linux 桌面？" });
  await confirmation.getByRole("button", { name: "取消", exact: true }).click();
  await waitForDesktop();
  assert.deepEqual(commands, ["install", "start"]);

  await stop.click();
  await confirmation.getByRole("button", { name: "停止桌面", exact: true }).click();
  await enter.waitFor();
  await button("OpenCode").click();
  await sidebar.click();
  await enter.waitFor();
  assert.deepEqual(commands, ["install", "start", "stop"], "returning after stop must leave the desktop closed");
  assert.equal(desktopSockets.length, 1);
  await enter.click();
  await waitForDesktop();
  assert.deepEqual(commands, ["install", "start", "stop", "start"]);
  assert.deepEqual(connectionCounts(), [2, 1]);
  assert.deepEqual(errors, []);
  console.log("Linux desktop smoke passed (manual entry, scoped sharing, preserved display and explicit stop)");
} finally {
  await browser.close();
  await display.close();
}
