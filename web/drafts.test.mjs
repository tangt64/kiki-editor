import { chromium } from "playwright-core";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { createInterface } from "node:readline";
import { mkdtempSync, writeFileSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";
const dir = mkdtempSync(resolve(".cache/drafts-")),
  path = resolve(dir, "example.py");
writeFileSync(path, "print(1)");
const browser = await chromium.launch({ channel: "msedge", headless: true });
const p = await browser.newPage();
p.setDefaultTimeout(6500);
p.on("dialog", (d) => d.accept());
const proc = spawn(
  process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
  ["-gui", path],
  { windowsHide: true, env: { ...process.env, KIKI_CONFIG_HOME: dir } },
);
const click = (name) => p.getByRole("button", { name, exact: true }).click();
const saved = async (scope) => {
  await p.locator(scope).getByText("초안 보관됨", { exact: true }).waitFor();
};
try {
  const [url] = await once(createInterface({ input: proc.stdout }), "line");
  await p.goto(url);
  await p.locator(".workbench .cm-content").fill("print(12345)");
  await saved("footer");
  await p.reload();
  await p
    .locator(".workbench .cm-content")
    .filter({ hasText: "12345" })
    .waitFor();
  await click("Playground");
  await p.locator(".pg .cm-content").fill("print(1111)");
  await saved(".pg");
  await click("실험 B");
  await p.locator(".pg .cm-content").fill("console.log(2222)");
  await saved(".pg");
  assert.equal(
    await p.evaluate(() =>
      /12345|console.log\(2222\)/.test(JSON.stringify(localStorage)),
    ),
    false,
  );
  await p.reload();
  await click("Playground");
  await p.locator(".pg .cm-content").filter({ hasText: "2222" }).waitFor();
  await click("실험 A");
  await p.locator(".pg .cm-content").filter({ hasText: "1111" }).waitFor();
  await click("실험 닫기");
  writeFileSync(path, "external");
  await p.reload();
  await p.getByText(/원본 변경 · 충돌 초안/).waitFor();
  assert.equal(readFileSync(path, "utf8"), "external");
  await click("초안 삭제");
  await p.locator(".workbench .cm-content").fill("print(54321)");
  await saved("footer");
  await click("수정 내용 검토");
  await click("후보 직접 수정");
  await p.locator("dialog.revision .cm-content").fill("print(76543)");
  await saved("dialog.revision");
  await p.reload();
  await click("후보 직접 수정");
  await p
    .locator("dialog.revision .cm-content")
    .filter({ hasText: "76543" })
    .waitFor();
  await click("취소");
  await click("폐기");
  await p.reload();
  await p
    .locator(".workbench .cm-content")
    .filter({ hasText: "external" })
    .waitFor();
  console.log("PASS draft restore, A/B, conflict, revision and discard");
} finally {
  proc.kill();
  await browser.close();
}
