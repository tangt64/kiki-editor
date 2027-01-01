import { chromium } from "playwright-core";
import { spawn } from "node:child_process";
import { createServer } from "node:http";
import { createInterface } from "node:readline";
import { once } from "node:events";
import { readFileSync } from "node:fs";
import assert from "node:assert/strict";
const original = readFileSync("example.txt", "utf8");
let resumeRetry;
const retry = new Promise(resolve => {resumeRetry = resolve;});
let calls = 0,
  finish;
const generated = new Promise((resolve) => {
  finish = resolve;
});
const server = createServer(async (req, res) => {
  let body = "";
  for await (const b of req) body += b;
  const system = JSON.parse(body).messages[0].content;
  let content = original.replace("Hello", "Welcome");
  if (system.includes("Break the request"))
    content = JSON.stringify(["빈 이름 검사 `Welcome`"]);
  if (system.includes("Independently review")) {
    calls++;
    if (calls === 2) await retry;
    content = JSON.stringify([
      {
        Status: "fail",
        Severity: "error",
        Path: "example.txt",
        Line: 2,
        Evidence: "빈 이름 처리가 없습니다",
        Example: "greet('')",
      },
    ]);
  }
  if (JSON.parse(body).stream) {
    res.setHeader("content-type", "text/event-stream");
    res.write(
      "data: " + JSON.stringify({ choices: [{ delta: { content } }] }) + "\n\n",
    );
    await generated;
    res.end('data: {"choices":[{"finish_reason":"stop"}]}\n\ndata: [DONE]\n\n');
    return;
  }
  res.setHeader("content-type", "application/json");
  res.end(
    JSON.stringify({
      choices: [{ message: { content: calls === 1 ? "[]" : content }, finish_reason: "stop" }],
      usage: { total_tokens: 9 },
    }),
  );
});
server.listen(0, "127.0.0.1");
await once(server, "listening");
const proc = spawn(
  process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
  ["-gui", "example.txt"],
  {
    windowsHide: true,
    env: {
      ...process.env,
      KIKI_URL: "http://127.0.0.1:" + server.address().port,
      KIKI_MODEL: "writer",
      KIKI_STREAM: "1",
      KIKI_REVIEW_MODEL: "reviewer",
      KIKI_KEY: "",
    },
  },
);
let browser, page;
try {
  const [url] = await once(createInterface({ input: proc.stdout }), "line");
  browser = await chromium.launch({ channel: "msedge", headless: true });
  page = await browser.newPage({ viewport: { width: 1380, height: 824 } });
  page.setDefaultTimeout(5000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const click = (name) =>
    page.getByRole("button", { name, exact: true }).click();
  await page.goto(url);
  await page
    .getByLabel("작업 요청", { exact: true })
    .fill("환영 문구 수정 및 빈 이름 처리");
  await page.locator(".audit summary").click();
  await click("항목 분석 후 후보별 AI 검토 켜기");
  await page.waitForFunction(
    () =>
      document.querySelector(".audit textarea").value ===
      "빈 이름 검사 `Welcome`",
  );
  await click("요청 전송");
  await page.getByText("문자열 확인 · 동작 미검증").waitFor();
  assert.equal(readFileSync("example.txt", "utf8"), original);
  finish();
  await page.locator(".audit input[type=checkbox]:checked").waitFor();
  await page.getByText("형식 오류 · 재시도 1/1", { exact: true }).waitFor();
  assert.equal(readFileSync("example.txt", "utf8"), original);
  resumeRetry();
  await page
    .getByText("빈 이름 처리가 없습니다", { exact: false })
    .first()
    .waitFor();
  await click("포함");
  await click("최종 확인");
  await page.screenshot({ path: ".cache/review-preview.png" });
  await click("승인 후 저장");
  await page.getByRole("button", { name: "예외 승인 후 저장" }).waitFor();
  await page.keyboard.press("Escape");
  await click("폐기");
  assert.equal(readFileSync("example.txt", "utf8"), original);
  assert.equal(calls, 2);
  assert.deepEqual(errors, []);
  console.log(
    "PASS review generation, independent checks, cached verdict, exception guard, discard",
  );
} catch (e) {
  console.error(e.message.split("http://")[0].slice(0, 260));
  if (page) console.log((await page.locator("body").innerText()).slice(0, 550));
  process.exitCode = 1;
} finally {
  resumeRetry();
  finish();
  proc.kill();
  await browser?.close();
  server.closeAllConnections();
  server.close();
}
