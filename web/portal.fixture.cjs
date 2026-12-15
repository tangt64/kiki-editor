const http = require("node:http"),
  fs = require("node:fs"),
  assert = require("node:assert/strict"),
  { once } = require("node:events"),
  { chromium } = require("playwright-core");
module.exports = async function ({
  dir,
  launch,
  first,
  api,
  env,
  previewPort,
  project,
}) {
  const Scope = {
    Provider: "test",
    User: "lee",
    Project: "sample",
    Resource: "vm1",
    Workspace: "repo",
  };
  const Allow = [
    "read",
    "propose",
    "approve",
    "send_to_model",
    "execute",
    "verify",
    "terminal",
    "preview",
  ];
  const Permissions = Object.fromEntries(Allow.map((a) => [a, true]));
  const used = new Set();
  let revoked = false,
    disconnected = 0;
  const portal = http.createServer(async (req, res) => {
    let body = "";
    for await (const b of req) body += b;
    const x = JSON.parse(body);
    const deny = () => {
      res.writeHead(403);
      res.end();
    };
    if (
      req.headers.authorization !== "Bearer ephemeral-mock" ||
      x.Audience !== "kiki-editor"
    )
      return deny();
    if (req.url.endsWith("/exchange")) {
      if (
        !["once", "other", "second", "browser", "manual"].includes(x.Code) ||
        used.has(x.Code)
      )
        return deny();
      used.add(x.Code);
    } else if (req.url.endsWith("/disconnect")) {
      disconnected++;
      res.end();
      return;
    } else if (!req.url.endsWith("/refresh") || revoked || !x.Lease)
      return deny();
    res.end(
      JSON.stringify({
        Audience: "kiki-editor",
        Lease: "lease-" + (x.Code || x.Lease.slice(6)),
        Status: "active",
        Scope: x.Code === "other" ? { ...Scope, User: "other" } : Scope,
        Permissions,
        ExpiresAt: new Date(Date.now() + 120000).toISOString(),
      }),
    );
  });
  portal.listen(0, "127.0.0.1");
  await once(portal, "listening");
  env.KIKI_LAB_TOKEN = "ephemeral-mock";
  env.KIKI_LAB_URL = "http://127.0.0.1:" + portal.address().port;
  const file = dir + "/shared.accounts.json";
  fs.writeFileSync(
    file,
    JSON.stringify({
      Minutes: 15,
      Labs: [
        {
          Scope,
          Allow,
          Alias: "fixture",
          Root: "/demo",
          PreviewPort: previewPort,
        },
      ],
    }),
  );
  const root = (await first(launch(["-shared", file]))).trim();
  const post = (path, key, body = {}) =>
    fetch(root + path, {
      method: "POST",
      headers: { "X-Kiki": key },
      body: JSON.stringify(body),
    });
  const exchange = (Code) => post("lab/exchange", "login", { Code });
  assert.equal((await exchange("other")).status, 403);
  const response = await exchange("once");
  assert.equal(response.status, 200);
  const { Key } = await response.json();
  assert.equal((await exchange("once")).status, 403);
  const url = root + "#" + Key;
  assert.equal((await api(url, "state")).ReadOnly, true);
  await assert.rejects(api(url, "ask", { Text: "test", Paths: ["sample.js"] }));
  assert.equal((await post("lab/activate", Key)).status, 200);
  const state = await api(url, "state");
  assert.equal(state.ReadOnly, false);
  assert.equal(
    (await api(url, "labPreview", { Confirmed: true })).HTML,
    "fixture-preview",
  );
  const goSource = fs.readFileSync(project + "/main.go", "utf8");
  if (process.env.KIKI_INTEGRATION) {
    const def = await api(url, "lsp", {
      Lang: "go",
      Path: "main.go",
      Text: goSource,
      Line: 4,
      Column: 24,
      Choice: "definition",
    });
    assert.equal(def.Path, "main.go");
    console.log("PASS portal gopls");
  }
  const fileName = project + "/sample.js";
  fs.writeFileSync(fileName, 'console.log("old")');
  const proposal = await api(url, "ask", {
    Text: "new",
    Version: 0,
    Paths: ["sample.js"],
  });
  const verdict = await api(url, "audit", {
    Version: proposal.Version,
    Text: "new",
    Choice: proposal.Candidate,
    Confirmed: true,
  });
  assert.equal(verdict.Audit.Checks[0].Status, "pass");
  const keep = await api(url, "decide", {
    ID: proposal.Review[0].Blocks[0].ID,
    Choice: "keep",
    Version: proposal.Version,
  });
  const final = await api(url, "final", { Version: keep.Version });
  assert.match(fs.readFileSync(fileName, "utf8"), /old/);
  const saved = await api(url, "approve", { Version: final.Version });
  assert.match(fs.readFileSync(fileName, "utf8"), /updated/);
  const job = {
    Version: saved.Version,
    Path: "sample.js",
    Lang: "js",
    Environment: "local",
    Confirmed: true,
  };
  assert.equal((await api(url, "build", job)).OK, true);
  assert.match((await api(url, "run", job)).Log, /updated/);
  if (process.env.KIKI_WSL) {
    const edit = await api(url, "edit", {
      Version: saved.Version,
      Changes: [
        {
          Path: "main.go",
          Base: goSource,
          Text: goSource + "// in sandbox only\n",
        },
      ],
    });
    const verified = await api(url, "verify", {
      Path: "main.go",
      Version: edit.Version,
      Confirmed: true,
      Environment: "wsl",
    });
    assert.equal(verified.OK, true, verified.Log.slice(-240));
    assert.equal(fs.readFileSync(project + "/main.go", "utf8"), goSource);
    await api(url, "reject", { Version: edit.Version });
    console.log("PASS portal isolated verify");
  }
  assert.equal((await post("logout", Key)).status, 200);
  await assert.rejects(api(url, "state"));
  console.log(
    "PASS portal identity, code replay, read-only, preview, generation, review, approval and run",
  );
  env.KIKI_LAB_CODE = "second";
  const cli = launch(["-shared", file, "-lab-console"]);
  delete env.KIKI_LAB_CODE;
  let output = "";
  cli.stdout.on("data", (chunk) => (output += chunk));
  cli.stdin.end("/read sample.js\n/quit\n");
  await once(cli, "exit");
  assert.match(output, /updated/);
  console.log("PASS lab console read");
  const browser = await chromium.launch({ channel: "msedge", headless: true });
  try {
    const launcher = await browser.newPage({
      viewport: { width: 1380, height: 824 },
    });
    const js = fs.readFileSync(
      require.resolve("./portal-launcher.mjs"),
      "utf8",
    );
    await launcher.addScriptTag({
      type: "module",
      content:
        js +
        "\ndocument.body.append(editorButton(" +
        JSON.stringify(new URL(root).origin) +
        ", async () => 'browser'))",
    });
    const tab = launcher.context().waitForEvent("page");
    await launcher.getByRole("button", { name: "KIKI Editor로 열기" }).click();
    const page = await tab;
    page.setDefaultTimeout(12000);
    const button = (name) => page.getByRole("button", { name, exact: true });
    const click = (name) => button(name).click();
    page.on("dialog", (d) => d.accept());
    await page.waitForURL(root + "**");
    await click("읽기 전용으로 연결");
    await button("터미널랩 자원").waitFor();
    assert.equal(page.url(), root);
    await click("터미널랩 자원");
    await page.screenshot({ path: ".cache/portal.png" });
    await click("허용된 기능 활성화");
    await click("터미널 (Ctrl+`)");
    await page.getByLabel("셸 선택").selectOption("cmd");
    const opening = page.waitForEvent("websocket");
    await click("연결");
    const socket = await opening;
    await page.waitForFunction(() =>
      Array.from(document.querySelectorAll(".xterm-rows")).some((row) =>
        row.textContent.includes("Microsoft"),
      ),
    );
    const closed = socket.waitForEvent("close", { timeout: 12000 });
    const before = disconnected;
    revoked = true;
    await Promise.all([closed, button("로그인").waitFor()]);
    assert.ok(disconnected > before);
    revoked = false;
    await click("터미널랩 연결");
    await page.getByLabel("일회성 코드").fill("manual");
    await click("읽기 전용으로 연결");
    await button("터미널랩 자원").waitFor();
    await click("로그아웃");
    await button("로그인").waitFor();
    console.log("PASS revoked socket closure, manual reconnect and logout");
    console.log(
      "PASS browser portal handoff, terminal, resource revocation and logout",
    );
  } finally {
    await browser.close();
    portal.close();
  }
};
