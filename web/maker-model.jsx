// Studio's data model is deliberately finite. No user expressions are evaluated.
export const panels = {
  blocks: "블록 프로그래밍",
  gui: "Go GUI",
  api: "API 설계",
  game: "게임 제작",
};
export const fields = {
  blocks: {
    op: ["동작", "set", "add", "subtract", "copy", "if", "print"],
    target: ["변수", "x", "y"],
    value: ["정수", -9999, 9999],
    repeat: ["반복", 1, 50],
  },
  gui: {
    type: ["위젯", "heading", "label", "input", "button"],
    text: ["표시 문구"],
    color: ["글자색", "color"],
    action: ["버튼 동작", "display", "clear", "count"],
  },
  api: {
    method: ["메서드", "GET", "POST", "PUT", "DELETE"],
    path: ["경로"],
    status: ["상태", 200, 599],
    kind: ["응답 방식", "message", "echo"],
    text: ["메시지"],
  },
  game: {
    type: ["도형", "gem", "wall", "trap"],
    x: ["열", 0, 9],
    y: ["행", 0, 6],
    points: ["점수", 1, 20],
  },
};
export const labels = {
  set: "값 지정",
  add: "더하기",
  subtract: "빼기",
  copy: "다른 변수 복사",
  if: "기준 이상이면 다른 변수 더하기",
  print: "출력",
  heading: "제목",
  label: "문구",
  input: "입력",
  button: "버튼",
  display: "입력 표시",
  clear: "입력 지우기",
  count: "클릭 수 표시",
  message: "JSON 메시지",
  echo: "요청 본문 반환",
  gem: "보석",
  wall: "벽",
  trap: "함정",
};
export function create(kind, i = 0) {
  return {
    blocks: { op: "add", target: "x", value: 1, repeat: 1 },
    gui: {
      type: "label",
      text: "새 문구",
      color: "#f5f6fb",
      action: "display",
    },
    api: {
      method: "GET",
      path: "/item" + (i + 1),
      status: 200,
      kind: "message",
      text: "hello",
    },
    game: {
      type: "gem",
      x: (i + 1) % 10,
      y: Math.floor((i + 1) / 10),
      points: 1,
    },
  }[kind];
}
export function initialDesign(kind) {
  const defaults = {
    blocks: [
      "별 세기",
      [{ op: "set", value: 1 }, { op: "add", repeat: 4 }, { op: "print" }],
    ],
    gui: [
      "인사 카드",
      [
        { type: "heading", text: "반가워요", color: "#ffd34e" },
        { type: "input", text: "이름" },
        { type: "button", text: "인사하기", color: "#ffd34e" },
      ],
    ],
    api: [
      "메시지 서버",
      [{ path: "/hello" }, { path: "/echo", method: "POST", kind: "echo" }],
    ],
    game: [
      "별빛 탐험",
      [
        { x: 3, y: 1 },
        { x: 7, y: 5, points: 3 },
        { x: 2, y: 3, type: "wall" },
        { x: 4, y: 4, type: "trap" },
      ],
    ],
  };
  const [title, items] = defaults[kind];
  return { title, items: items.map((x, i) => ({ ...create(kind, i), ...x })) };
}
export function validate(kind, d) {
  const str = (v) =>
    typeof v === "string" && v.length <= 160 && !/[\x00-\x1f]/.test(v);
  if (
    !d ||
    !str(d.title) ||
    !d.title.trim() ||
    !Array.isArray(d.items) ||
    d.items.length < 1 ||
    d.items.length > 32
  )
    throw Error("제목과 요소 1~32개를 입력하세요.");
  const items = d.items.map((row, i) => {
    const out = {};
    for (const [k, [label, a, b, ...rest]] of Object.entries(fields[kind])) {
      let v =
        row?.[k] ??
        (k === "repeat" && row?.repeat === undefined ? 1 : undefined) ??
        (k === "action"
          ? "display"
          : k === "points" && row?.type !== "gem"
            ? 1
            : k === "value" && ["copy", "print"].includes(row?.op)
              ? 0
              : k === "text" && row?.kind === "echo"
                ? ""
                : undefined);
      if (
        typeof a === "number" &&
        typeof v === "string" &&
        /^-?\d{1,5}$/.test(v)
      )
        v = Number(v);
      if (
        !(a === undefined
          ? str(v)
          : a === "color"
            ? /^#[a-f0-9]{6}$/i.test(v) && typeof v === "string"
            : typeof a === "number"
              ? Number.isInteger(v) && v >= a && v <= b
              : [a, b, ...rest].includes(v))
      )
        throw Error(i + 1 + "번 " + label + " 값을 확인하세요.");
      out[k] = v;
    }
    return out;
  });
  if (kind === "api") {
    if (
      items.some(
        (x) =>
          !/^\/[a-zA-Z0-9_-]+(?:\/[a-zA-Z0-9_-]+)*$/.test(x.path) ||
          [204, 205, 304].includes(x.status),
      )
    )
      throw Error(
        "경로는 /hello 형식으로, 상태는 본문을 허용하는 코드로 지정하세요.",
      );
    if (new Set(items.map((x) => x.method + x.path)).size !== items.length)
      throw Error("중복된 메서드와 경로입니다.");
  }
  if (kind === "game") {
    const cells = items.map((x) => 10 * x.y + x.x);
    if (cells.includes(0) || new Set(cells).size !== cells.length)
      throw Error("시작 칸과 도형은 겹칠 수 없습니다.");
    if (!items.some((x) => x.type === "gem"))
      throw Error("보석을 한 개 이상 놓으세요.");
    const reachable = new Set([0]);
    for (const pos of reachable)
      for (const next of [
        pos - 10,
        pos + 10,
        ...(pos % 10 ? [pos - 1] : []),
        ...(pos % 10 < 9 ? [pos + 1] : []),
      ]) {
        if (
          next >= 0 &&
          next < 70 &&
          !["wall", "trap"].includes(items[cells.indexOf(next)]?.type)
        )
          reachable.add(next);
      }
    if (items.some((x, i) => x.type === "gem" && !reachable.has(cells[i])))
      throw Error("도달할 수 없는 보석이 있습니다.");
  }
  return { title: d.title, items };
}
export function schema(kind) {
  return Object.fromEntries(
    Object.entries(fields[kind]).map(([k, [label, a, b, ...rest]]) => [
      k,
      a === undefined
        ? "string"
        : a === "color"
          ? "#RRGGBB"
          : typeof a === "number"
            ? "integer " + a + ".." + b
            : [a, b, ...rest],
    ]),
  );
}

export function compileBlocks(design, lang) {
  const py = lang === "py",
    go = lang === "go";
  const lines = go
    ? [
        "package main",
        "",
        "func main() {",
        "    x, y := 0, 0",
        "    _, _ = x, y",
      ]
    : py
      ? ["x, y = 0, 0"]
      : ["let x = 0, y = 0;"];
  const trace = [],
    vars = { x: 0, y: 0 };
  let indent = go ? 1 : 0;
  function line(s) {
    lines.push("    ".repeat(indent) + s);
    return lines.length;
  }
  design.items.forEach(({ op, target: t, value: n, repeat: r }, index) => {
    const other = t === "x" ? "y" : "x",
      condition = t + " >= " + n;
    if (r > 1) {
      line(
        py
          ? "for i in range(" + r + "):"
          : go
            ? "for i := 0; i < " + r + "; i++ {"
            : "for (let i = 0; i < " + r + "; i++) {",
      );
      indent++;
    }
    const expr = {
      set: t + " = " + n,
      add: t + " += " + n,
      subtract: t + " -= " + n,
      copy: t + " = " + other,
      if: t + " += " + other,
      print: (go ? "println" : py ? "print" : "console.log") + "(" + t + ")",
    }[op];
    let guard;
    if (op === "if") {
      guard = line(py ? "if " + condition + ":" : "if (" + condition + ") {");
      indent++;
    }
    const at = line(expr + (py || go ? "" : ";"));
    if (op === "if") {
      indent--;
      if (!py) line("}");
    }
    if (r > 1) {
      indent--;
      if (!py) line("}");
    }
    for (let i = 1; i <= r; i++) {
      const before = { ...vars };
      let output;
      if (op === "set") vars[t] = n;
      if (op === "add") vars[t] += n;
      if (op === "subtract") vars[t] -= n;
      if (op === "copy") vars[t] = vars[other];
      if (op === "print") output = vars[t];
      const skip = op === "if" && vars[t] < n;
      if (op === "if" && !skip) vars[t] += vars[other];
      if (!Number.isSafeInteger(vars[t]) || Math.abs(vars[t]) > 2147483647)
        throw Error("변수 범위를 초과했습니다.");
      trace.push({
        index,
        iteration: i,
        line: skip ? guard : at,
        before,
        after: { ...vars },
        output,
        skip,
      });
    }
  });
  if (go) lines.push("}");
  return { code: lines.join("\n") + "\n", trace };
}
const quote = JSON.stringify;
const escape = (text) =>
  text
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
export function guiCode(d) {
  const html =
    '<!doctype html><meta charset="utf-8"><style>body{display:grid;gap:14px;background:#17191d;color:white;font:17px system-ui;padding:32px}button,input{padding:12px;background:#303339;border:0;border-radius:8px;color:white}</style>' +
    d.items
      .map(({ type, text, color, action }) => {
        const tag = {
          heading: "h1",
          label: "div",
          button: "button",
          input: "input",
        }[type];
        return (
          "<" +
          tag +
          (tag === "button" ? ' data-action="' + action + '"' : "") +
          ' style="color:' +
          color +
          '"' +
          (tag === "input"
            ? ' placeholder="' + escape(text) + '">'
            : ">" + escape(text) + "</" + tag + ">")
        );
      })
      .join("\n") +
    `<output></output>
<script>
let clicks = 0;
const result = document.querySelector("output");
for (const button of document.querySelectorAll("button")) {
  button.onclick = () => {
    const fields = Array.from(document.querySelectorAll("input"));
    if (button.dataset.action === "clear") {
      fields.forEach(field => field.value = "");
      result.textContent = "";
    } else if (button.dataset.action === "count") {
      result.textContent = ++clicks;
    } else {
      result.textContent = [button.textContent, ...fields.map(field => field.value)].join(" · ");
    }
  };
}
</script>`;
  return (
    '// Windows · go get github.com/jchv/go-webview2@v0.0.0-20260205173254-56598839c808\npackage main\n\nimport webview "github.com/jchv/go-webview2"\n\nfunc main() {\n    w := webview.NewWithOptions(webview.WebViewOptions{AutoFocus:true, WindowOptions:webview.WindowOptions{Title:' +
    quote(d.title) +
    ", Width:800, Height:600}})\n    defer w.Destroy()\n    w.SetHtml(" +
    html
      .split("\n")
      .map((line) => quote(line + "\n"))
      .join(" +\n        ") +
    ")\n    w.Run()\n}\n"
  );
}
export function apiCode(d) {
  return (
    'package main\n\nimport (\n    "encoding/json"\n' +
    (d.items.some((x) => x.kind === "echo") ? '    "io"\n' : "") +
    '    "net/http"\n    "log"\n    "time"\n)\n\nfunc handler(w http.ResponseWriter,r *http.Request) {\n    w.Header().Set("Content-Type","application/json")\n    var data any\n    switch r.Method+" "+r.URL.Path {\n' +
    d.items
      .map(
        (x) =>
          "    case " +
          quote(x.method + " " + x.path) +
          ":\n" +
          (x.kind === "echo"
            ? '        body,err:=io.ReadAll(http.MaxBytesReader(w,r.Body,65536)); if err!=nil||json.Unmarshal(body,&data)!=nil {w.WriteHeader(400); data="Invalid JSON"; break}\n'
            : '        data=map[string]string{"message":' +
              quote(x.text) +
              "}\n") +
          "        w.WriteHeader(" +
          x.status +
          ")",
      )
      .join("\n") +
    '\n    default:\n        w.WriteHeader(404); data="Not found"\n    }\n    json.NewEncoder(w).Encode(data)\n}\n\nfunc main() {\n    srv:=http.Server{Addr:"127.0.0.1:8080",Handler:http.HandlerFunc(handler),ReadHeaderTimeout:5*time.Second}\n    log.Fatal(srv.ListenAndServe())\n}\n'
  );
}
// Preview movement follows the same rules as the standalone HTML game.
export function advance(state, dir) {
  if (state.end || !["left", "right", "up", "down"].includes(dir)) return state;
  const x = state.x + Number(dir === "right") - Number(dir === "left"),
    y = state.y + Number(dir === "down") - Number(dir === "up");
  const cell = state.items.find((item) => item.x === x && item.y === y);
  if (x < 0 || x > 9 || y < 0 || y > 6 || cell?.type === "wall") return state;
  const items = state.items.filter(
    (item) => item !== cell || item.type !== "gem",
  );
  return {
    x,
    y,
    items,
    score: state.score + (cell?.type === "gem" ? cell.points : 0),
    end:
      cell?.type === "trap"
        ? "함정에 빠졌어요"
        : items.some((item) => item.type === "gem")
          ? ""
          : "모두 모았어요!",
  };
}
export function gameCode(d) {
  const title = escape(d.title);
  const initial = JSON.stringify(
    { x: 0, y: 0, score: 0, items: d.items },
    null,
    2,
  );
  return `<!doctype html>
<html lang="ko">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>${title}</title>
<style>
body { text-align:center; background:#17191d; color:#ffd34e; font:20px system-ui }
main { display:grid; grid-template-columns:repeat(10,1fr); max-width:600px; margin:auto }
span { display:grid; place-items:center; aspect-ratio:1; border:1px solid #303339 }
button { padding:12px }
</style>
<h2>${title}</h2>
<main></main>
<p></p>
<button>다시 시작</button>
<script>
const initial = ${initial};
let game = initial;

function step(state, direction) {
  if (state.end) return state;
  const x = state.x + (direction === "right") - (direction === "left");
  const y = state.y + (direction === "down") - (direction === "up");
  const cell = state.items.find(item => item.x === x && item.y === y);
  if (x < 0 || x > 9 || y < 0 || y > 6 || cell?.type === "wall") return state;
  const items = state.items.filter(item => item !== cell || item.type !== "gem");
  const score = state.score + (cell?.type === "gem" ? cell.points : 0);
  const end = cell?.type === "trap" ? "함정에 빠졌어요"
    : items.some(item => item.type === "gem") ? "" : "모두 모았어요!";
  return { x, y, items, score, end };
}

function draw() {
  document.querySelector("p").textContent =
    "방향키로 이동 · " + game.score + "점 " + (game.end || "");
  const cells = Array.from({length:70}, (_, i) => {
    const el = document.createElement("span");
    const tile = game.items.find(o => o.x + 10 * o.y === i);
    const icons = {wall:"▧", gem:"◆", trap:"▲"};
    el.textContent = i === game.x + game.y * 10 ? "●" : icons[tile?.type] || "";
    return el;
  });
  document.querySelector("main").replaceChildren(...cells);
}

window.onkeydown = event => {
  if (!event.key.startsWith("Arrow")) return;
  event.preventDefault();
  game = step(game, event.key.slice(5).toLowerCase());
  draw();
};
document.querySelector("button").onclick = () => { game = initial; draw(); };
draw();
</script>
</html>
`;
}
export function compile(kind, d, lang) {
  const clean = validate(kind, d);
  if (kind === "blocks") return compileBlocks(clean, lang);
  return { code: { gui: guiCode, api: apiCode, game: gameCode }[kind](clean) };
}
