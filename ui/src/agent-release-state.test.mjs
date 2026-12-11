import assert from "node:assert/strict";
import test from "node:test";
import { isNewerAgentVersion } from "./agent-release-state.mjs";

test("offers upgrades only when both versions are known and the vendor version is newer", () => {
  assert.equal(isNewerAgentVersion("26.1201.41126", "26.1201.41127"), true);
  assert.equal(isNewerAgentVersion("codex-cli 0.174.0", "0.175.0"), true);
  assert.equal(isNewerAgentVersion("2026.12.09-1a1a1", "2026.12.10-bbb5732"), true);
  assert.equal(isNewerAgentVersion("1.2.3-rc.1", "1.2.3"), true);
  assert.equal(isNewerAgentVersion("1.2.3", "1.2.3-beta.2"), false);
  assert.equal(isNewerAgentVersion("1.2.3-2", "1.2.3-1"), false);
  assert.equal(isNewerAgentVersion("codex-cli 0.174.0", "0.174.0"), false);
  assert.equal(isNewerAgentVersion("v1.2.3", "1.2.2"), false);
  assert.equal(isNewerAgentVersion("1.2.3", ""), false);
  assert.equal(isNewerAgentVersion("unavailable", "2.0.0"), false);
});
