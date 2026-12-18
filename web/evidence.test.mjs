import { chromium } from "playwright-core";
import { once } from "node:events";
import { createServer } from "node:http";
import { spawn } from "node:child_process";
import { createInterface } from "node:readline";
import { mkdirSync, mkdtempSync, writeFileSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";
const dir = mkdtempSync(resolve(".cache/proof-"));
const code = (n) =>
  "package main\nfunc value() int{return " + n + "}\nfunc main(){}\n";
const src = resolve(dir, "app.go");
writeFileSync(src, code(0));
writeFileSync(
  resolve(dir, "app_test.go"),
  'package main\nimport "testing"\nfunc TestValue(t *testing.T){if value()!=2{t.Fatal("mismatch")}}\n',
);
writeFileSync(resolve(dir, "go.mod"), "module example.org/demo\n\ngo 1.23\n");
mkdirSync(resolve(dir, "extra"));
writeFileSync(
  resolve(dir, "extra/extra_test.go"),
  'package extra\nimport "testing"\nfunc TestOther(t *testing.T){}\n',
);
let generations = 0;
const mock = createServer(async (req, res) => {
  let body = "";
  for await (const chunk of req) body += chunk;
  const review = JSON.parse(body).messages[0].content.includes(
    "Independently review",
  );
  const content = review
    ? JSON.stringify([{ Status: "pass", Evidence: "모의 판단" }])
    : code(++generations);
  res.setHeader("content-type", "application/json");
  res.end(
    JSON.stringify({
      choices: [{ finish_reason: "stop", message: { content } }],
    }),
  );
});
mock.listen(0, "127.0.0.1");
await once(mock, "listening");
const proc = spawn(
  process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
  ["-gui", "-tools", dir],
  {
    windowsHide: true,
    env: {
      ...process.env,
      KIKI_CONFIG_HOME: dir,
      KIKI_URL: "http://127.0.0.1:" + mock.address().port,
      KIKI_MODEL: "mock",
      KIKI_KEY: "",
    },
  },
);
const browser = await chromium.launch({ channel: "msedge", headless: true });
const page = await browser.newPage({ viewport: { width: 1380, height: 824 } });
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
page.setDefaultTimeout(12000);
const click = (name) => page.getByRole("button", { name, exact: true }).click();
try {
  const [url] = await once(createInterface({ input: proc.stdout }), "line");
  await page.goto(url);
  await page.getByLabel("작업 요청", { exact: true }).fill("값을 2로 변경");
  await page.locator(".audit summary").click();
  await page.getByLabel("검토 요구사항").fill("값 2 반환 [TestValue]");
  await click("요청 전송");
  await click("Go 변경 영향 분석");
  await page.getByText(/패키지 2개 · 분석 제외 0개/).waitFor();
  await page.getByLabel("반복 검증 환경").selectOption("wsl");
  await page.locator(".audit input[type=checkbox]").check();
  await page.getByText(/AI가 충족으로 판단했지만/).waitFor({ timeout: 100000 });
  await page.getByText("패키지별 검사 2개").waitFor();
  const interactive = process.argv.includes("--interactive");
  const manual = process.argv.includes("--manual-retest");
  if (interactive) {
    const failure = page.getByRole("button", {
      name: /실패 위치 · app_test\.go:3/,
    });
    await failure.click();
    await page.locator(".tabs .active button[title='app_test.go']").waitFor();
    await page
      .locator(".workbench .cm-activeLine")
      .filter({ hasText: "TestValue" })
      .waitFor();
    await page.locator(".tabs button[title='app.go']").click();
    if (manual) await page.getByLabel("반복 검증 환경").selectOption("");
    await click("포함");
    await click("최종 확인");
    await click("후보 직접 수정");
    const editor = page.locator("dialog.revision .cm-content");
    assert.match(await editor.innerText(), /return 1/);
    await editor.fill(code(2));
    await click("새 후보 검토");
    await page.getByRole("button", { name: "포함", exact: true }).waitFor();
    assert.equal(await failure.count(), 0);
    assert.equal(generations, 1);
    if (manual) {
      await page.getByText("현재 · 검증 전", { exact: true }).waitFor();
      await page
        .getByRole("button", { name: "AI 검토 요청", exact: true })
        .waitFor();
      await click("격리 검증");
      await page.locator("dialog[open] select").first().selectOption("wsl");
      await click("격리 검증 시작");
    }
  } else {
    await click("재작성");
    await page
      .getByPlaceholder("수정할 부분을 알려주세요")
      .fill("테스트를 확인하고 2로 변경");
    await click("재작성 요청");
  }
  await page
    .getByText("실행 · 실패 → 통과", { exact: true })
    .waitFor({ timeout: 100000 });
  if (interactive) {
    await page
      .locator(".attempts")
      .getByText("TestValue · 실패 → 통과", { exact: true })
      .waitFor();
    await page.screenshot({
      path: manual ? ".cache/manual-retest.png" : ".cache/interactive.png",
    });
    assert.equal(readFileSync(src, "utf8"), code(0));
    await click("포함");
    await click("최종 확인");
    await click("승인 후 저장");
    await page
      .getByRole("button", { name: "승인 후 저장", exact: true })
      .waitFor({ state: "hidden" });
    assert.equal(readFileSync(src, "utf8").trim(), code(2).trim());
    assert.deepEqual(errors, []);
    console.log(
      "PASS failure navigation, direct revision, isolated retest, fresh decisions and save",
    );
  } else {
    await page.screenshot({ path: ".cache/evidence.png" });
    assert.equal(readFileSync(src, "utf8"), code(0));
    assert.deepEqual(errors, []);
    await click("폐기");
    assert.equal(readFileSync(src, "utf8"), code(0));
    console.log(
      "PASS named Go test, AI disagreement, rewrite comparison and unchanged original",
    );
  }
} catch (e) {
  console.error((await page.locator(".audit").innerText()).slice(-660));
  throw e;
} finally {
  proc.kill();
  mock.closeAllConnections();
  mock.close();
  await browser.close();
}
