import { chromium } from "playwright-core";
import { once } from "node:events";
import { spawn } from "node:child_process";
import { createInterface } from "node:readline";
import { mkdtempSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";
const home = mkdtempSync(resolve(".cache/prefs-"));
const browser = await chromium.launch({ channel: "msedge", headless: true });
let proc;
const page = await browser.newPage({ viewport: { width: 1380, height: 824 } });
page.setDefaultTimeout(5000);
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
const button = (name) => page.getByRole("button", { name, exact: true });
const label = (name) => page.getByLabel(name, { exact: true });
async function start() {
  proc?.kill();
  proc = spawn(
    process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
    ["-gui", "-tools", "example.txt"],
    {
      windowsHide: true,
      env: {
        ...process.env,
        KIKI_CONFIG_HOME: home,
        KIKI_LAB_URL: "https://demo.invalid/path",
        KIKI_MODEL: "writer",
        KIKI_REVIEW_MODEL: "reviewer",
      },
    },
  );
  const [url] = await once(createInterface({ input: proc.stdout }), "line");
  await page.goto(url);
  await button("편집기 설정").waitFor();
  return new URL(url).port;
}
try {
  const port = await start();
  await button("편집기 설정").click();
  await page.screenshot({ path: ".cache/settings.png" });
  await label("글자 크기 (px)").fill("19");
  await label("테마").selectOption("midnight");
  await button("AI 및 검토").click();
  await label("검토 호출 상한 (회)").fill("8");
  await button("빌드·터미널").click();
  await label("새 터미널 셸").selectOption("cmd");
  await button("연결·Git").click();
  await page.getByText(/demo\.invalid/).waitFor();
  await button("설정 저장").click();
  await page.locator("dialog").waitFor({ state: "hidden" });
  assert.notEqual(await start(), port);
  await page.keyboard.press("Control+,");
  assert.equal(await label("글자 크기 (px)").inputValue(), "19");
  await page.getByRole("button", { name: /프로젝트 ·/ }).click();
  await label("글자 크기 (px)").fill("21");
  await button("설정 저장").click();
  await page.locator("dialog").waitFor({ state: "hidden" });
  await start();
  await page.setViewportSize({ width: 390, height: 720 });
  await button("편집기 설정").click();
  await page.getByRole("button", { name: /프로젝트 ·/ }).click();
  assert.equal(await label("글자 크기 (px)").inputValue(), "21");
  await page.screenshot({ path: ".cache/settings-mobile.png" });
  await button("프로젝트 초기화").click();
  await button("설정 저장").click();
  await page.locator("dialog").waitFor({ state: "hidden" });
  await button("편집기 설정").click();
  assert.equal(await label("글자 크기 (px)").inputValue(), "19");
  assert.deepEqual(errors, []);
  console.log("PASS preferences: shortcut, restart, scope, reset, mobile");
} catch (e) {
  console.error(e.message.split("http://")[0].slice(0, 240), errors);
  process.exitCode = 1;
} finally {
  proc?.kill();
  await browser.close();
}
