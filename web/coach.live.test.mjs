// Explicit opt-in only. Sends fixed examples to a local model, runs only in WSL bwrap.
import { spawn } from "node:child_process";
import { once } from "node:events";
import { createInterface } from "node:readline";
import assert from "node:assert/strict";

if (
  process.env.KIKI_COACH_LIVE !== "1" ||
  !process.env.KIKI_WSL ||
  new URL(process.env.KIKI_URL).hostname !== "127.0.0.1"
)
  throw Error("Set KIKI_COACH_LIVE=1, KIKI_WSL and a loopback KIKI_URL");
const proc = spawn(
  process.env.KIKI_TEST_EXE || ".cache/kiki-check.exe",
  ["-playground", "-tools"],
  { windowsHide: true },
);
try {
  const [url] = await once(createInterface({ input: proc.stdout }), "line");
  const { origin, hash } = new URL(url);
  async function request(body) {
    const res = await fetch(origin + "/api", {
      method: "POST",
      headers: { "X-Kiki": hash.slice(1) },
      body: JSON.stringify(body),
    });
    if (!res.ok) throw Error(await res.text());
    if (body.Action !== "play") return res.json();
    const end = JSON.parse((await res.text()).trim().split("\n").at(-1));
    if (!end.State?.OK) throw Error(end.Error || "sandbox execution failed");
    return end.State.Log.replaceAll("\r\n", "\n");
  }
  const { Version } = await request({ Action: "state" });
  const stars = [
    "py",
    "for i in range(1, 6):\n    print('*' * i)",
    "별을 여섯 줄 출력하려면 무엇을 확인해야 하나요?",
    "*\n**\n***\n****\n*****\n******\n",
  ];
  const cases = [
    stars,
    stars,
    stars,
    [
      "py",
      "print(sum(range(1, 10)))",
      "1부터 10까지 모두 더한 값을 출력하도록 수정해줘.",
      "55\n",
    ],
    [
      "js",
      "console.log([1,2,3,4,5,6].filter(x => x % 2 === 0).join(','))",
      "홀수만 출력하려면 어떻게 바꿀까요?",
      "1,3,5\n",
    ],
  ];
  let passed = 0;
  for (const [Lang, Text, Choice, expected] of cases) {
    try {
      const common = { Lang, Version, Confirmed: true };
      const answer = await request({
        ...common,
        Action: "coach",
        Mode: "suggest",
        Text,
        Choice,
      });
      assert.notEqual(answer.trim(), Text.trim(), "unchanged");
      const actual = await request({
        ...common,
        Action: "play",
        Text: answer,
        Environment: "wsl",
      });
      assert.equal(actual, expected);
      console.log("PASS", Lang, JSON.stringify(actual));
      passed++;
    } catch (e) {
      console.error("FAIL", Lang, e.message.slice(0, 140));
    }
  }
  console.log(passed + "/" + cases.length);
  assert.equal(passed, cases.length);
} finally {
  proc.kill();
}
