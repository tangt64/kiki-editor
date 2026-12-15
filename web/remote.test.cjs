const { Server, utils } = require("../.cache/ssh-test/node_modules/ssh2");
const fs = require("node:fs"),
  path = require("node:path"),
  net = require("node:net"),
  http = require("node:http"),
  assert = require("node:assert/strict");
const { spawn } = require("node:child_process"),
  { once } = require("node:events"),
  { createInterface } = require("node:readline");
const key = utils.generateKeyPairSync("ed25519"),
  exe = path.resolve(process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe");
const dir = fs.mkdtempSync(path.resolve(".cache/ssh-test/session-")),
  cfg = path.join(dir, "config");
const env = {
  ...process.env,
  KIKI_CONFIG_HOME: dir,
  KIKI_SSH_CONFIG: cfg,
  KIKI_KEY: "",
  KIKI_URL: "",
  KIKI_MODEL: "",
};
const procs = [],
  clients = [];
const launch = (args) => {
  const p = spawn(exe, args, { cwd: dir, env, windowsHide: true });
  procs.push(p);
  p.stderr.on("data", (b) => console.error(String(b).slice(0, 160)));
  return p;
};
const first = async (p) =>
  (await once(createInterface({ input: p.stdout }), "line"))[0];
const api = async (url, Action, data = {}) => {
  const [root, token] = url.split("#");
  const r = await fetch(root + "api", {
    method: "POST",
    headers: { "X-Kiki": token },
    body: JSON.stringify({ Action, ...data }),
  });
  if (!r.ok) throw Error((await r.text()).slice(0, 140));
  if (r.headers.get("content-type")?.includes("ndjson")) {
    const last = JSON.parse((await r.text()).trim().split("\n").at(-1));
    if (last.Error) throw Error(last.Error);
    return last.State;
  }
  return r.json();
};
const project = path.join(dir, "demo");
fs.mkdirSync(project);
const sample = path.join(project, "sample.js");
const goFile =
  'package main\n\nfunc greet() string { return "KIKI" }\nfunc main() { println(greet()) }\n';
fs.writeFileSync(project + "/go.mod", "module example.org/demo\n\ngo 1.23\n");
fs.writeFileSync(project + "/main.go", goFile);
const pathVar = Object.keys(env).find((k) => k.toLowerCase() === "path");
env[pathVar] = [
  path.resolve(".cache/bin"),
  path.resolve("go/bin"),
  env[pathVar],
].join(path.delimiter);
const oldCode = 'console.log("old")',
  newCode = 'console.log("updated")';
fs.writeFileSync(sample, oldCode);
const model = http.createServer(async (req, res) => {
  let data = "";
  for await (const b of req) data += b;
  const reviewer = JSON.parse(data).messages[0].content.includes(
    "Independently review",
  );
  res.setHeader("content-type", "application/json");
  res.end(
    JSON.stringify({
      choices: [
        {
          message: {
            content: reviewer
              ? '[{"Status":"pass","Evidence":"expected output"}]'
              : newCode,
          },
          finish_reason: "stop",
        },
      ],
    }),
  );
});
let backend, allowed, previewPort;
const preview = http.createServer((req, res) => res.end("fixture-preview"));
const proxy = http.createServer((req, res) => {
  const r = http.request(
    backend + req.url,
    {
      method: req.method,
      headers: { ...req.headers, host: new URL(backend).host },
    },
    (reply) => {
      res.writeHead(reply.statusCode, reply.headers);
      reply.pipe(res);
    },
  );
  r.on("error", () => res.end());
  req.pipe(r);
});
proxy.on("upgrade", (req, socket, head) => {
  const u = new URL(backend);
  const peer = net.connect(+u.port, "127.0.0.1", () => {
    const headers = { ...req.headers, host: u.host, origin: u.origin };
    peer.write(
      "GET /terminal HTTP/1.1\r\n" +
        Object.entries(headers)
          .map(([k, v]) => k + ": " + v)
          .join("\r\n") +
        "\r\n\r\n",
    );
    peer.write(head);
    socket.pipe(peer).pipe(socket);
  });
  peer.on("error", () => socket.destroy());
  socket.on("error", () => peer.destroy());
  socket.on("close", () => peer.destroy());
});
const server = new Server({ hostKeys: [key.private] }, (client) => {
  clients.push(client);
  client
    .on("error", () => {})
    .on("authentication", (ctx) =>
      ctx.method === "none" ? ctx.accept() : ctx.reject(),
    )
    .on("ready", () => {
      client.on("tcpip", (accept, reject, info) => {
        if (
          ![allowed, previewPort].includes(info.destPort) ||
          info.destIP !== "127.0.0.1"
        )
          return reject();
        const channel = accept(),
          sock = net.connect(
            info.destPort === previewPort
              ? preview.address().port
              : proxy.address().port,
            "127.0.0.1",
          );
        channel.pipe(sock).pipe(channel);
        channel.on("close", () => sock.destroy());
      });
      client.on("session", (accept) => {
        const session = accept();
        session.on("exec", async (yes, no, info) => {
          const match = info.command.match(/'-port' '(\d+)'/);
          if (!match || !info.command.endsWith("'/demo'")) return no();
          const channel = yes();
          allowed = Number(match[1]);
          const child = launch([
            "-gui",
            "-tunnel",
            "-workspace",
            "demo",
            ...(info.command.includes("'-lab-preview'")
              ? ["-lab-preview", String(preview.address().port)]
              : []),
            ...(info.command.includes("'-tools'") ? ["-tools"] : []),
            ...(info.command.includes("'-readonly'") ? ["-readonly"] : []),
            project,
          ]);
          const [addr, token] = (await first(child)).split("/#");
          backend = addr;
          channel.write("http://127.0.0.1:" + allowed + "/#" + token + "\n");
          channel.on("close", () => child.stdin.end());
        });
        session.on("sftp", (yes) => {
          const s = yes(),
            h = Buffer.from("1");
          s.on("end", () => {
            s.exit(0);
            s.end();
          });
          s.on("REALPATH", (id) =>
            s.name(id, [{ filename: "/demo", longname: "/demo", attrs: {} }]),
          );
          s.on("LSTAT", (id) => s.attrs(id, { mode: 0o100644, size: 3 }));
          s.on("STAT", (id) => s.attrs(id, { mode: 0o100644, size: 3 }));
          s.on("OPEN", (id) => s.handle(id, h));
          s.on("FSTAT", (id) => s.attrs(id, { mode: 0o100644, size: 3 }));
          s.on("READ", (id, _, at) =>
            at ? s.status(id, 1) : s.data(id, Buffer.from("abc")),
          );
          s.on("CLOSE", (id) => s.status(id, 0));
        });
      });
    });
});
async function run() {
  const tmp = net.createServer();
  tmp.listen(0, "127.0.0.1");
  await once(tmp, "listening");
  previewPort = tmp.address().port;
  tmp.close();
  await once(tmp, "close");
  preview.listen(0, "127.0.0.1");
  await once(preview, "listening");
  model.listen(0, "127.0.0.1");
  await once(model, "listening");
  env.KIKI_MODEL = "mock";
  env.KIKI_URL = "http://127.0.0.1:" + model.address().port;
  proxy.listen(0, "127.0.0.1");
  await once(proxy, "listening");
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  const port = server.address().port;
  fs.writeFileSync(
    dir + "/hosts",
    "[127.0.0.1]:" + port + " " + key.public + "\n",
  );
  fs.writeFileSync(
    cfg,
    "Host fixture\n HostName 127.0.0.1\n Port " +
      port +
      '\n UserKnownHostsFile "' +
      dir.replaceAll("\\", "/") +
      '/hosts"\n',
  );
  const local = await first(launch(["-gui", "-tools", sample]));
  for (const writable of [false, true]) {
    const opts = {
      Choice: "demo",
      Text: "fixture",
      Path: "/demo",
      ID: 1,
      Confirmed: true,
      Override: writable,
      Lang: "tools",
      Line: writable ? previewPort : 0,
    };
    await api(local, "register", opts);
    await api(local, "connect", opts);
    const profiles = await api(local, "profiles");
    const url = profiles.Links.demo.URL;
    const state = await api(url, "state");
    assert.equal(state.ReadOnly, !writable);
    const edit = () =>
      api(url, "edit", {
        Version: 0,
        Changes: [{ Path: "sample.js", Base: oldCode, Text: newCode }],
      });
    if (!writable) await assert.rejects(edit);
    else {
      const result = await fetch("http://127.0.0.1:" + previewPort + "/", {
        headers: { Connection: "close" },
      });
      assert.equal(await result.text(), "fixture-preview");
      console.log("forwarded preview PASS");
      if (process.env.KIKI_INTEGRATION) {
        const request = {
          Lang: "go",
          Path: "main.go",
          Text: goFile,
          Line: 4,
          Column: 24,
        };
        assert.equal(
          (await api(url, "lsp", { ...request, Choice: "definition" })).Path,
          "main.go",
        );
        assert.ok(
          (
            await api(url, "lsp", {
              ...request,
              Choice: "completion",
              Text: goFile.replace("greet())", "gre)"),
            })
          ).Items.length > 0,
        );
        console.log("remote gopls PASS");
      }
      const candidate = await api(url, "ask", {
        Text: "update",
        Version: 0,
        Paths: ["sample.js"],
      });
      const verdict = await api(url, "audit", {
        Choice: candidate.Candidate,
        Version: candidate.Version,
        Confirmed: true,
        Text: "update",
      });
      assert.equal(verdict.Audit.Checks[0].Status, "pass");
      assert.equal(fs.readFileSync(sample, "utf8"), oldCode);
      const chosen = await api(url, "decide", {
        ID: candidate.Review[0].Blocks[0].ID,
        Choice: "keep",
        Version: candidate.Version,
      });
      const final = await api(url, "final", { Version: chosen.Version });
      fs.writeFileSync(sample, "//external");
      await assert.rejects(api(url, "approve", { Version: final.Version }));
      assert.equal(fs.readFileSync(sample, "utf8"), "//external");
      fs.writeFileSync(sample, oldCode);
      const saved = await api(url, "approve", { Version: final.Version });
      assert.equal(fs.readFileSync(sample, "utf8"), newCode);
      const job = {
        Version: saved.Version,
        Environment: "local",
        Confirmed: true,
        Path: "sample.js",
        Lang: "js",
      };
      assert.equal((await api(url, "build", job)).OK, true);
      assert.match((await api(url, "run", job)).Log, /updated/);
      await api(local, "disconnect", opts);
      await api(local, "connect", opts);
      const reopened = (await api(local, "profiles")).Links.demo.URL;
      assert.equal(
        (await api(reopened, "read", { Path: "sample.js" })).Base,
        newCode,
      );
      console.log(
        "generation, independent review, external conflict, remote build, run, reopen PASS",
      );
    }
    await api(local, "disconnect", opts);
    console.log("SSH tunnel", writable ? "approved save" : "read only", "PASS");
  }
  const download = launch(["-remote", "demo", "-download", "build/artifact"]);
  download.stdout.on("data", (x) => console.log(x.toString().slice(0, 180)));
  await once(download, "exit");
  assert.equal(fs.readFileSync(dir + "/artifact", "utf8"), "abc");
  console.log("SFTP download PASS");
  await require("./portal.fixture.cjs")({
    dir,
    launch,
    first,
    api,
    env,
    previewPort,
    project,
  });
}
const timer = setTimeout(() => {
  console.error("timeout");
  finish(1);
}, 85000);
function finish(code) {
  preview.close();
  model.close();
  clearTimeout(timer);
  for (const c of clients) c.end();
  for (const p of procs) p.kill();
  server.close();
  proxy.close();
  process.exit(code);
}
run()
  .then(() => finish(0))
  .catch((e) => {
    console.error(e.message.split("http://")[0].slice(0, 150));
    finish(1);
  });
