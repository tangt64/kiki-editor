import { chromium } from "playwright-core";
import { spawn, execFileSync } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import { writeFileSync, mkdtempSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { createInterface } from "node:readline";
import { once } from "node:events";
import assert from "node:assert/strict";

export async function checkAdmin(origin, key, local = false) {
  const browser = await chromium.launch({ channel: "msedge", headless: true });
  try {
    const admin = await browser.newPage(),
      guest = await browser.newPage();
    const button = (p, name) => p.getByRole("button", { name, exact: true });
    const click = (p, name) => button(p, name).click();
    const field = (name) => guest.getByLabel(name, { exact: true });
    for (const p of [admin, guest]) {
      p.setDefaultTimeout(20000);
      p.on("dialog", (d) => d.accept());
    }
    await admin.goto(new URL("/#admin", origin).href);
    const enter = async (secret) => {
      await admin.getByLabel("관리자 키").fill(secret);
      await click(admin, "관리자 접속");
    };
    await enter("0".repeat(64));
    await admin.getByRole("alert").waitFor();
    await enter(key);
    await admin.getByText("데모 관리", { exact: true }).waitFor();
    assert(
      await admin.evaluate(
        () => localStorage.length === 0 && sessionStorage.length === 0,
      ),
    );
    if (local) {
      await click(admin, "발급 일시 중지");
      await click(admin, "발급 재개");
      await button(admin, "발급 일시 중지").waitFor();
    }
    await guest.goto(origin);
    await click(guest, "임시 계정 발급받기");
    await button(guest, "비밀번호 보기").waitFor();
    const user = await field("계정").inputValue();
    const password = await field("비밀번호").inputValue();
    assert(user.startsWith("trial-") && password.length >= 20);
    await click(guest, "로그인");
    await guest
      .locator("header")
      .getByText(/임시 ·/)
      .waitFor();
    console.log("PASS administrator authentication and trial login");
    await click(guest, "프로젝트 및 Git");
    const shelf = guest.locator(".fileShelf");
    await shelf.getByText(/4.0 MiB/).waitFor();
    const body = Buffer.from("개인 작업공간 확인\n");
    const picker = guest.waitForEvent("filechooser");
    await click(guest, "업로드");
    await (
      await picker
    ).setFiles({ name: "check.txt", mimeType: "text/plain", buffer: body });
    await click(guest, "승인 후 생성");
    await shelf.waitFor({ state: "hidden" });
    await click(guest, "프로젝트 및 Git");
    const download = guest.waitForEvent("download");
    await click(guest, "check.txt 다운로드");
    assert(readFileSync(await (await download).path()).equals(body));
    await click(guest, "닫기");
    console.log("PASS approved upload and download");
    await click(admin, "새로고침");
    const row = admin.getByRole("row").filter({ hasText: user });
    await row.waitFor();
    await row.getByRole("button", { name: "세션 종료" }).click();
    await field("계정").waitFor();
    await field("계정").fill(user);
    await field("비밀번호").fill(password);
    await click(guest, "로그인");
    await guest
      .locator("header")
      .getByText(/임시 ·/)
      .waitFor();
    await click(guest, "프로젝트 및 Git");
    await button(guest, "check.txt 다운로드").waitFor();
    await click(guest, "닫기");
    await row.getByRole("button", { name: "임시 계정 만료" }).click();
    await row.waitFor({ state: "hidden" });
    await field("계정").waitFor();
    await field("계정").fill(user);
    await field("비밀번호").fill(password);
    const login = guest.waitForResponse(
      (r) => new URL(r.url()).pathname === "/login",
    );
    await click(guest, "로그인");
    assert.equal((await login).status(), 401);
    await click(admin, "나가기");
    await admin.getByLabel("관리자 키").waitFor();
    console.log(
      "PASS disconnect, re-login, file persistence, revocation and expired login denial",
    );
  } finally {
    await browser.close();
  }
}

if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  const dir = mkdtempSync(resolve(".cache/admin-")),
    file = resolve(dir, "team.accounts.json");
  const bin = process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe";
  const key = randomBytes(32).toString("hex");
  execFileSync(
    bin,
    ["-shared", file, "-beta-admin", "add", "-beta-user", "invite"],
    { input: randomBytes(20).toString("hex"), windowsHide: true },
  );
  writeFileSync(
    resolve(dir, ".dashboard"),
    Math.floor(Date.now() / 1000 + 900) +
      " " +
      createHash("sha256").update(key).digest("hex"),
  );
  const proc = spawn(bin, ["-shared", file], {
    windowsHide: true,
    env: { ...process.env, KIKI_TRIAL_DIR: dir },
  });
  try {
    const [origin] = await once(
      createInterface({ input: proc.stdout }),
      "line",
    );
    await checkAdmin(origin, key, true);
  } finally {
    proc.kill();
  }
}
