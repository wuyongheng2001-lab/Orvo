import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const folder = "D:/Shared/LinuxDeskFixture";
const target = "orvo-system/linux-desktop";
const desktop = { id: "b".repeat(24), installed: false, running: false };
const commands = [];
let connections = 0;
const { browser, page, state, errors } = await createWorkbench({
  waitForReady: false,
  async beforeNavigate(page, state) {
    Object.assign(state.status, { vm_running: true, ready: true });
    state.chosenFolder = folder;
    await page.route(`**/api/desktop-apps/${target}/*`, (route) => {
      const action = new URL(route.request().url()).pathname.split("/").at(-1);
      if (action === "status") return route.fulfill({ json: desktop });
      if (action === "vnc-credentials") {
        connections++;
        return route.fulfill({ status: 409, body: "Display transport is simulated separately" });
      }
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
});

const button = (name) => page.getByRole("button", { name, exact: true });
const sidebar = button("打开 Linux 桌面");
const enter = button("进入桌面");
const share = button("共享本机文件夹");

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
  assert.equal(connections, 0, "the desktop lobby must not request the VNC connection");

  await enter.click();
  await button("停止桌面").waitFor();
  assert.deepEqual(commands, ["install", "start"]);
  await button("OpenCode").click();
  await sidebar.click();
  await enter.waitFor();
  assert.equal(desktop.running, true, "leaving the page must not stop the desktop");
  await enter.click();
  await button("停止桌面").click();
  const confirmation = page.getByRole("dialog", { name: "停止 Linux 桌面？" });
  await confirmation.getByRole("button", { name: "停止桌面", exact: true }).click();
  await enter.waitFor();
  assert.deepEqual(commands, ["install", "start", "stop"], "re-entering must reuse the running desktop");
  assert.deepEqual(errors, []);
  console.log("Linux desktop smoke passed (manual enter, scoped share, re-enter and stop)");
} finally {
  await browser.close();
}
