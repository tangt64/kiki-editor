import { chromium } from "playwright-core";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { createInterface } from "node:readline";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";
const dir = mkdtempSync(resolve(".cache/play-")),
  file = resolve(dir, "test.py");
writeFileSync(file, "print(42)\n");
const browser = await chromium.launch({ channel: "msedge", headless: true });
try {
  for (const standalone of [true, false]) {
    const proc = spawn(
      process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
      standalone ? ["-tools", "-playground"] : ["-gui", file],
      { windowsHide: true, env: { ...process.env, KIKI_CONFIG_HOME: dir } },
    );
    const page = await browser.newPage();
    page.setDefaultTimeout(6000);
    const errors = [];
    page.on("pageerror", (e) => {
      errors.push(e);
      console.error(e.message);
    });
    page.on("dialog", (d) => d.accept());
    const click = (name) =>
      page.getByRole("button", { name, exact: true }).click();
    try {
      const [url] = await once(createInterface({ input: proc.stdout }), "line");
      await page.goto(url);
      if (standalone) {
        assert.equal(
          await page.evaluate(
            async (token) =>
              (
                await fetch("/api", {
                  method: "POST",
                  headers: { "X-Kiki": token },
                  body: JSON.stringify({ Action: "read" }),
                })
              ).status,
            new URL(url).hash.slice(1),
          ),
          403,
        );
        if (process.env.KIKI_WSL) {
          await click("전체 실행");
          await page
            .getByText("★★★★★", { exact: false })
            .waitFor({ timeout: 25000 });
          await click("B로 복제");
          await page.locator(".pg .cm-content").fill("print(7)\nprint(8)");
          await page.keyboard.press("Control+Home");
          await page.keyboard.press("Shift+End");
          await click("선택 실행");
          await page
            .locator(".pg pre")
            .getByText("7", { exact: true })
            .or(page.locator(".pg pre").filter({ hasText: /^7\s*$/ }))
            .first()
            .waitFor({ timeout: 25000 });
          await click("결과 비교");
          assert.equal(await page.locator(".pg pre").count(), 2);
          await page.screenshot({ path: resolve(dir, "compare.png") });
          await click("결과 비교");
          if (process.env.KIKI_PLAY_ALL)
            for (const lang of ["js", "c", "cpp", "go"]) {
              await page.getByLabel("실험 언어").selectOption(lang);
              await click("전체 실행");
              await page
                .locator(".pgStatus")
                .filter({ hasText: /성공|실패/ })
                .waitFor({ timeout: 65000 });
              assert.match(
                await page.locator(".pgStatus").innerText(),
                /성공/,
                lang + " " + (await page.locator(".pg pre").innerText()),
              );
              console.log(lang, "OK");
            }
        }
        await page.getByLabel("실험 언어").selectOption("html");
        await page.frameLocator(".pg iframe").locator("h1").waitFor();
      } else {
        await click("KIKI Studio");
        await page
          .locator("dialog")
          .getByRole("button", { name: "Playground", exact: true })
          .click();
        await page.locator(".pg").waitFor();
        await click("실험 닫기");
        await click("Playground");
        await click("선택 또는 파일 가져오기");
        await page.locator(".pg .cm-content").fill("print(99)");
        await page
          .locator(".pg button")
          .filter({ hasText: "교체 검토" })
          .click();
        await page.getByRole("button", { name: "폐기", exact: true }).waitFor();
        assert.equal(readFileSync(file, "utf8"), "print(42)\n");
        await click("폐기");
        await click("Playground");
        await page
          .locator(".pg button")
          .filter({ hasText: "교체 검토" })
          .click();
        await click("포함");
        await click("최종 확인");
        assert.equal(readFileSync(file, "utf8"), "print(42)\n");
        await click("승인 후 저장");
        await page.waitForFunction(
          () =>
            !document.querySelector(".pg") &&
            !document.body.innerText.includes("승인 후 저장"),
        );
        assert.equal(readFileSync(file, "utf8").trim(), "print(99)");
      }
      assert.deepEqual(errors, []);
    } finally {
      proc.kill();
      await page.close();
    }
  }
} finally {
  await browser.close();
}
console.log("Playground OK");
