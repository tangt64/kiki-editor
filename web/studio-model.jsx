// The canvas stores data, never executable expressions.
export const tools = {
  layout: {
    title: "제목",
    p: "본문",
    button: "버튼",
    input: "입력",
    badge: "배지",
    line: "구분선",
    image: "그림",
  },
  vector: {
    rect: "사각형",
    ellipse: "타원",
    triangle: "삼각형",
    line: "직선",
    arrow: "화살표",
    label: "텍스트",
    pen: "자유선",
  },
  flow: {
    add: "값 더하기",
    branch: "조건 분기",
    print: "문장 출력",
    value: "값 출력",
  },
};
const paint = ["#ffd34e", "#86dbb3", "#94acf8", "#ff999b"];
export function item(mode, type, i) {
  if (mode === "layout")
    return {
      type,
      text:
        {
          title: "나의 첫 화면",
          p: "직접 만들고, 고치고, 실행해 보세요.",
          button: "시작하기",
          input: "이름을 입력하세요",
          badge: "KIKI STUDIO",
          image: "이미지",
        }[type] || "",
      fg: ["badge", "button", "input"].includes(type) ? "#181b20" : "#f2f4fa",
      bg: type === "input" ? "#ffffff" : "#ffd34e",
      font: type === "title" ? 32 : type === "badge" ? 12 : 16,
      radius: 10,
      pad: type === "badge" ? 6 : 12,
    };
  if (mode === "vector")
    return {
      type,
      x: 50 + (i % 6) * 42,
      y: 42 + (i % 5) * 38,
      w: 150,
      h: 96,
      color: paint[i % 4],
      stroke: 4,
      radius: 12,
      text: "KIKI",
      font: 32,
    };
  return {
    type,
    n: type === "branch" ? 18 : 1,
    op: ">=",
    text: type === "branch" ? "성인" : "안녕하세요",
    no: "미성년",
    yesDelta: 0,
    noDelta: 0,
  };
}
export function initial(mode) {
  const types = {
    layout: ["badge", "title", "p", "button"],
    vector: ["ellipse", "triangle", "triangle"],
    flow: ["branch"],
  }[mode];
  const items = types.map((t, i) => item(mode, t, i));
  if (mode === "vector") {
    Object.assign(items[0], { x: 340, y: 56, w: 140, h: 140 });
    Object.assign(items[1], {
      x: 126,
      y: 134,
      w: 208,
      h: 156,
      radius: 32,
      color: "#86dbb3",
    });
    Object.assign(items[2], { x: 225, y: 94, w: 222, h: 196 });
  }
  return {
    items,
    layout: "column",
    pad: 32,
    gap: 18,
    bg: "#242832",
    radius: 18,
    number: 20,
  };
}
function escape(text) {
  return text
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}
export function boxStyle(m) {
  return {
    display: m.layout === "grid" ? "grid" : "flex",
    ...(m.layout === "grid"
      ? {
          gridTemplateColumns: "repeat(2, minmax(0, 1fr))",
          justifyItems: "start",
          alignItems: "start",
        }
      : {
          flexDirection: m.layout,
          flexWrap: "wrap",
          alignItems: "flex-start",
        }),
    gap: m.gap + "px",
    padding: m.pad + "px",
    background: m.bg,
    borderRadius: m.radius + "px",
    fontFamily: "system-ui, sans-serif",
    lineHeight: "1.5",
    overflowWrap: "anywhere",
  };
}
export function fieldStyle(it) {
  const box = ["button", "badge", "input"].includes(it.type);
  return {
    boxSizing: "border-box",
    maxWidth: "100%",
    margin: "0",
    color: it.fg,
    fontSize: it.font + "px",
    fontFamily: "inherit",
    lineHeight: "inherit",
    ...(box
      ? {
          border: "0",
          padding: it.pad + "px",
          background: it.bg,
          borderRadius: it.radius + "px",
        }
      : {}),
    ...(it.type === "line"
      ? { border: "0", height: "1px", width: "100%", background: it.fg }
      : {}),
  };
}
export const tags = {
  title: "h2",
  p: "p",
  button: "button",
  badge: "span",
  input: "input",
  line: "hr",
  image: "img",
};
const css = (obj) =>
  Object.entries(obj)
    .map(
      ([k, v]) => k.replace(/[A-Z]/g, (l) => "-" + l.toLowerCase()) + ": " + v,
    )
    .join("; ");
export function layoutCode(m) {
  const parts = m.items.map((it) => {
    const tag = tags[it.type],
      t = escape(it.text);
    const start = "  <" + tag + ' style="' + css(fieldStyle(it)) + '"';
    if (tag === "img")
      return start + ' src="' + (it.src || "image.png") + '" alt="' + t + '">';
    if (tag === "hr") return start + ">";
    if (tag === "input")
      return start + ' placeholder="' + t + '" aria-label="' + t + '">';
    return (
      start +
      (tag === "button" ? ' type="button"' : "") +
      ">" +
      t +
      "</" +
      tag +
      ">"
    );
  });
  return [
    '<section style="' + css(boxStyle(m)) + '">',
    ...parts,
    "</section>",
  ].join("\n");
}
export function shape(it) {
  const { type, x, y, w, h, color, stroke } = it;
  switch (type) {
    case "pen":
      return [
        "polyline",
        {
          points: it.points
            .map(
              ([a, b]) => Math.round(x + a * w) + "," + Math.round(y + b * h),
            )
            .join(" "),
          fill: "none",
          stroke: color,
          strokeWidth: stroke,
          strokeLinejoin: "round",
          strokeLinecap: "round",
        },
      ];
    case "rect":
      return [
        "rect",
        { x, y, width: w, height: h, rx: it.radius, fill: color },
      ];
    case "ellipse":
      return [
        "ellipse",
        { cx: x + w / 2, cy: y + h / 2, rx: w / 2, ry: h / 2, fill: color },
      ];
    case "triangle":
      return [
        "polygon",
        {
          points: [x + w / 2, y, x + w, y + h, x, y + h].join(" "),
          fill: color,
        },
      ];
    case "label":
      return [
        "text",
        { x, y: y + it.font, fill: color, fontSize: it.font },
        it.text,
      ];
    default: {
      const end = x + w,
        bottom = y + h,
        a = Math.atan2(h, w),
        head = Math.min(24, Math.hypot(w, h) / 2);
      const wing = (k) =>
        [
          end - Math.round(head * Math.cos(a + k)),
          bottom - Math.round(head * Math.sin(a + k)),
        ].join(" ");
      return [
        "path",
        {
          d:
            "M " +
            x +
            " " +
            y +
            " L " +
            end +
            " " +
            bottom +
            (type === "arrow"
              ? " M " +
                wing(0.5) +
                " L " +
                end +
                " " +
                bottom +
                " " +
                wing(-0.5)
              : ""),
          stroke: color,
          strokeWidth: stroke,
          strokeLinecap: "round",
          fill: "none",
        },
      ];
    }
  }
}
export function vectorCode(m) {
  return [
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 360" width="600" height="360">',
    ...m.items.map((it) => {
      const [tag, attrs, text] = shape(it);
      return (
        "  <" +
        tag +
        " " +
        Object.entries(attrs)
          .map(
            ([k, v]) =>
              k.replace(/[A-Z]/g, (l) => "-" + l.toLowerCase()) +
              '="' +
              v +
              '"',
          )
          .join(" ") +
        (text == null ? "/>" : ">" + escape(text) + "</text>")
      );
    }),
    "</svg>",
  ].join("\n");
}
const compare = {
  "==": (a, b) => a === b,
  "!=": (a, b) => a !== b,
  "<": (a, b) => a < b,
  ">": (a, b) => a > b,
  "<=": (a, b) => a <= b,
  ">=": (a, b) => a >= b,
};
export const ops = Object.keys(compare);
export function trace(m) {
  let value = m.number;
  return m.items.map((it) => {
    if (it.type === "add") value += it.n;
    if (it.type === "branch") {
      const yes = compare[it.op](value, it.n);
      value += yes ? it.yesDelta : it.noDelta;
      return { value, yes, out: yes ? it.text : it.no };
    }
    return {
      value,
      out:
        it.type === "value"
          ? String(value)
          : it.type === "print"
            ? it.text
            : null,
    };
  });
}
export function flowCode(m, lang, standalone) {
  const py = lang === "py",
    go = lang === "go",
    tab = go ? "\t" : "    ";
  const lines = go && standalone ? ["package main", ""] : [];
  lines.push(
    go
      ? "func " + (standalone ? "main" : "kikiFlow") + "() {"
      : py
        ? "def kiki_flow():"
        : "function kikiFlow() {",
  );
  const write = (s, indent = 1) =>
    lines.push(tab.repeat(indent) + s + (!go && !py ? ";" : ""));
  const print = (s, depth) =>
    write(
      (py ? "print" : go ? "println" : "console.log") + "(" + s + ")",
      depth,
    );
  write((go ? "value := " : py ? "value = " : "let value = ") + m.number);
  if (go && !m.items.some((i) => ["branch", "value", "add"].includes(i.type)))
    write("_ = value");
  for (const it of m.items) {
    if (it.type === "branch") {
      const op =
        !py && !go && ["==", "!="].includes(it.op) ? it.op + "=" : it.op;
      const expr = "value " + op + " " + it.n;
      lines.push(
        tab + "if " + (py ? expr + ":" : go ? expr + " {" : "(" + expr + ") {"),
      );
      print(JSON.stringify(it.text), 2);
      if (it.yesDelta) write("value += " + it.yesDelta, 2);
      lines.push(tab + (py ? "else:" : "} else {"));
      print(JSON.stringify(it.no), 2);
      if (it.noDelta) write("value += " + it.noDelta, 2);
      if (!py) lines.push(tab + "}");
    } else if (it.type === "add") write("value += " + it.n);
    else print(it.type === "value" ? "value" : JSON.stringify(it.text));
  }
  if (!py) lines.push("}");
  if (standalone && !go) lines.push("", py ? "kiki_flow()" : "kikiFlow();");
  return lines.join("\n");
}
export function insert(source, code, mode, lang, last) {
  if (
    last &&
    source.includes(last) &&
    source.indexOf(last) === source.lastIndexOf(last)
  ) {
    const at = source.indexOf(last);
    return source.slice(0, at) + code + source.slice(at + last.length);
  }
  if (!source.trim()) return code + "\n";
  const closer =
    mode === "flow"
      ? null
      : lang === "svg"
        ? /<\/svg\s*>\s*$/i
        : /<\/body\s*>/i;
  const match = closer && source.match(closer);
  let at = match ? match.index : source.length;
  if (!match && lang === "html") at = source.search(/<\/html\s*>/i);
  if (at < 0) at = source.length;
  return (
    source.slice(0, at) +
    (source.slice(0, at).endsWith("\n") ? "" : "\n") +
    code +
    "\n" +
    source.slice(at)
  );
}
