import { chromium } from "playwright-core";
import { spawn } from "node:child_process";
import { createServer } from "node:http";
import { createInterface } from "node:readline";
import { once } from "node:events";
import assert from "node:assert/strict";
const mock = createServer(async (req, res) => {
  let body = "";
  for await (const chunk of req) body += chunk;
  const suggest = JSON.parse(body).messages[0].content.includes("Suggest");
  res.setHeader("content-type", "application/json");
  res.end(
    JSON.stringify({
      choices: [
        {
          finish_reason: "stop",
          message: {
            content: suggest ? "echo KIKI_APPROVED" : "KIKI_ANALYSIS",
          },
        },
      ],
    }),
  );
});
mock.listen(0, "127.0.0.1");
await once(mock, "listening");
const proc = spawn(
  process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
  ["-gui", "-tools", "example.txt"],
  {
    windowsHide: true,
    env: {
      ...process.env,
      KIKI_MODEL: "mock",
      KIKI_URL: "http://127.0.0.1:" + mock.address().port,
      KIKI_KEY: "",
    },
  },
);
let browser, page;
try {
  const [url] = await once(createInterface({ input: proc.stdout }), "line");
  browser = await chromium.launch({
    channel: process.env.KIKI_BROWSER || "msedge",
    headless: true,
  });
  page = await browser.newPage({ viewport: { width: 1380, height: 824 } });
  page.setDefaultTimeout(7000);
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const button = (name) => page.getByRole("button", { name, exact: true });
  const click = (name) => button(name).click();
  const text = async (value) =>
    page.getByText(value, { exact: false }).first().waitFor();
  const screen = async (term) =>
    page.waitForFunction(
      (t) =>
        Array.from(
          document.querySelectorAll(".termScreen:not([hidden]) .xterm-rows"),
        ).some((row) => row.textContent.includes(t)),
      term,
    );
  await page.goto(url);
  await click("터미널 (Ctrl+`)");
  const shell = page.getByLabel("셸 선택");
  await shell.selectOption("cmd");
  await click("연결");
  await screen("Microsoft");
  const grip = page.getByRole("separator", { name: "터미널 높이" });
  const before = await grip.boundingBox();
  await grip.press("ArrowUp");
  assert.ok((await grip.boundingBox()).y < before.y);
  await page.locator(".termScreen:visible").click();
  await page.keyboard.type("set /a 321+110");
  await page.keyboard.press("Enter");
  await screen("431");
  console.log("CMD input/output OK");
  await click("터미널 분할");
  await shell.selectOption("powershell");
  await click("연결");
  await screen("PS ");
  assert.equal(await page.locator(".termScreen:visible").count(), 2);
  await page.screenshot({ path: ".cache/terminal-split.png" });
  await click("터미널 최대화");
  await click("명령 기록");
  await page.getByLabel("명령 입력").fill("Write-Output (320+122)");
  await click("현재 탭에서 실행");
  await screen("442");
  await click("명령 기록");
  await page.getByLabel("기록 검색").fill("320");
  await click("Write-Output (320+122)");
  await click("현재 탭에서 실행");
  await screen("442");
  console.log("split + history OK");
  await click("AI");
  await page.getByLabel("터미널 AI 요청").fill("example.txt:1:1: sample test");
  await text("코드로 이동");
  await click("오류 분석");
  await text("KIKI_ANALYSIS");
  await click("명령 추천");
  await text("승인 후 실행");
  assert.equal(await page.locator(".termScreen").count(), 2);
  await click("폐기");
  await click("명령 추천");
  await click("승인 후 실행");
  await screen("KIKI_APPROVED");
  console.log("AI analysis, rejection, approval OK");
  await click("원래 크기");
  await page.keyboard.press("Control+Backquote");
  await page.locator(".termDock").waitFor({ state: "hidden" });
  await page.keyboard.press("Control+Backquote");
  await page.locator(".termDock").waitFor();
  await click("PowerShell 3 종료");
  await click("AI");
  await page.getByLabel("터미널 AI 요청").fill("example.txt:1:1: sample test");
  await page.getByText("코드로 이동", { exact: false }).first().click();
  await page.locator(".termDock").waitFor({ state: "hidden" });
  await click("터미널 (Ctrl+`)");
  await click("AI");
  await page.getByLabel("터미널 AI 요청").fill("example.txt:1:1: sample test");
  await click("수정 요청 초안");
  await page.waitForFunction(() =>
    Array.from(document.querySelectorAll("textarea")).some((t) =>
      t.value.includes("다음 터미널 진단"),
    ),
  );
  await page.setViewportSize({ width: 390, height: 740 });
  await click("터미널 (Ctrl+`)");
  await click("새 터미널");
  await shell.waitFor();
  assert.equal(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
    true,
  );
  assert.deepEqual(errors, []);
  console.log("shortcut, draft and mobile OK");
} catch (e) {
  if (page) {
    console.log((await page.locator("body").innerText()).slice(0, 650));
    await page.screenshot({ path: ".cache/terminal-failure.png" });
  }
  console.error(e.message.split("http://")[0].slice(0, 380));
  process.exitCode = 1;
} finally {
  await browser?.close();
  proc.kill();
  mock.closeAllConnections();
  mock.close();
}
