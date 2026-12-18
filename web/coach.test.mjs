import { chromium } from "playwright-core";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { createInterface } from "node:readline";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { createServer } from "node:http";
import assert from "node:assert/strict";
const dir = mkdtempSync(resolve(".cache/coach-")),
  file = resolve(dir, "demo.py");
const original = "print(1)\n# private marker\nprint(1)\n";
writeFileSync(file, original);
const requests = [];
const mock = createServer(async (req, res) => {
  let raw = "";
  for await (const chunk of req) raw += chunk;
  const { messages } = JSON.parse(raw);
  requests.push(messages);
  const content = messages[0].content.includes("tutoring")
    ? "boundary"
    : messages[0].content.includes("replacement")
      ? messages[1].content.includes("이전 응답")
        ? JSON.stringify({ code: "print(2)" })
        : "print(1)\n"
      : "화면에 숫자를 출력합니다.";
  res.end(
    JSON.stringify({
      choices: [{ finish_reason: "stop", message: { content } }],
    }),
  );
});
mock.listen(0, "127.0.0.1");
await once(mock, "listening");
const browser = await chromium.launch({ channel: "msedge", headless: true });
try {
  for (const args of [["-gui", file], ["-playground"]]) {
    const project = args[0] === "-gui";
    const proc = spawn(
      process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
      args,
      {
        windowsHide: true,
        env: {
          ...process.env,
          KIKI_CONFIG_HOME: dir,
          KIKI_MODEL: "coach-mock",
          KIKI_URL: "http://127.0.0.1:" + mock.address().port,
          KIKI_KEY: "",
        },
      },
    );
    const page = await browser.newPage();
    page.setDefaultTimeout(7000);
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.message));
    const click = (name) =>
      page.getByRole("button", { name, exact: true }).click();
    try {
      const [url] = await once(createInterface({ input: proc.stdout }), "line");
      await page.goto(url);
      const editor = page.locator(".cm-content").first();
      await editor.click();
      if (!project) await editor.fill(original);
      await page.keyboard.press("Control+Home");
      await page.keyboard.press("ArrowDown");
      await page.keyboard.press("ArrowDown");
      await page.keyboard.press("Shift+End");
      await click("AI 코치");
      assert.equal(
        await page.locator(".coach[open] pre").first().textContent(),
        "print(1)",
      );
      const count = requests.length;
      await page.getByLabel("코치 질문").fill("입력 범위가 궁금해요");
      assert.equal(requests.length, count);
      for (const [i, phrase] of [
        "가장 작은 입력",
        "빈 입력",
        "마지막으로 처리",
      ].entries()) {
        await click("힌트 " + (i + 1) + "/3");
        await page.getByText(phrase, { exact: false }).waitFor();
      }
      await click("코드 설명");
      await page.getByText("화면에 숫자를 출력합니다.").waitFor();
      await click("수정 제안");
      await page
        .locator(".coach[open]")
        .getByText("print(2)", { exact: true })
        .waitFor();
      assert.equal(requests.length, count + 6);
      for (const messages of requests.slice(count)) {
        assert.equal(messages.length, 2);
        assert.ok(messages[1].content.endsWith("SOURCE:\nprint(1)"));
        assert.ok(messages[1].content.includes("입력 범위가 궁금해요"));
        assert.ok(!JSON.stringify(messages).includes("private marker"));
      }
      assert.equal(readFileSync(file, "utf8"), original);
      if (project) {
        await click("선택 영역 변경 검토");
        await click("포함");
        await click("최종 확인");
        assert.equal(readFileSync(file, "utf8"), original);
        await click("승인 후 저장");
        await page
          .getByRole("button", { name: "승인 후 저장" })
          .waitFor({ state: "hidden" });
        assert.equal(
          readFileSync(file, "utf8"),
          original.replace(/1\)\n$/, "2)\n"),
        );
        writeFileSync(file, original);
      } else {
        await click("다른 실험에 제안 복사");
        await page
          .locator(".cm-content")
          .getByText("print(2)", { exact: true })
          .waitFor();
        await click("실험 A");
        assert.ok(!(await editor.innerText()).includes("print(2)"));
      }
      assert.deepEqual(errors, []);
    } finally {
      proc.kill();
      await page.close();
    }
  }
} finally {
  await browser.close();
  mock.close();
}
console.log(
  "PASS coach selection, hints, explanation, proposal, approval, Playground",
);
