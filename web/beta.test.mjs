import { chromium } from "playwright-core";
import { mkdtempSync, readFileSync } from "node:fs";
import { randomBytes } from "node:crypto";
import { spawn, execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { once } from "node:events";
import { createInterface } from "node:readline";
import assert from "node:assert/strict";

const dir = mkdtempSync(resolve(".cache/beta-")),
  file = resolve(dir, "team.accounts.json");
const bin = process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe";
const password = randomBytes(20).toString("hex");
const live = process.env.KIKI_BETA_LIVE === "1";
function admin(action, user = "alice") {
  return execFileSync(
    bin,
    ["-shared", file, "-beta-admin", action, "-beta-user", user],
    { windowsHide: true, input: password, encoding: "utf8" },
  );
}
for (const name of ["alice", "bob"]) {
  admin("add", name);
  admin("run-on", name);
}
admin("add", "guest");
assert(!admin("list").includes(password));
const cfg = JSON.parse(readFileSync(file));
assert.notEqual(
  cfg.Accounts.alice.Projects.demo.Root,
  cfg.Accounts.bob.Projects.demo.Root,
);
let proc, origin;
async function stop() {
  const done = once(proc, "exit");
  proc.kill();
  await done;
}
async function start() {
  proc = spawn(bin, ["-shared", file], {
    windowsHide: true,
    env: {
      ...process.env,
      KIKI_TRIAL_DIR: dir,
      KIKI_BETA_IMAGE: live ? process.env.KIKI_BETA_IMAGE : "",
    },
  });
  [origin] = await once(createInterface({ input: proc.stdout }), "line");
}
async function request(path, body, key = "login") {
  return fetch(new URL(path, origin), {
    method: "POST",
    headers: { "X-Kiki": key, "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}
async function login(User) {
  const r = await request("login", {
    User,
    Password: password,
    Project: "demo",
  });
  assert.equal(r.status, 200);
  const { Key } = await r.json();
  return Key;
}
const api = (key, Action, opt = {}) => request("api", { Action, ...opt }, key);
const run = async (key, Text) => {
  const { Version } = await (await api(key, "state")).json();
  const r = await api(key, "play", {
    Text,
    Version,
    Lang: "py",
    Confirmed: true,
    Environment: "preview",
  });
  assert.equal(r.status, 200);
  const output = (await r.text())
    .trim()
    .split("\n")
    .map((s) => JSON.parse(s))
    .at(-1);
  assert.equal(output.State?.OK, true, JSON.stringify(output));
  return output.State.Log;
};
await start();
let browser;
try {
  const a = await login("alice"),
    b = await login("bob"),
    guest = await login("guest");
  for (const action of ["build", "run", "play", "terminalAI"])
    assert.equal((await api(guest, action)).status, 403);
  assert.equal((await api(a, "build")).status, 403);
  if (live) {
    const [x, y] = await Promise.all([
      run(
        a,
        "from pathlib import Path\np=Path('/tmp/marker')\np.write_text('alice')\nprint(p.read_text())",
      ),
      run(
        b,
        "from pathlib import Path\nprint('bob',Path('/tmp/marker').exists(),Path('index.html').exists())",
      ),
    ]);
    assert.equal(x.trim(), "alice");
    assert.equal(y.trim(), "bob False False");
    assert.equal(
      (
        await run(
          a,
          "from pathlib import Path\nprint(Path('/tmp/marker').exists())",
        )
      ).trim(),
      "False",
    );
    console.log("PASS live Podman isolation and fresh filesystem");
  }
  if (process.env.KIKI_BETA_API_ONLY !== "1") {
    browser = await chromium.launch({ channel: "msedge", headless: true });
    const p = await browser.newPage({ viewport: { width: 1380, height: 824 } });
    p.setDefaultTimeout(10000);
    p.on("dialog", (d) => d.accept());
    const click = (name) =>
      p.getByRole("button", { name, exact: true }).click();
    const field = (name) => p.getByLabel(name, { exact: true });
    await p.goto(origin);
    await click("임시 계정 발급받기");
    await p.getByText("비밀번호 보기", { exact: true }).waitFor();
    const trialUser = await field("계정").inputValue();
    const trialPassword = await field("비밀번호").inputValue();
    assert(trialUser.startsWith("trial-") && trialPassword.length >= 20);
    assert.equal(await field("비밀번호").getAttribute("type"), "password");
    await click("비밀번호 보기");
    assert.equal(await field("비밀번호").getAttribute("type"), "text");
    await click("로그인");
    await p
      .locator("header")
      .getByText(/임시 ·/)
      .waitFor();
    assert.equal((await api(a, "state")).status, 200);
    await click("프로젝트 및 Git");
    await p
      .locator(".fileShelf")
      .getByText(/4.0 MiB/)
      .waitFor();
    await click("새 파일");
    await field("저장소 이름").fill("trial.txt");
    await click("생성 내용 확인");
    await click("승인 후 생성");
    await p.locator(".fileShelf").waitFor({ state: "hidden" });
    await click("로그아웃");
    await field("계정").fill(trialUser);
    await field("비밀번호").fill(trialPassword);
    await click("로그인");
    await click("프로젝트 및 Git");
    await p
      .locator(".fileShelf")
      .getByRole("button", { name: "trial.txt", exact: true })
      .waitFor();
    assert(!(await (await api(a, "state")).json()).Files.includes("trial.txt"));
    await click("닫기");
    await click("로그아웃");
    await field("계정").waitFor();
    console.log(
      "PASS trial issuance, re-login, quota, invitation continuity and isolation",
    );
    let firstLogin = true;
    async function open() {
      await p.goto(origin);
      await p.getByText("KIKI Editor 데모용 로그인", { exact: true }).waitFor();
      await field("계정").fill("alice");
      await field("비밀번호").fill(password);
      assert.equal(await field("프로젝트").inputValue(), "demo");
      await click("로그인");
      await p
        .locator("header .brand")
        .getByText("데모용", { exact: true })
        .waitFor();
      await click("프로젝트 및 Git");
      const space = p.locator(".fileShelf");
      await space.getByText(/64.0 MiB/).waitFor();
      assert.equal(
        await space.getByRole("button", { name: "Git 연결" }).count(),
        0,
      );
      if (firstLogin) {
        firstLogin = false;
        await click("새 파일");
        await field("저장소 이름").fill("alice.txt");
        await click("생성 내용 확인");
        await click("승인 후 생성");
        await p.locator(".fileShelf").waitFor({ state: "hidden" });
        const other = await (await api(b, "state")).json();
        assert(!other.Files.includes("alice.txt"));
        assert(
          (await (await api(a, "state")).json()).Files.includes("alice.txt"),
        );
        console.log("PASS account storage, quota UI and file isolation");
      } else {
        await space
          .getByRole("button", { name: "alice.txt", exact: true })
          .waitFor();
        await click("닫기");
      }
      if (live) {
        await click("Playground");
        await p.locator(".pg .cm-content").fill("print('web' + '40')");
        await click("전체 실행");
        await p
          .locator(".pg pre")
          .filter({ hasText: "web40" })
          .first()
          .waitFor({ timeout: 60000 });
        await click("실험 닫기");
      }
      await click("KIKI Studio");
      await click("화면 조립");
    }
    await open();
    const canvases = [
      ["화면 조립", "내용", "달빛 여행"],
      ["SVG 도형", "X", "27"],
      ["순서도", "시작 값", "37"],
    ];
    const programs = [
      ["블록 프로그래밍", "정수", "43"],
      ["Go GUI", "표시 문구", "밤하늘"],
      ["API 설계", "경로", "/moon"],
      ["게임 제작", "설계 제목", "달나라"],
    ];
    async function modes(rows, check) {
      for (const [mode, key, value] of rows) {
        await click(mode);
        if (check) assert.equal(await field(key).inputValue(), value);
        else await field(key).fill(value);
      }
    }
    await modes(canvases, false);
    await click("프로그램 설계");
    await modes(programs, false);
    await click("설계 보관함");
    await p.screenshot({ path: ".cache/web37-shelf.png" });
    await field("보관할 설계 이름").fill("첫 실험");
    await click("새 버전 저장");
    await p.getByText("첫 실험", { exact: true }).waitFor();
    assert.deepEqual((await (await api(b, "designList")).json()) || [], []);
    await stop();
    await start();
    assert.equal(
      (
        await request("login", {
          User: trialUser,
          Password: trialPassword,
          Project: "demo",
        })
      ).status,
      401,
    );
    await open();
    await click("설계 보관함");
    await click("열기");
    await modes(programs, true);
    await click("Studio");
    await modes(canvases, true);
    console.log("PASS all seven named Studio designs across restart");
    await click("설계 보관함");
    await click("삭제");
    await p.getByText("보관한 설계가 없습니다.").waitFor();
    await click("별빛 탐험");
    await click("게임 시작");
    await click("right");
    await p.locator(".mkGame b").filter({ hasText: "1점" }).waitFor();
    await p.screenshot({ path: ".cache/web40.png" });
    console.log("PASS library persistence, isolation, deletion, guided game");
  }
  const token = await login("alice");
  admin("disable");
  assert.equal((await api(token, "state")).status, 401);
  assert.equal(
    (
      await request("login", {
        User: "alice",
        Password: password,
        Project: "demo",
      })
    ).status,
    401,
  );
  admin("enable");
  await login("alice");
  console.log(
    "PASS beta provisioning, restricted permissions, suspension and reactivation",
  );
} finally {
  await browser?.close();
  if (proc.exitCode === null && !proc.signalCode) await stop();
}
