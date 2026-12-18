import { chromium } from "playwright-core";
import { spawn, execFileSync } from "node:child_process";
import {
  mkdtempSync,
  mkdirSync,
  writeFileSync,
  readFileSync,
  existsSync,
} from "node:fs";
import { resolve } from "node:path";
import { once } from "node:events";
import { createInterface } from "node:readline";
import assert from "node:assert/strict";
const dir = mkdtempSync(resolve(".cache/storage-")),
  root = resolve(dir, "repo");
mkdirSync(root);
writeFileSync(resolve(root, "hello.txt"), "initial");
const env = {
  ...process.env,
  KIKI_CONFIG_HOME: dir,
  GIT_CEILING_DIRECTORIES: dir,
  GIT_CONFIG_NOSYSTEM: "1",
  GIT_CONFIG_GLOBAL: resolve(dir, "empty"),
};
const server = spawn(
  env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
  ["-gui", "-tools", root],
  { windowsHide: true, env },
);
const url = once(createInterface({ input: server.stdout }), "line");
const browser = await chromium.launch({ channel: "msedge", headless: true });
const p = await browser.newPage({ viewport: { width: 1380, height: 824 } });
const errors = [];
const cancellations = [];
function storageChoice(response) {
  const req = response.request();
  if (req.method() !== "POST" || new URL(req.url()).pathname !== "/api") return;
  const body = req.postDataJSON();
  if (body.Action === "storage") return body.Choice;
}
p.on("response", (response) => {
  const choice = storageChoice(response);
  if (choice === "cancel") cancellations.push(response.status());
  if (choice && !response.ok()) errors.push([choice, response.status()]);
});
p.setDefaultTimeout(12000);
p.on("pageerror", (e) => errors.push(e.message));
p.on("dialog", (d) => d.accept());
const button = (name) => p.getByRole("button", { name, exact: true }),
  click = (name) => button(name).click();
const open = async () => {
  await click("프로젝트 및 Git");
  await click("파일 저장소");
  await p
    .locator(".fileShelf")
    .getByRole("button", { name: "hello.txt", exact: true })
    .waitFor();
};
const name = (value) => p.getByLabel("저장소 이름").fill(value);
const upload = async (file, content) => {
  const chooser = p.waitForEvent("filechooser");
  await click("업로드");
  await (
    await chooser
  ).setFiles({
    name: file,
    mimeType: "text/plain",
    buffer: Buffer.from(content),
  });
};
try {
  await p.goto((await url)[0]);
  await open();
  await upload("discard.txt", "discard");
  const cancelled = p.waitForResponse((r) => storageChoice(r) === "cancel");
  await p.locator(".fileShelf").getByRole("button", { name: "취소", exact: true }).click();
  assert.equal((await cancelled).status(), 200);
  assert(!existsSync(resolve(root, "discard.txt")));
  await click("새 프로젝트");
  await name("starlight");
  await click("생성 내용 확인");
  await button("승인 후 생성").waitFor();
  assert(!existsSync(resolve(root, "starlight")));
  await click("승인 후 생성");
  await p
    .locator(".workbench .cm-content")
    .filter({ hasText: "반가워요" })
    .waitFor();
  await open();
  await click("새 폴더");
  await name("empty");
  await click("폴더 만들기");
  await click("empty 빈 폴더 삭제");
  await button("empty").waitFor({ state: "detached" });
  assert(!existsSync(resolve(root, "empty")));
  await p
    .locator(".fileShelf")
    .getByRole("button", { name: "starlight", exact: true })
    .click();
  await upload("sample.py", "print(42)\n");
  await button("승인 후 생성").waitFor();
  assert(!existsSync(resolve(root, "starlight/sample.py")));
  await click("승인 후 생성");
  await p.locator(".workbench .cm-content").filter({ hasText: "42" }).waitFor();
  await open();
  await p
    .locator(".fileShelf")
    .getByRole("button", { name: "starlight", exact: true })
    .click();
  const tab = p.context().waitForEvent("page");
  await click("이 폴더를 별도 프로젝트로 열기");
  const child = await tab;
  await child.locator(".workbench .cm-content").first().waitFor();
  await child.close();
  const dl = p.waitForEvent("download");
  await click("sample.py 다운로드");
  assert.equal(readFileSync(await (await dl).path(), "utf8"), "print(42)\n");
  await click("작업공간");
  await p
    .locator(".fileShelf")
    .getByRole("button", { name: "hello.txt", exact: true })
    .waitFor();
  await p.screenshot({ path: ".cache/web42-storage.png" });
  await p.setViewportSize({ width: 390, height: 760 });
  assert(
    await p
      .locator("dialog[open]")
      .evaluate((d) => d.scrollWidth <= d.clientWidth + 1),
  );
  await p.screenshot({ path: ".cache/web42-mobile.png" });
  await p.setViewportSize({ width: 1380, height: 824 });
  await upload("hello.txt", "replacement");
  await button("포함").waitFor();
  assert.equal(readFileSync(resolve(root, "hello.txt"), "utf8"), "initial");
  await click("폐기");
  await button("수정 내용 검토").waitFor();
  assert.equal(readFileSync(resolve(root, "hello.txt"), "utf8"), "initial");
  await open();
  await click("Git 연결");
  await click("현재 폴더에 Git 저장소 만들기");
  await p
    .getByLabel("origin 주소")
    .fill("https://example.invalid/team/demo.git");
  await click("origin 등록");
  await button("Fetch").waitFor();
  assert.equal(
    execFileSync("git", ["remote", "get-url", "origin"], {
      cwd: root,
      windowsHide: true,
      encoding: "utf8",
      env,
    }).trim(),
    "https://example.invalid/team/demo.git",
  );
  assert.deepEqual(cancellations, [200]);
  assert.deepEqual(errors, []);
  console.log(
    "PASS project, folders, upload, download, review discard, mobile and local Git",
  );
} catch (e) {
  await p.screenshot({ path: ".cache/web42-error.png" });
  console.error(errors);
  throw e;
} finally {
  server.kill();
  await browser.close();
}
