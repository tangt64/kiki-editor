import { chromium } from "playwright-core";
import { once } from "node:events";
import { createServer } from "node:http";
import { spawn } from "node:child_process";
import { createInterface } from "node:readline";
import { mkdtempSync, writeFileSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";
const dir = mkdtempSync(resolve(".cache/perf-"));
const src = resolve(dir, "large.txt");
const lines = Array.from({ length: 10000 }, (_, i) => "line " + i + "\n");
const original = lines.join("");
const updated = lines
  .map((line, i) => ([8, 5000, 9998].includes(i) ? "change " + i + "\n" : line))
  .join("");
writeFileSync(src, original);
const mock = createServer(async (req, res) => {
  req.resume();
  res.writeHead(200, { "Content-Type": "text/event-stream" });
  for (let pos = 0; pos < updated.length; pos += 1024) {
    res.write(
      "data: " +
        JSON.stringify({
          choices: [{ delta: { content: updated.slice(pos, pos + 1024) } }],
        }) +
        "\n\n",
    );
    await new Promise((r) => setTimeout(r, 28));
  }
  res.end('data: {"choices":[{"finish_reason":"stop"}]}\n\ndata: [DONE]\n\n');
});
mock.listen(0, "127.0.0.1");
await once(mock, "listening");
const proc = spawn(
  process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
  ["-gui", src],
  {
    windowsHide: true,
    env: {
      ...process.env,
      KIKI_CONFIG_HOME: dir,
      KIKI_STREAM: "1",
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
page.setDefaultTimeout(15000);
const btn = (name) => page.getByRole("button", { name, exact: true });
const press = (k) => page.keyboard.press(k);
try {
  const [url] = await once(createInterface({ input: proc.stdout }), "line");
  await page.goto(url);
  await page.getByLabel("작업 요청", { exact: true }).fill("세 줄 수정");
  await page.evaluate(() => {
    const frames = [],
      views = new Set();
    let prev = performance.now();
    function sample(now) {
      const current = document.querySelector(".workbench .cm-editor");
      if (current) views.add(current);
      frames.push(now - prev);
      prev = now;
      if (!window.endPerf) requestAnimationFrame(sample);
    }
    requestAnimationFrame(sample);
    window.metrics = () => {
      window.endPerf = true;
      frames.sort((a, b) => a - b);
      return {
        views: views.size,
        frames: frames.length,
        p95: Math.round(frames[Math.floor(frames.length * 0.95)]),
        max: Math.round(frames.at(-1)),
      };
    };
  });
  await btn("요청 전송").click();
  await btn("포함").waitFor();
  const t = Date.now();
  for (let i = 0; i < 6; i++) {
    await press("Alt+ArrowDown");
    await page
      .locator(".actions")
      .getByText(((i + 1) % 3) + 1 + " / 3", { exact: true })
      .waitFor();
  }
  const data = await page.evaluate(() => window.metrics());
  console.log(JSON.stringify({ ...data, sixJumpsMs: Date.now() - t }));
  if (!process.env.KIKI_BASELINE) {
    assert.ok(data.views <= 4, "remounted editors");
    await page.setViewportSize({ width: 390, height: 844 });
    await page.screenshot({ path: ".cache/perf-mobile.png" });
    for (const name of ["포함", "제외", "최종 확인", "폐기"]) {
      const box = await btn(name).boundingBox();
      assert.ok(
        box.x >= 0 && box.x + box.width <= 391 && box.y + box.height <= 845,
        name,
      );
    }
    await press("Alt+k");
    await page
      .locator(".actions")
      .getByText(/1 \/ 3개 결정/)
      .waitFor();
    await press("Alt+x");
    await page
      .locator(".actions")
      .getByText(/2 \/ 3개 결정/)
      .waitFor();
    await press("Alt+k");
    await page
      .locator(".actions")
      .getByText(/3 \/ 3개 결정/)
      .waitFor();
    await press("Alt+Enter");
    await btn("승인 후 저장").waitFor();
    assert.equal(readFileSync(src, "utf8"), original);
    await page.waitForFunction(() =>
      Array.from(document.querySelectorAll(".actions button")).some(
        (b) => b.innerText.includes("승인 후 저장") && !b.disabled,
      ),
    );
    await press("Tab");
    assert.ok(
      await btn("승인 후 저장").evaluate((el) => el === document.activeElement),
    );
    await press("Enter");
    await btn("수정 내용 검토").waitFor();
    assert.equal(
      readFileSync(src, "utf8"),
      updated.replace("change 5000", "line 5000"),
    );
    assert.deepEqual(errors, []);
    console.log("PASS keyboard-only review, mobile, exact saved selection");
  }
} finally {
  proc.kill();
  mock.closeAllConnections();
  mock.close();
  await browser.close();
}
