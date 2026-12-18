import { chromium } from "playwright-core";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { createInterface } from "node:readline";
import { mkdtempSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";

const dir = mkdtempSync(resolve(".cache/session-"));
const file = resolve(dir, "example.txt");
writeFileSync(file, "original");
const browser = await chromium.launch({ channel: "msedge", headless: true });
let server;
async function stop() {
  if (server?.exitCode === null && server.signalCode === null) {
    const done = once(server, "exit");
    server.kill();
    await done;
  }
}
async function start(port = "0", standalone = false) {
  await stop();
  server = spawn(
    process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
    ["-port", port, ...(standalone ? ["-playground"] : ["-gui", file])],
    { windowsHide: true, env: { ...process.env, KIKI_CONFIG_HOME: dir } },
  );
  const [line] = await once(createInterface({ input: server.stdout }), "line");
  return new URL(line);
}
const ctx = await browser.newContext();
ctx.setDefaultTimeout(8000);
const ready = (p) =>
  p.getByRole("button", { name: "자동 복구 해제" }).waitFor();
const denied = (p) => p.getByRole("button", { name: "다시 연결" }).waitFor();
try {
  const url = await start();
  const waiting = await ctx.newPage();
  await waiting.goto(url.origin);
  await denied(waiting);
  const page = await ctx.newPage();
  await page.goto(url.href);
  await ready(page);
  await ready(waiting);
  assert.ok(!new URL(page.url()).hash);
  assert.ok(
    !(await page.evaluate(() => JSON.stringify(localStorage))).includes(
      url.hash.slice(1),
    ),
  );
  await waiting.close();
  await page.reload();
  await ready(page);
  await page.locator(".cm-content").first().fill("candidate");
  await page
    .getByRole("button", { name: "수정 내용 검토", exact: true })
    .click();
  await page.getByRole("button", { name: "후보 직접 수정" }).waitFor();
  await page.close();
  const reopen = await ctx.newPage();
  await reopen.goto(url.origin);
  await reopen.getByRole("button", { name: "후보 직접 수정" }).waitFor();
  const privatePage = await browser.newPage();
  await privatePage.goto(url.origin);
  await denied(privatePage);
  await privatePage.close();
  const invalid = await ctx.newPage();
  await invalid.goto(url.origin + "/#invalid");
  await denied(invalid);
  await invalid.close();
  const later = await ctx.newPage();
  await later.addInitScript(() => {
    const now = Date.now();
    Date.now = () => now + 9 * 3600000;
  });
  await later.goto(url.origin);
  await denied(later);
  await later.close();
  await reopen.reload();
  await ready(reopen);
  reopen.on("dialog", (d) => d.accept());
  await reopen.getByRole("button", { name: "자동 복구 해제" }).click();
  await reopen.reload();
  await denied(reopen);
  await reopen.goto(url.href);
  await ready(reopen);
  await reopen.close();
  const restarted = await start(url.port);
  const other = await ctx.newPage();
  await other.goto(restarted.origin);
  assert.notEqual(restarted.hash, url.hash);
  await ready(other);
  assert.equal(
    (
      await ctx.request.post(restarted.origin + "/api", {
        headers: { "X-Kiki": url.hash.slice(1) },
        data: { Action: "state" },
      })
    ).status(),
    403,
  );
  await other.close();
  const play = await start(restarted.port, true);
  const scratch = await ctx.newPage();
  await scratch.goto(play.origin);
  await denied(scratch);
  await scratch.goto(play.href);
  await ready(scratch);
  await scratch.locator(".pg .cm-content").fill("print(2026)");
  await scratch.locator(".pg").getByText("초안 보관됨").waitFor();
  await start(play.port, true);
  await scratch.reload();
  await scratch
    .locator(".pg .cm-content")
    .filter({ hasText: "2026" })
    .waitFor();
  await ready(scratch);
  console.log(
    "PASS local browser recovery, review continuity, waiting tab, expiry, clear, isolated profiles, restart, Playground",
  );
} finally {
  await stop();
  await browser.close();
}
