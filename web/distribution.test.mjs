import { spawn } from "node:child_process";
import { once } from "node:events";
import { createInterface } from "node:readline";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";
const [exe, dir, home, mode] = process.argv.slice(2);
const original = readFileSync(resolve(dir, "example.txt"), "utf8");
const child = spawn(exe, ["-gui", "example.txt"], {
  windowsHide: true,
  cwd: dir,
  env: { ...process.env, KIKI_CONFIG_HOME: home, KIKI_KEY: "", KIKI_URL: "" },
});
const exit = once(child, "exit");
try {
  const [url] = await once(createInterface({ input: child.stdout }), "line");
  const [root, token] = url.split("#");
  assert.equal((await fetch(root)).status, 200);
  const api = async (Action, data = {}) => {
    const res = await fetch(root + "api", {
      method: "POST",
      headers: { "X-Kiki": token },
      body: JSON.stringify({ Action, ...data }),
    });
    assert.equal(res.status, 200, Action);
    return res.json();
  };
  const state = await api("state");
  if (mode === "prepare") {
    const settings = await api("settings", {
      Version: state.Version,
      Choice: "user",
      Confirmed: true,
      Settings: { size: 20 },
    });
    const candidate = await api("edit", {
      Version: settings.Version,
      Changes: [
        { Path: "example.txt", Base: original, Text: original + "// review\n" },
      ],
    });
    await api("journal", {
      Version: candidate.Version,
      Choice: "save",
      ID: 7,
      Confirmed: true,
    });
  } else {
    assert.equal(state.Preferences.User.size, 20);
    if (mode === "resume") {
      const j = await api("journal", {
        Version: state.Version,
        Choice: "info",
      });
      assert.ok(j.Pending && !j.Conflict);
      await api("journal", {
        Version: state.Version,
        Choice: "resume",
        Text: j.Digest,
        Confirmed: true,
      });
      const restored = await api("state");
      assert.equal(restored.Final, false);
      assert.equal(restored.Review[0].Blocks[0].Decision, "");
      await api("reject", { Version: restored.Version });
    }
  }
  assert.equal(readFileSync(resolve(dir, "example.txt"), "utf8"), original);
} finally {
  child.kill();
  await exit;
}
