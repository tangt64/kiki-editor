import { chromium } from "playwright-core";
import { execFileSync } from "node:child_process";
import { Script } from "node:vm";
import { existsSync } from "node:fs";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { createInterface } from "node:readline";
import { readFileSync, writeFileSync, mkdtempSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";
const dir = mkdtempSync(resolve(".cache/studio-"));
const html =
  '<link rel="stylesheet" href="style.css">\n<body class="page"><h1>Welcome</h1></body>\n<script>document.title="executed"</script>\n';
const source = resolve(dir, "a.html");
for (const [path, value] of Object.entries({
  "a.html": html,
  "style.css": ".page h1{color:rgb(9, 77, 82)}",
  "b.svg": "",
  "c.go": "",
  "d.js": "",
  "e.py": "",
}))
  writeFileSync(resolve(dir, path), value);
const binary = process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe";
const errors = [];
async function check(path, run) {
  const proc = spawn(binary, ["-gui", path], {
    windowsHide: true,
    env: { ...process.env, KIKI_CONFIG_HOME: dir },
  });
  let browser, page;
  try {
    const [url] = await once(createInterface({ input: proc.stdout }), "line");
    browser = await chromium.launch({ channel: "msedge", headless: true });
    page = await browser.newPage({ viewport: { width: 1380, height: 824 } });
    page.on("pageerror", (e) => errors.push(e.message));
    page.setDefaultTimeout(6000);
    await page.goto(url);
    const b = (name) => page.getByRole("button", { name, exact: true }),
      click = (name) => b(name).click(),
      field = (name) => page.getByLabel(name, { exact: true });
    await page.locator(".cm-content").first().waitFor();
    await run({ b, click, field, page });
    assert.deepEqual(errors, []);
  } catch (err) {
    if (page) await page.screenshot({ path: ".cache/studio-error.png" });
    console.error(String(err).split("http://")[0].slice(0, 420), errors);
    process.exitCode = 1;
  } finally {
    proc.kill();
    await browser?.close();
  }
}
await check(dir, async ({ click, field, page }) => {
  await click("KIKI Studio");
  await field("배치").selectOption("grid");
  await field("내용").fill("Studio recovery sample");
  await page.locator(".studio small").filter({ hasText: "초안 보관됨" }).waitFor();
  assert.equal(await page.evaluate(() => JSON.stringify(localStorage).includes("Studio recovery sample")), false);
  await page.reload();
  await click("KIKI Studio");
  assert.equal(await field("배치").inputValue(), "grid");
  assert.match(await page.locator(".studioCode").innerText(), /Studio recovery sample/);
});
await check(dir, async ({ b, click, field, page }) => {
  await click("HTML/CSS 미리보기");
  const frame = page.frameLocator(".live iframe");
  await frame.locator("h1").waitFor();
  await page.waitForFunction(
    () =>
      getComputedStyle(
        document
          .querySelector(".live iframe")
          .contentDocument.querySelector("h1"),
      ).color === "rgb(9, 77, 82)",
  );
  await click("모바일");
  assert.equal(
    await frame
      .locator("body")
      .evaluate((el) => el.ownerDocument.defaultView.innerWidth),
    390,
  );
  await frame.locator("h1").click();
  await frame.locator("h1[data-kiki-picked]").waitFor();
  assert.equal(await frame.locator("script").count(), 0);
  await click("스타일 적용");
  await frame.locator('h1[style*="ffd34e"]').waitFor();
  assert.equal(readFileSync(source, "utf8"), html);
  await click("KIKI Studio");
  await field("배치").selectOption("grid");
  await b("입력").dragTo(page.locator(".layoutBoard"));
  await field("내용").fill("이름 <입력>");
  assert.match(
    await page.locator(".studioCode").innerText(),
    /이름 &lt;입력&gt;/,
  );
  await page.screenshot({ path: ".cache/studio-layout.png" });
  await click("편집기에 넣기");
  await frame.locator("section input").waitFor();
  await page.screenshot({ path: ".cache/studio-preview.png" });
  await click("원본 보기");
  await frame.locator("section").waitFor({ state: "detached" });
  await click("변경 보기");
  await frame.locator("section").waitFor();
  await click("KIKI Studio");
  await click("버튼");
  await field("내용").fill("추가 버튼");
  await click("변경 검토");
  await b("포함").waitFor();
  assert.equal(readFileSync(source, "utf8"), html);
  assert.equal(await b("KIKI Studio").isDisabled(), true);
  await click("폐기");
  assert.equal(readFileSync(source, "utf8"), html);
  await click("KIKI Studio");
  await click("SVG 도형");
  await click("화살표");
  const svg = page.locator(".vectorBoard");
  const handle = await svg.locator("[data-handle]").boundingBox();
  await page.mouse.move(handle.x + 4, handle.y + 4);
  await page.mouse.down();
  await page.mouse.move(handle.x + 27, handle.y + 8);
  await page.mouse.up();
  assert.ok(Number(await field("너비").inputValue()) > 150);
  await click("실행 취소");
  await click("다시 실행");
  await page.mouse.move(handle.x - 30, handle.y - 25);
  await click("자유선");
  const board = await svg.boundingBox();
  await page.mouse.move(board.x + 20, board.y + 20);
  await page.mouse.down();
  for (let i = 1; i <= 30; i++)
    await page.mouse.move(
      board.x + 20 + i * 4,
      board.y + 24 + Math.sin(i / 4) * 12,
    );
  await page.mouse.up();
  await svg.locator("g polyline").waitFor({ state: "attached" });
  await page.screenshot({ path: ".cache/studio-svg.png" });
  await field("대상 파일").selectOption("b.svg");
  await click("변경 검토");
  await click("포함");
  await click("최종 확인");
  assert.equal(readFileSync(resolve(dir, "b.svg"), "utf8"), "");
  await click("승인 후 저장");

  await page.waitForFunction(
    () => !document.querySelector(".studioOpen").disabled,
  );
  assert.match(readFileSync(resolve(dir, "b.svg"), "utf8"), /<path/);
  await click("KIKI Studio");
  await click("순서도");
  await field("시작 값").fill("10");
  await field("거짓일 때 출력").fill("아직");
  await field("거짓일 때 더하기").fill("3");
  await click("값 더하기");
  await click("값 출력");
  assert.equal(await page.locator(".trace pre").innerText(), "아직\n14");
  for (const [file, pattern] of [
    ["c.go", /func main/],
    ["d.js", /console.log/],
    ["e.py", /def kiki_flow/],
  ]) {
    await field("대상 파일").selectOption(file);
    await page.locator(".studioCode").filter({ hasText: pattern }).waitFor();
    const input = await page.locator(".studioCode").textContent();
    const options = { input, windowsHide: true };
    if (file === "c.go")
      execFileSync(
        existsSync("go/bin/gofmt.exe") ? resolve("go/bin/gofmt.exe") : "gofmt",
        [],
        options,
      );
    if (file === "e.py")
      execFileSync(
        process.platform === "win32" ? "python" : "python3",
        [
          "-c",
          "import ast,sys;ast.parse(sys.stdin.buffer.read().decode('utf8'))",
        ],
        options,
      );
    if (file === "d.js") new Script(input);
  }
  await page.screenshot({ path: ".cache/studio-flow.png" });
  await page.setViewportSize({ width: 390, height: 844 });
  assert.ok(
    await page
      .locator(".studio")
      .evaluate((d) => d.scrollWidth <= d.clientWidth + 1),
  );
  await page.screenshot({ path: ".cache/studio-mobile.png" });
  await click("변경 검토");
  await b("포함").waitFor();
  await click("폐기");
  assert.equal(readFileSync(resolve(dir, "e.py"), "utf8"), "");
});
await check("examples/studio", async ({ page, click }) => {
  await click("HTML/CSS 미리보기");
  const frame = page.frameLocator(".live iframe");
  await frame.locator("h1").waitFor();
  await click("모바일");
  await page.waitForFunction(() => {
    const main = document
      .querySelector(".live iframe")
      .contentDocument?.querySelector("main");
    return (
      main &&
      getComputedStyle(main).display === "grid" &&
      getComputedStyle(main).gridTemplateColumns.split(" ").length === 1
    );
  });
  await frame.locator("h1").click();
  await click("스타일 적용");
  await frame.locator("h1[style]").waitFor();
  await page.screenshot({ path: ".cache/studio-gallery.png" });
  await click("데스크톱");
  await page.waitForFunction(
    () =>
      getComputedStyle(
        document
          .querySelector(".live iframe")
          .contentDocument.querySelector("main"),
      ).gridTemplateColumns.split(" ").length === 2,
  );
});
await check("example.txt", async ({ click, page }) => {
  await click("KIKI Studio");
  await click("순서도");
  await click("편집기에 넣기");
  await page
    .locator(".cm-line")
    .filter({ hasText: "func main" })
    .first()
    .waitFor();
});
if (!process.exitCode)
  console.log(
    "PASS responsive CSS, selection, layout, SVG, flow code, review, approval, discard, single-file mode",
  );
