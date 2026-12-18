import { chromium } from "playwright-core";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { createInterface } from "node:readline";
import { createServer } from "node:http";
import { mkdtempSync, writeFileSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";
const dir = mkdtempSync(resolve(".cache/maker-"));
for (const name of ["main.go", "test.py", "app.js", "index.html"])
  writeFileSync(resolve(dir, name), "");
const live = process.env.KIKI_MAKER_LIVE === "1";
if (live && new URL(process.env.KIKI_URL).hostname !== "127.0.0.1")
  throw Error("loopback only");
const requests = [];
const mock = createServer(async (req, res) => {
  let raw = "";
  for await (const x of req) raw += x;
  const data = JSON.parse(raw);
  requests.push(data);
  const design = {
    title: "합계",
    items: [
      { op: "set", target: "x", value: 7, repeat: 1 },
      { op: "print", target: "x", value: 0, repeat: 1 },
    ],
  };
  if (requests.length === 1) design.items[0].op = "execute";
  res.end(
    JSON.stringify({
      choices: [
        { finish_reason: "stop", message: { content: JSON.stringify(design) } },
      ],
    }),
  );
});
if (!live) {
  mock.listen(0, "127.0.0.1");
  await once(mock, "listening");
}
const proc = spawn(
  process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
  ["-gui", dir],
  {
    windowsHide: true,
    env: {
      ...process.env,
      KIKI_CONFIG_HOME: dir,
      ...(live
        ? {}
        : {
            KIKI_MODEL: "mock",
            KIKI_URL: "http://127.0.0.1:" + mock.address().port,
            KIKI_KEY: "",
          }),
    },
  },
);
const browser = await chromium.launch({ channel: "msedge", headless: true });
const p = await browser.newPage({ viewport: { width: 1380, height: 824 } });
p.setDefaultTimeout(8500);
const errors = [];
p.on("dialog", (d) => d.accept());
p.on("pageerror", (e) => errors.push(e.message));
const btn = (name) => p.getByRole("button", { name, exact: true }),
  click = (name) => btn(name).click(),
  field = (name) => p.getByLabel(name, { exact: true });
async function download(name) {
  const promised = p.waitForEvent("download");
  await click("내려받기");
  const d = await promised;
  await d.saveAs(resolve(dir, name));
  return readFileSync(resolve(dir, name), "utf8");
}
try {
  const [url] = await once(createInterface({ input: proc.stdout }), "line");
  await p.goto(url);
  await click("KIKI Studio");
  await click("프로그램 설계");
  await click("중단점 2");
  await click("연속 실행");
  await p.getByText(/블록 2 · 1회차/).waitFor();
  await click("한 단계");
  await p.locator(".mkVar").first().filter({ hasText: "2 → 3" }).waitFor();
  await click("이전");
  await click("요소 추가");
  await field("동작").selectOption("print");
  await click("위로 이동");
  await click("설계 실행 취소");
  await click("요소 삭제");
  await click("한 단계");
  await p.screenshot({ path: ".cache/web31.png" });
  for (const lang of ["go", "py", "js"]) {
    await field("생성 언어").selectOption(lang);
    await download("blocks." + lang);
  }
  await click("Go GUI");
  await p.locator(".mkWindow input").fill("KIKI");
  await click("인사하기");
  await p
    .locator(".mkWindow output")
    .filter({ hasText: "인사하기 · KIKI" })
    .waitFor();
  assert.match(await download("window.go"), /SetHtml/);
  await click("API 설계");
  await click("요청 시뮬레이션");
  await p.locator(".mkRequest pre").filter({ hasText: "hello" }).waitFor();
  await p.locator(".mkRequest .btn").nth(1).click();
  await field("JSON 요청 본문").fill("bad");
  await click("요청 시뮬레이션");
  await p.getByText(/HTTP 400/).waitFor();
  await field("JSON 요청 본문").fill('{"a":12}');
  await click("요청 시뮬레이션");
  await p.locator(".mkRequest pre").filter({ hasText: "12" }).waitFor();
  await download("server.go");
  await click("게임 제작");
  await click("칸 1,0");
  await click("게임 시작");
  await click("right");
  await p.locator(".mkGame b").filter({ hasText: "1점" }).waitFor();
  await p.screenshot({ path: ".cache/web34.png" });
  const html = await download("game.html");
  assert.match(html, /function step/);
  const game = await browser.newPage();
  await game.route("http://127.0.0.1:19001/**", (route) =>
    route.fulfill({
      contentType: "text/html",
      body: route.request().url().endsWith("game")
        ? html
        : '<iframe sandbox="allow-scripts" src="/game"></iframe>',
    }),
  );
  await game.goto("http://127.0.0.1:19001/");
  await game.frameLocator("iframe").locator("main span").first().click();
  await game.keyboard.press("ArrowRight");
  await game
    .frameLocator("iframe")
    .locator("p")
    .filter({ hasText: "1점" })
    .waitFor({ timeout: 4000 });
  console.log("game ok");
  await game.close();
  await p.bringToFront();
  await click("블록 프로그래밍");
  await field("생성 언어").selectOption("go");
  await field("디자인 요청").fill(
    "기존 블록을 교체하고 x에 7을 지정한 후 x를 한 번 출력하는 두 블록으로 만드세요.",
  );
  if (!live) {
    await click("설계 제안 요청");
    await p.getByText(/동작 값을 확인/).waitFor();
    assert.equal(await btn("설계 반영").count(), 0);
  }
  if (live)
    p.on("response", async (r) => {
      if (
        r.url().endsWith("/api") &&
        r.request().postDataJSON()?.Mode === "design" &&
        r.ok()
      ) {
        const value = JSON.parse(await r.json());
        console.log(
          "Local design blocks",
          JSON.stringify(value.items).slice(0, 360),
        );
      }
    });
  await click("설계 제안 요청");
  await p
    .locator(".studioBottom [role=status]")
    .filter({ hasText: /요청|형식|오류|확인하세요/ })
    .or(btn("설계 반영"))
    .first()
    .waitFor({ timeout: live ? 185000 : 8000 });
  await btn("설계 반영").waitFor();
  assert.equal(await btn("교체 검토").isDisabled(), true);
  await click("설계 반영");
  await p.locator(".studio small").filter({ hasText: "초안 보관됨" }).first().waitFor();
  await p.reload();
  await click("KIKI Studio");
  await click("프로그램 설계");
  assert.match(await p.locator(".mkSource pre").innerText(), /x = 7/);
  await click("한 단계");
  await click("한 단계");
  await p.locator(".mkDebug pre").filter({ hasText: "7" }).waitFor();
  await p.screenshot({
    path: live ? ".cache/web36-live.png" : ".cache/web36.png",
  });
  await p.setViewportSize({ width: 390, height: 720 });
  await p.screenshot({ path: ".cache/maker-mobile.png" });
  await p.setViewportSize({ width: 1380, height: 824 });
  await click("교체 검토");
  await btn("폐기").waitFor();
  assert.equal(readFileSync(resolve(dir, "main.go"), "utf8"), "");
  await click("폐기");
  assert.equal(readFileSync(resolve(dir, "main.go"), "utf8"), "");
  assert.deepEqual(errors, []);
  console.log("PASS WEB 31–36", live ? "local model" : "mock", dir);
} catch (e) {
  console.error(
    String(e).slice(0, 350),
    errors,
    await p
      .locator(".studioBottom")
      .innerText()
      .catch(() => ""),
  );
  await p.screenshot({ path: ".cache/maker-error.png" }).catch(() => {});
  throw e;
} finally {
  proc.kill();
  await browser.close();
  mock.close();
}
