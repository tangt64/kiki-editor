import { chromium } from "playwright-core";
import { once } from "node:events";
import { spawn, execFileSync } from "node:child_process";
import { createInterface } from "node:readline";
import { mkdtempSync, writeFileSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";
const home = mkdtempSync(resolve(".cache/projects-")),
  root = mkdtempSync(resolve(home, "repo-")),
  file = resolve(root, "demo.txt");
const env = {
  ...process.env,
  KIKI_CONFIG_HOME: home,
  GIT_CONFIG_GLOBAL: resolve(home, "empty"),
  GIT_CONFIG_NOSYSTEM: "1",
};
function git(...args) {
  return execFileSync("git", args, {
    cwd: root,
    env,
    windowsHide: true,
    encoding: "utf8",
  });
}
git("init", "-b", "main");
git("config", "user.name", "Test");
git("config", "user.email", "editor@example.invalid");
writeFileSync(file, "initial");
const browser = await chromium.launch({ channel: "msedge", headless: true });
const page = await browser.newPage({ viewport: { width: 1380, height: 824 } });
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
page.on("dialog", (d) => d.accept());
page.setDefaultTimeout(18000);
let proc;
const b = (name) => page.getByRole("button", { name, exact: true });
const click = (name) => b(name).click();
async function start() {
  proc?.kill();
  proc = spawn(
    process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
    ["-gui", "-tools", root],
    {
      windowsHide: true,
      env,
    },
  );
  const [url] = await once(createInterface({ input: proc.stdout }), "line");
  await page.goto(url);
  await page.locator(".cm-content").first().waitFor();
}
try {
  await start();
  await page.locator(".cm-content").first().click();
  await page.keyboard.press("Control+a");
  await page.keyboard.insertText("reviewed");
  await click("수정 내용 검토");
  await b("포함").waitFor();
  await click("프로젝트 및 Git");
  await click("검토 보관");
  await b("보관본 삭제").waitFor();
  await click("보관 코드 비교");
  await page.locator(".projects pre").filter({ hasText: "reviewed" }).waitFor();
  await page.getByLabel("검토 보관 위치").selectOption("1");
  await page.getByText("보관된 검토가 없습니다.").waitFor();
  await start();
  await click("프로젝트 및 Git");
  await click("검토 보관함");
  await click("검토 복원");
  await click("포함");
  await click("최종 확인");
  assert.equal(readFileSync(file, "utf8"), "initial");
  await click("승인 후 저장");
  await b("수정 내용 검토").waitFor();
  assert.equal(readFileSync(file, "utf8"), "reviewed");
  await click("프로젝트 및 Git");
  await click("즐겨찾기");
  await b("즐겨찾기 해제").waitFor();
  await click("Git");
  await page
    .getByLabel("origin 주소")
    .fill("https://example.invalid/team/demo.git");
  await click("origin 등록");
  await b("Fetch").waitFor();
  await click("스테이징");
  await b("스테이징 해제").waitFor();
  await page.getByLabel("커밋 메시지").fill("reviewed change");
  await page.screenshot({ path: ".cache/projects.png" });
  await click("커밋");
  await page
    .locator(".projects code")
    .filter({ hasText: "reviewed change" })
    .waitFor();
  assert.equal(git("log", "-1", "--format=%s").trim(), "reviewed change");
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: ".cache/projects-mobile.png" });
  assert.ok(
    await page
      .locator("dialog[open]")
      .evaluate((e) => e.scrollWidth <= e.clientWidth + 1),
  );
  await click("로컬");
  await page.getByLabel("로컬 경로").fill(root);
  const childPromise = page.context().waitForEvent("page");
  await click("열기");
  const child = await childPromise;
  await child.locator(".cm-content").first().waitFor();
  assert.equal(
    (await child.locator(".cm-content").first().innerText()).trim(),
    "reviewed",
  );
  await child.close();
  await click("검토 보관함");
  await click("보관본 삭제");
  await page.getByText("보관된 검토가 없습니다.").waitFor();
  assert.deepEqual(errors, []);
  console.log(
    "PASS restart, review, approval, favorite, origin, stage, commit, mobile",
  );
} catch (e) {
  console.error(
    (await page.locator(".projects [role=alert]").allTextContents()).join(" "),
  );
  throw e;
} finally {
  proc?.kill();
  await browser.close();
}
