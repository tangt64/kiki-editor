import { chromium } from "playwright-core";
import { mkdtempSync, mkdirSync, writeFileSync } from "node:fs";
import { randomBytes } from "node:crypto";
import { spawn, execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { once } from "node:events";
import { createInterface } from "node:readline";
import assert from "node:assert/strict";
const dir = mkdtempSync(resolve(".cache/shared-")),
  file = resolve(dir, "demo.accounts.json");
const bin = process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe";
const password = randomBytes(22).toString("hex");
const config = { Minutes: 10, Accounts: {} };
for (const user of ["writer", "viewer"]) {
  const Root = resolve(dir, user);
  mkdirSync(Root);
  writeFileSync(resolve(Root, "demo.txt"), user + " document");
  const Hash = execFileSync(bin, ["-password-hash"], {
    windowsHide: true,
    input: password,
    encoding: "utf8",
  }).trim();
  config.Accounts[user] = {
    Hash,
    Projects: {
      demo: {
        Root,
        Resource: user,
        Workspace: "sample",
        Allow: user === "viewer" ? ["read"] : ["read", "propose", "approve"],
      },
    },
  };
}
writeFileSync(file, JSON.stringify(config));
const browser = await chromium.launch({ channel: "msedge", headless: true });
const proc = spawn(bin, ["-shared", file], { windowsHide: true });
try {
  const [url] = await once(createInterface({ input: proc.stdout }), "line");
  const page = await browser.newPage({
    viewport: { width: 1280, height: 760 },
  });
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("dialog", (d) => d.accept());
  page.setDefaultTimeout(10000);
  await page.goto(url);
  const btn = (name) => page.getByRole("button", { name, exact: true });
  await btn("로그인").waitFor();
  await page.screenshot({ path: ".cache/shared-login.png" });
  async function login(user) {
    await page.getByLabel("계정", { exact: true }).fill(user);
    await page.getByLabel("비밀번호").fill(password);
    await page.getByLabel("프로젝트", { exact: true }).fill("demo");
    await btn("로그인").click();
    await page
      .locator(".cm-content")
      .filter({ hasText: user + " document" })
      .waitFor();
    assert.equal(page.url(), url);
  }
  await login("writer");
  await btn("로그아웃").click();
  await btn("로그인").waitFor();
  await page.setViewportSize({ width: 390, height: 844 });
  await login("viewer");
  assert.equal(
    await page.locator(".cm-content").first().getAttribute("contenteditable"),
    "false",
  );
  delete config.Accounts.viewer;
  writeFileSync(file, JSON.stringify(config));
  await btn("로그인").waitFor();
  assert.deepEqual(errors, []);
  console.log("PASS shared login, identity change, read-only, revocation");
} finally {
  proc.kill();
  await browser.close();
}
