import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const desktopBase = "/api/desktop-apps/orvo/codex";
const cliBase = "/api/agents/codex/cli";
const desktop = { installed: "26.1201.41126", latest: "26.1201.41126" };
const cli = { installed: "0.174.0", latest: "0.174.0" };
const posts = [];
let runningJob;

const fixture = await createWorkbench({
  waitForReady: false,
  viewport: { width: 1440, height: 1000 },
  clientContext: { mode: "local", connection_id: "local", client_platform: "windows", server_platform: "windows" },
  beforeNavigate: async (page, state) => {
    Object.assign(state.status, {
      ready: true, vm_running: true, account_desktops_supported: true,
      safety: { gate: { mode: "open", until: new Date(Date.now() + 3600000).toISOString() } },
    });
    await page.route("**" + desktopBase + "/status",
      route => route.fulfill({ json: { installed: true, running: false, version: desktop.installed } }));
    await page.route("**" + cliBase + "/status",
      route => route.fulfill({ json: { installed: true, managed: true, name: "Codex", version: "codex-cli " + cli.installed } }));
    for (const [base, release] of [[desktopBase, desktop], [cliBase, cli]]) {
      await page.route("**" + base + "/latest", route => route.fulfill({ json: { version: release.latest } }));
      await page.route("**" + base + "/update", route => {
        posts.push(base);
        const target = base === desktopBase ? "orvo/codex" : "agent-cli/codex";
        const kind = base === desktopBase ? "desktop-app-update" : "agent-cli-update";
        runningJob = { id: "update-" + posts.length, target, kind, running: true,
          message: "正在把 Codex 更新到官方最新版本，可在操作详情查看进度…", log: "Downloading official release" };
        state.status.job = runningJob;
        return route.fulfill({ json: runningJob });
      });
    }
    await page.route("**" + desktopBase + "/start", route => route.fulfill({ json: {} }));
    await page.route("**/api/agent/jobs/*", route => route.fulfill({ json: runningJob }));
  },
});

try {
  const { page, errors } = fixture;
  page.setDefaultTimeout(12000);
  const open = async () => {
    await Promise.all([
      page.waitForResponse("**" + desktopBase + "/latest"),
      page.waitForResponse("**" + cliBase + "/latest"),
      page.getByRole("group", { name: "Agents", exact: true }).getByRole("button", { name: "Codex", exact: true }).click(),
    ]);
  };
  const reenter = async () => {
    await page.getByRole("button", { name: "Orvo CLI", exact: true }).click();
    await open();
  };
  const desktopCard = page.getByRole("region", { name: "桌面应用", exact: true });
  const cliCard = page.getByRole("region", { name: "命令行工具", exact: true });
  const desktopUpdate = desktopCard.getByRole("button", { name: "更新应用", exact: true });
  const cliUpdate = cliCard.getByRole("button", { name: "更新", exact: true });
  await open();
  await desktopCard.getByRole("button", { name: "打开应用", exact: true }).waitFor();
  await cliCard.getByRole("button", { name: "运行 CLI", exact: true }).waitFor();
  assert.equal(await desktopCard.getByRole("button", { name: "卸载", exact: true }).count(), 1);
  assert.equal(await cliCard.getByRole("button", { name: "卸载", exact: true }).count(), 1);
  assert.equal(await desktopUpdate.count(), 0);
  assert.equal(await cliUpdate.count(), 0);

  desktop.latest = "26.1201.41127";
  await reenter();
  await desktopUpdate.waitFor();
  assert.equal(await cliUpdate.count(), 0);
  await desktopUpdate.click();
  await page.getByRole("button", { name: "查看进度", exact: true }).click();
  const details = page.getByRole("dialog", { name: "操作详情", exact: true });
  await details.getByText("Downloading official release", { exact: true }).waitFor();
  await details.getByRole("button", { name: "关闭面板", exact: true }).click();
  const checkedDesktop = page.waitForResponse("**" + desktopBase + "/latest");
  desktop.installed = desktop.latest;
  runningJob.running = false;
  await checkedDesktop;
  assert.equal(await desktopUpdate.count(), 0);

  cli.latest = "0.175.0";
  await reenter();
  await cliUpdate.waitFor();
  assert.equal(await desktopUpdate.count(), 0);
  await cliUpdate.click();
  await cliCard.getByRole("button", { name: "操作详情", exact: true }).click();
  await details.getByText("Downloading official release", { exact: true }).waitFor();
  await details.getByRole("button", { name: "关闭面板", exact: true }).click();
  const checkedCLI = page.waitForResponse("**" + cliBase + "/latest");
  cli.installed = cli.latest;
  runningJob.running = false;
  await checkedCLI;
  assert.equal(await cliUpdate.count(), 0);
  assert.deepEqual(posts, [desktopBase, cliBase]);
  assert.deepEqual(errors, []);
  console.log("PASS: operation details, independent desktop and CLI updates, and buttons hidden after successful updates.");
} catch (error) {
  console.error("Page errors:", fixture.errors);
  console.error("Recent API routes:", fixture.state.requests.slice(-20).map(request => request.path));
  console.error((await fixture.page.locator("body").innerText()).slice(0, 1400));
  throw error;
} finally {
  await fixture.browser.close();
}
