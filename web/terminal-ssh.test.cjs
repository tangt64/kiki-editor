const { Server, utils } = require("../.cache/ssh-test/node_modules/ssh2");
const { spawn } = require("node:child_process");
const fs = require("node:fs");
const key = utils.generateKeyPairSync("ed25519");
const server = new Server({ hostKeys: [key.private] }, (client) => {
  client
    .on("error", () => {})
    .on("authentication", (ctx) =>
      ctx.method === "none" ? ctx.accept() : ctx.reject(),
    )
    .on("ready", () => {
      client.on("session", (accept) => {
        const session = accept();
        session
          .on("pty", (yes) => yes())
          .on("shell", (yes) => {
            const channel = yes();
            channel.write("PTY_CONNECTED\r\n");
            channel.on("data", () => channel.write("FIXTURE_REPLY\r\n"));
          });
      });
    });
});
server.listen(0, "127.0.0.1", () => {
  const port = server.address().port;
  fs.writeFileSync(
    __dirname + "/../.cache/ssh-test/hosts",
    "[127.0.0.1]:" + port + " " + key.public + "\n",
  );
  const go = spawn(
    "go",
    ["test", "-run", "TestLoopbackTerminal", "-v", "-count=1", "."],
    {
      windowsHide: true,
      env: { ...process.env, KIKI_LOCAL_SSH_PORT: String(port) },
      stdio: "inherit",
    },
  );
  go.on("exit", (c) => {
    server.close();
    process.exit(c);
  });
});
