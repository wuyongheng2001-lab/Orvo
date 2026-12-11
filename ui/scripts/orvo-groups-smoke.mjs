import assert from "node:assert/strict";
import { createWorkbench } from "./workbench-fixture.mjs";

const models = [{ id: "codex", name: "Codex" }, { id: "claude", name: "Claude" }];
const rooms = [];
const messages = [];
let sequence = 0;

const fixture = await createWorkbench({
  waitForReady: false,
  viewport: { width: 1400, height: 940 },
  clientContext: { mode: "local", connection_id: "local", client_platform: "windows", server_platform: "windows" },
  beforeNavigate: async (page, state) => {
    Object.assign(state.status, { ready: true, vm_running: true });
    await page.route("**/api/orvo-cli", route => route.fulfill({ json: { providers: models, turns: [] } }));
    await page.route("**/api/orvo-cli/models/*", route => route.fulfill({ json: { live: true, models: [
      { id: "sonnet", label: "Sonnet" }, { id: "opus", label: "Opus" },
    ] } }));
    await page.route(/\/api\/orvo-cli\/groups(?:\/[^?]+)?(?:\?.*)?$/, route => {
      const [, suffix] = new URL(route.request().url()).pathname.split("/groups");
      const [, roomID, roomAction] = suffix.split("/");
      const post = route.request().method() === "POST";
      if (!roomID && !post) {
        return route.fulfill({ json: rooms.map(room => ({
          id: room.id, name: room.name, member_count: room.members.length, turn: room.turns.at(-1)?.id,
        })) });
      }
      if (!roomID && post) {
        const room = { ...route.request().postDataJSON(), id: "group-" + ++sequence, turns: [] };
        rooms.push(room);
        return route.fulfill({ json: { id: room.id } });
      }
      const room = rooms.find(item => item.id === roomID);
      if (!room) return route.fulfill({ status: 404 });
      if (!post) return route.fulfill({ json: room });
      const input = route.request().postDataJSON();
      if (roomAction !== "send") {
        Object.assign(room, input);
        return route.fulfill({ json: { id: room.id } });
      }
      const target = room.members.find(member => member.id === (input.target || room.leader));
      messages.push({ group: roomID, input });
      const turn = {
        ...input, id: "turn-" + ++sequence, started: new Date().toISOString(), running: false, phase: "completed",
        target_name: input.target && target ? "Claude · " + target.model : "",
        reference_text: room.turns.find(previous => previous.id === input.reference)?.prompt,
        events: [{ phase: "completed", name: models.find(provider => provider.id === (target?.agent || "codex")).name,
          model: target?.model, message: "Answer in " + room.name }],
      };
      if (input.prompt === "Continue the quoted decision") {
        turn.events.unshift(
          { phase: "peer_question", agent: "claude", model: "sonnet", model_label: "Sonnet",
            recipient: "Claude · Opus", message: "Which validation rule applies?" },
          { phase: "handoff", agent: "claude", model: "sonnet", model_label: "Sonnet",
            recipient: "Claude · Opus", message: "The test is ready. Finish the frontend change." },
        );
      }
      room.turns.push(turn);
      return route.fulfill({ json: turn });
    });
  },
});

try {
  const { page, errors } = fixture;
  const consoleErrors = [];
  page.on("console", message => {
    if (message.type() === "error" && message.text().includes("Encountered two children with the same key")) {
      consoleErrors.push(message.text());
    }
  });
  page.setDefaultTimeout(12000);
  await page.getByRole("button", { name: "Orvo CLI", exact: true }).click();
  const groupList = page.getByRole("complementary", { name: "群聊", exact: true });
  const addGroup = () => groupList.getByRole("button", { name: "新建群聊", exact: true }).click();
  const addMember = async (dialog, agent, model = "") => {
    await dialog.getByLabel("Agent", { exact: true }).selectOption(agent);
    if (model) {
      await dialog.getByLabel("模型型号", { exact: true }).click();
      await page.getByRole("option", { name: model, exact: true }).click();
    }
    await dialog.getByRole("button", { name: "添加成员", exact: true }).click();
  };

  await addGroup();
  const editor = page.getByRole("dialog", { name: "新建群聊", exact: true });
  await editor.getByLabel("群名称").fill("Alpha engineering");
  await editor.getByLabel("群约定").fill("Keep the response backward compatible.");
  await addMember(editor, "codex");
  await addMember(editor, "claude", "Sonnet");
  await addMember(editor, "claude", "Opus");
  await editor.getByRole("textbox", { name: "擅长方向 · Claude · Sonnet" }).fill("后端实现");
  await editor.getByRole("textbox", { name: "擅长方向 · Claude · Opus" }).fill("前端验收");
  await editor.getByRole("button", { name: "保存", exact: true }).click();
  await page.getByRole("heading", { name: "Alpha engineering" }).waitFor();
  assert.deepEqual(rooms[0].members.map(member => [member.agent, member.model]),
    [["codex", ""], ["claude", "sonnet"], ["claude", "opus"]]);
  assert.deepEqual(rooms[0].members.map(member => member.strengths || ""), ["", "后端实现", "前端验收"]);
  assert.equal(rooms[0].leader, rooms[0].members[0].id);

  await page.getByRole("button", { name: "选择接收成员", exact: true }).click();
  await page.getByRole("button", { name: "Claude · Opus", exact: true }).click();
  await page.getByRole("textbox", { name: "消息", exact: true }).fill("Alpha task only");
  await page.getByRole("button", { name: "发送", exact: true }).click();
  await page.getByText("Answer in Alpha engineering", { exact: true }).waitFor();
  assert.equal(messages[0].input.target, rooms[0].members[2].id);
  await page.getByRole("button", { name: "引用消息", exact: true }).click();
  await page.getByRole("textbox", { name: "消息", exact: true }).fill("Continue the quoted decision");
  await page.getByRole("button", { name: "发送", exact: true }).click();
  await page.getByText("Continue the quoted decision", { exact: true }).waitFor();
  assert.equal(messages[1].input.reference, rooms[0].turns[0].id);
  const peerQuestion = page.locator('.orvo-group-reply[data-phase="peer_question"]');
  await peerQuestion.getByText("向成员提问", { exact: true }).waitFor();
  await peerQuestion.getByText("@Claude · Opus", { exact: true }).waitFor();
  await page.locator('.orvo-group-reply[data-phase="handoff"]').getByText("任务接棒", { exact: true }).waitFor();

  await page.getByRole("textbox", { name: "消息", exact: true }).fill("Unsent Alpha draft");
  await addGroup();
  await editor.getByLabel("群名称").fill("Beta review");
  await addMember(editor, "codex");
  await editor.getByRole("button", { name: "保存", exact: true }).click();
  await page.getByRole("heading", { name: "Beta review" }).waitFor();
  assert.equal(await page.getByText("Alpha task only", { exact: true }).count(), 0);
  assert.equal(await page.getByRole("textbox", { name: "消息", exact: true }).inputValue(), "");
  await groupList.getByRole("button", { name: "Alpha engineering", exact: true }).click();
  await page.getByRole("heading", { name: "Alpha engineering" }).waitFor();
  assert.equal(await page.getByRole("textbox", { name: "消息", exact: true }).inputValue(), "Unsent Alpha draft");
  await page.getByRole("button", { name: "群设置", exact: true }).click();
  const settings = page.getByRole("dialog", { name: "群设置", exact: true });
  const strengths = settings.getByRole("textbox", { name: "擅长方向 · Claude · Opus" });
  assert.equal(await strengths.inputValue(), "前端验收");
  await strengths.fill("前端实现与验收");
  await settings.getByLabel("主持模型").selectOption(rooms[0].members[1].id);
  await settings.getByRole("button", { name: "保存", exact: true }).click();
  await settings.waitFor({ state: "hidden" });
  assert.equal(rooms[0].leader, rooms[0].members[1].id);
  assert.equal(rooms[0].members[2].strengths, "前端实现与验收");
  await groupList.getByRole("button", { name: "Beta review", exact: true }).waitFor();
  assert.deepEqual(errors, []);
  assert.deepEqual(consoleErrors, []);
  console.log("PASS: group isolation, model strengths, peer questions and handoffs, mentions, quotes and host settings.");
} catch (error) {
  console.error("Page errors:", fixture.errors);
  console.error((await fixture.page.locator("body").innerText()).slice(0, 1800));
  throw error;
} finally {
  await fixture.browser.close();
}
