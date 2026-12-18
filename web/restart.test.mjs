import { chromium } from "playwright-core";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { createInterface } from "node:readline";
import { mkdtempSync, writeFileSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";

const dir = mkdtempSync(resolve(".cache/restart-"));
const file = resolve(dir, "main.go");
writeFileSync(file, "package main");
const browser = await chromium.launch({ channel: "msedge", headless: true });
const page = await browser.newPage();
page.setDefaultTimeout(10000);
const click = (name) => page.getByRole("button", { name, exact: true }).click();
const field = (name) => page.getByLabel(name, { exact: true });
const saved = () =>
  page
    .locator(".studio small")
    .filter({ hasText: "초안 보관됨" })
    .first()
    .waitFor();
let proc,
  port = "0";
async function stop() {
  if (proc && proc.exitCode === null) {
    const done = once(proc, "exit");
    proc.kill();
    await done;
  }
}
async function restart(path = file) {
  await stop();
  proc = spawn(
    process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
    ["-port", port, "-gui", path],
    {
      windowsHide: true,
      env: { ...process.env, KIKI_CONFIG_HOME: resolve(dir, "config") },
    },
  );
  const [line] = await once(createInterface({ input: proc.stdout }), "line");
  const url = new URL(line);
  port = url.port;
  await page.goto(procFirst ? url.href : url.origin);
  procFirst = false;
}
let procFirst = true;
async function modes(check) {
  await click("KIKI Studio");
  for (const [name, label, value] of [
    ["화면 조립", "내용", "복원된 화면"],
    ["SVG 도형", "X", "27"],
    ["순서도", "시작 값", "37"],
  ]) {
    await click(name);
    if (check) assert.equal(await field(label).inputValue(), value);
    else await field(label).fill(value);
    await saved();
  }
  await click("프로그램 설계");
  for (const [name, label, value] of [
    ["블록 프로그래밍", "정수", "43"],
    ["Go GUI", "표시 문구", "재시작 테스트"],
    ["API 설계", "경로", "/resume"],
    ["게임 제작", null, null],
  ]) {
    await click(name);
    if (check) {
      assert.equal(await field("설계 제목").inputValue(), name + " 복원");
      if (label) assert.equal(await field(label).inputValue(), value);
      else {
        await click("게임 시작");
        await click("right");
        await page.locator(".mkGame b").filter({ hasText: "1점" }).waitFor();
      }
    } else {
      await field("설계 제목").fill(name + " 복원");
      if (label) await field(label).fill(value);
      else await click("칸 1,0");
    }
    await saved();
  }
}
try {
  await restart();
  await page.locator(".workbench .cm-content").fill("package restored");
  await page.locator("footer").getByText("초안 보관됨").waitFor();
  await modes(false);
  const another = resolve(dir, "other.go");
  writeFileSync(another, "package other");
  await restart(another);
  await page.getByRole("button", { name: "다시 연결" }).waitFor();
  await restart();
  await page
    .locator(".workbench .cm-content")
    .filter({ hasText: "restored" })
    .waitFor();
  await modes(true);
  assert.equal(readFileSync(file, "utf8"), "package main");
  console.log(
    "PASS process restart, workspace isolation, unsaved edit, layout, SVG, flow, blocks, GUI, API and game",
  );
} finally {
  await stop();
  await browser.close();
}
