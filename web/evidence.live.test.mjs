// Opt in explicitly. Only a disposable sample project is changed.
import { chromium } from "playwright-core";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { createInterface } from "node:readline";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";
const env = process.env;
if (
  env.KIKI_REVIEW_LIVE !== "1" ||
  new URL(env.KIKI_URL).hostname !== "127.0.0.1" ||
  !env.KIKI_MODEL ||
  !env.KIKI_WSL
)
  throw Error("Local model and WSL required");
const dir = mkdtempSync(resolve(".cache/live-review-"));
const file = resolve(dir, "app.go");
const code = (n) =>
  "package main\nfunc value() int{return " + n + "}\nfunc main(){}\n";
writeFileSync(file, code(0));
writeFileSync(resolve(dir, "go.mod"), "module example.org/live\n\ngo 1.23\n");
writeFileSync(
  resolve(dir, "app_test.go"),
  'package main\nimport "testing"\nfunc TestValue(t *testing.T){if value()!=2{t.Fatal("want 2")}}\n',
);
const browser = await chromium.launch({ channel: "msedge", headless: true });
const proc = spawn(
  env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
  ["-gui", "-tools", dir],
  {
    windowsHide: true,
    env: { ...env, KIKI_CONFIG_HOME: dir, KIKI_REVIEW_MODEL: env.KIKI_MODEL },
  },
);
const page = await browser.newPage({ viewport: { width: 1380, height: 824 } });
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
page.setDefaultTimeout(20000);
const click = (name) => page.getByRole("button", { name, exact: true }).click();
const disk = () => readFileSync(file, "utf8");
let state;
try {
  const [url] = await once(createInterface({ input: proc.stdout }), "line");
  await page.goto(url);
  state = async () => {
    const r = await fetch(new URL("/api", url), {
      method: "POST",
      headers: { "X-Kiki": new URL(url).hash.slice(1) },
      body: JSON.stringify({ Action: "state" }),
    });
    return r.json();
  };
  assert.equal((await state()).Model, env.KIKI_MODEL);
  await page
    .getByLabel("작업 요청", { exact: true })
    .fill(
      "Change only the digit 0 to 1 in value(). Keep all original whitespace and other functions. Return the entire Go file without markdown.",
    );
  await page.locator(".audit summary").click();
  await page
    .getByLabel("검토 요구사항")
    .fill("value() must return 2. [TestValue]");
  await click("요청 전송");
  await page
    .getByRole("button", { name: "후보 직접 수정" })
    .waitFor({ timeout: 190000 });
  const initial = await state();
  assert.equal(initial.Review.length, 1);
  assert.equal(initial.Review[0].Path, "app.go");
  await click("후보 직접 수정");
  const editor = page.locator("dialog.revision .cm-content");
  const generated = await editor.innerText();
  assert.equal(generated.replace(/\s/g, ""), code(1).replace(/\s/g, ""));
  await click("취소");
  assert.equal(disk(), code(0));
  console.log(
    "Actual model",
    initial.Model,
    "generated value() = 1. Original unchanged.",
  );
  await page.getByLabel("반복 검증 환경").selectOption("wsl");
  await page.locator(".audit input[type=checkbox]").check();
  const failure = page.getByRole("button", {
    name: /실패 위치 · app_test\.go:3/,
  });
  await failure.waitFor({ timeout: 380000 });
  const first = await state();
  assert.equal(first.Execution.Tests.TestValue, "fail");
  assert.equal(first.Execution.Candidate, initial.Candidate);
  assert.equal(first.Audit?.Checks.length, 1);
  console.log("Review evidence", first.Audit.Checks[0].Evidence.slice(0, 200));
  assert.equal(first.Audit.Checks[0].Status, "fail");
  console.log(
    "First review",
    first.Audit.Checks[0].Status,
    "TestValue",
    first.Execution.Tests.TestValue,
  );
  await failure.click();
  await page
    .locator(".workbench .cm-activeLine")
    .filter({ hasText: "TestValue" })
    .waitFor();
  await page.locator(".tabs button[title='app.go']").click();
  await click("후보 직접 수정");
  await editor.fill(code(2));
  await click("새 후보 검토");
  await page
    .locator(".attempts")
    .getByText("TestValue · 실패 → 통과", { exact: true })
    .waitFor({ timeout: 380000 });
  const second = await state();
  assert.notEqual(second.Candidate, initial.Candidate);
  assert.equal(second.LastExecution.Candidate, initial.Candidate);
  assert.equal(second.Execution.Candidate, second.Candidate);
  assert.equal(second.Execution.Tests.TestValue, "pass");
  assert.ok(second.Calls > first.Calls);
  assert.equal(second.Audit?.Checks.length, 1);
  console.log("Review evidence", second.Audit.Checks[0].Evidence.slice(0, 200));
  assert.equal(second.Audit.Blocked, false);
  assert.equal(second.Audit.Checks[0].Status, "pass");
  assert.equal(second.Final, false);
  assert.ok(second.Review[0].Blocks.every((b) => !b.Decision));
  console.log(
    "Revised review",
    second.Audit.Checks[0].Status,
    "TestValue",
    second.Execution.Tests.TestValue,
    "review calls",
    second.Calls,
  );
  await page.screenshot({ path: ".cache/web26-live.png" });
  assert.equal(disk(), code(0));
  await click("포함");
  await click("최종 확인");
  assert.equal(disk(), code(0));
  await click("승인 후 저장");
  await page
    .getByRole("button", { name: "승인 후 저장", exact: true })
    .waitFor({ state: "hidden" });
  assert.equal(disk().trim(), code(2).trim());
  assert.deepEqual(errors, []);
  console.log(
    "PASS failure navigation, direct revision, retest and explicit approval",
  );
} catch (e) {
  const s = await state?.().catch(() => null);
  console.error(
    "review status",
    s?.Audit?.Checks?.[0]?.Status,
    s?.Verification,
    s?.Calls,
  );
  await page.screenshot({ path: ".cache/web26-error.png" });
  throw e;
} finally {
  proc.kill();
  await browser.close();
}
