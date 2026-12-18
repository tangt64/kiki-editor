import { writeDraft } from "./local-session";
import { LibraryButton } from "./library";
import { Maker } from "./maker";
import React, { useEffect, useRef, useState } from "react";
import {
  PanelsTopLeft,
  Shapes,
  Workflow,
  X,
  Undo2,
  Redo2,
  Trash2,
  ArrowUp,
  ArrowDown,
  Copy,
  Plus,
  Download,
  Check,
  Image as Picture,
} from "lucide-react";
import {
  tools,
  item,
  initial,
  boxStyle,
  fieldStyle,
  tags,
  shape,
  layoutCode,
  vectorCode,
  flowCode,
  trace,
  ops,
  insert,
} from "./studio-model";

const modes = {
  layout: ["화면 조립", PanelsTopLeft],
  vector: ["SVG 도형", Shapes],
  flow: ["순서도", Workflow],
};
const languages = { go: "Go", py: "Python", js: "JavaScript" };
const ext = (p) => p.split(".").pop().toLowerCase().replace(/^htm$/, "html");
const bound = (n, min, max) => Math.max(min, Math.min(max, Math.round(n)));
const keyFor = (mode, path) => JSON.stringify([mode, path]);
function Toggle({ label, action, disabled, children }) {
  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      disabled={disabled}
      onClick={action}
    >
      {children}
    </button>
  );
}
function Field({ label, value, on, min = 0, max = 999, choices, color }) {
  return (
    <label>
      <span>{label}</span>
      {choices ? (
        <select
          aria-label={label}
          value={value}
          onChange={(e) => on(e.target.value)}
        >
          {Object.entries(choices).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </select>
      ) : (
        <input
          type={color ? "color" : typeof value === "number" ? "number" : "text"}
          aria-label={label}
          maxLength={240}
          min={min}
          max={max}
          value={value}
          onChange={(e) =>
            on(
              typeof value === "number"
                ? bound(+e.target.value, min, max)
                : e.target.value,
            )
          }
        />
      )}
    </label>
  );
}
function Flow({ m, select, index, drag, drop }) {
  const results = trace(m);
  return (
    <div className="flowBoard">
      <b>시작 · value = {m.number}</b>
      {m.items.map((it, i) => {
        const r = results[i];
        return (
          <div
            key={i}
            className="flowStep"
            draggable
            onDragStart={(e) => drag(e, i)}
            onDrop={(e) => drop(e, i)}
          >
            <span>↓</span>
            <button aria-pressed={index === i} onClick={() => select(i)}>
              {it.type === "branch" ? (
                <>
                  ◇ value {it.op} {it.n}
                </>
              ) : it.type === "add" ? (
                "value += " + it.n
              ) : it.type === "print" ? (
                "출력 · " + it.text
              ) : (
                "value 출력"
              )}
            </button>
            {it.type === "branch" && (
              <div className="branches">
                {[true, false].map((yes) => (
                  <button
                    key={String(yes)}
                    onClick={() => select(i)}
                    className={yes === r.yes ? "taken" : ""}
                  >
                    <small>
                      {yes ? "참" : "거짓"} {yes === r.yes ? "✓" : ""}
                    </small>
                    {yes ? it.text : it.no}
                    {(yes ? it.yesDelta : it.noDelta) !== 0 && (
                      <small>value += {yes ? it.yesDelta : it.noDelta}</small>
                    )}
                  </button>
                ))}
              </div>
            )}
          </div>
        );
      })}
      <span>↓</span>
      <b>종료 · value = {results.at(-1)?.value ?? m.number}</b>
      <div className="trace">
        <small>예상 출력 · 순서도 시뮬레이션</small>
        <pre>
          {results
            .filter((r) => r.out != null)
            .map((r) => r.out)
            .join("\n") || "출력 없음"}
        </pre>
      </div>
    </div>
  );
}
function Vector({ m, select, index, modify, begin, pen, finish }) {
  const [line, draw] = useState([]);
  const gesture = useRef();
  const point = (e) => {
    const pt = new DOMPoint(e.clientX, e.clientY).matrixTransform(
      e.currentTarget.getScreenCTM().inverse(),
    );
    return { x: pt.x, y: pt.y };
  };
  function down(e) {
    if (pen) {
      e.preventDefault();
      e.currentTarget.setPointerCapture(e.pointerId);
      draw([point(e)]);
      return;
    }
    const id = e.target.closest("[data-shape]")?.dataset.shape;
    if (id == null) return;
    e.preventDefault();
    e.currentTarget.setPointerCapture(e.pointerId);
    select(+id);
    gesture.current = {
      ...point(e),
      resize: e.target.hasAttribute("data-handle"),
      id: +id,
      start: m.items[id],
      saved: false,
    };
  }
  function move(e) {
    if (pen && e.currentTarget.hasPointerCapture(e.pointerId)) {
      const p = point(e);
      draw((old) => (old.length < 512 ? [...old, p] : old));
      return;
    }
    const g = gesture.current;
    if (!g || !e.currentTarget.hasPointerCapture(e.pointerId)) return;
    const p = point(e),
      dx = p.x - g.x,
      dy = p.y - g.y,
      s = g.start;
    if (!g.saved) {
      begin();
      g.saved = true;
    }
    modify(
      g.id,
      g.resize
        ? { w: bound(s.w + dx, 8, 600 - s.x), h: bound(s.h + dy, 8, 360 - s.y) }
        : {
            x: bound(s.x + dx, 0, 600 - s.w),
            y: bound(s.y + dy, 0, 360 - s.h),
          },
      true,
    );
  }
  return (
    <svg
      className="vectorBoard"
      viewBox="0 0 600 360"
      aria-label="도형 캔버스"
      style={{ cursor: pen ? "crosshair" : undefined }}
      onPointerUp={() => {
        if (!pen) return;
        draw([]);
        if (line.length < 2) return;
        const xs = line.map((p) => bound(p.x, 0, 600)),
          ys = line.map((p) => bound(p.y, 0, 360));
        const x = Math.min(592, ...xs),
          y = Math.min(352, ...ys),
          w = Math.max(8, Math.max(...xs) - x),
          h = Math.max(8, Math.max(...ys) - y);
        finish({
          x,
          y,
          w,
          h,
          points: xs.map((v, i) => [(v - x) / w, (ys[i] - y) / h]),
        });
      }}
      onPointerCancel={() => draw([])}
      onPointerDown={down}
      onPointerMove={move}
      onLostPointerCapture={() => (gesture.current = null)}
    >
      {m.items.map((it, i) => {
        const [tag, attr, text] = shape(it);
        return (
          <g
            key={i}
            data-shape={i}
            style={{ cursor: "move", pointerEvents: pen ? "none" : undefined }}
          >
            {React.createElement(tag, attr, text)}
            {index === i && (
              <>
                <rect
                  x={it.x}
                  y={it.y}
                  width={it.w}
                  height={it.h}
                  stroke="#131519"
                  strokeDasharray="4 3"
                  fill="transparent"
                />
                {it.type !== "label" && (
                  <rect
                    data-handle=""
                    x={it.x + it.w - 6}
                    y={it.y + it.h - 6}
                    width={12}
                    height={12}
                    stroke="#131519"
                    fill="white"
                    style={{ cursor: "nwse-resize" }}
                  />
                )}
              </>
            )}
          </g>
        );
      })}
      {pen && (
        <polyline
          fill="none"
          stroke="#303339"
          strokeWidth="4"
          points={line.map((p) => p.x + "," + p.y).join(" ")}
        />
      )}
    </svg>
  );
}
export function Studio({
  restore,
  state,
  dirty,
  file,
  doc,
  files,
  docs,
  call,
  book,
  close,
  apply,
  play,
  locked,
}) {
  const [status, report] = useState("");
  const generation = useRef(0);
  function saveStudio() {
    const { mode, layout, vector, flow, maker } = book;
    const id = ++generation.current;
    report("초안 보관 중");
    writeDraft("studio", { mode, layout, vector, flow, maker: maker && { ...maker } })
      .then(result => { if (id === generation.current) report(result); });
  }
  const [making, make] = useState(!!book.program);
  const shelf = disabled => <LibraryButton {...{call,book,restore,disabled}} program={making} available={!state.Remote&&!state.ReadOnly}/>;
  const box = useRef(),
    [mode, switchMode] = useState(
      book.mode ||
        (ext(file) === "svg"
          ? "vector"
          : languages[ext(file)]
            ? "flow"
            : "layout"),
    );
  const [path, target] = useState(file),
    [source, read] = useState(doc),
    [language, choose] = useState(languages[ext(file)] ? ext(file) : "go");
  const [m, set] = useState(() => book[mode] || initial(mode)),
    [index, select] = useState(0),
    [message, note] = useState(""),
    [loading, wait] = useState(false),
    [pen, drawMode] = useState(false);
  const past = useRef([]),
    future = useRef([]);
  useEffect(() => {
    box.current.showModal();
  }, []);
  useEffect(() => {
    book[mode] = m;
    book.mode = mode;
    saveStudio();
  }, [m, mode]);
  const html = mode === "layout",
    vector = mode === "vector",
    flow = mode === "flow",
    it = m.items[index];
  const kind = ext(path),
    plain = ["txt", "md"].includes(kind);
  const lang = flow
    ? languages[kind]
      ? kind
      : language
    : vector && kind !== "html"
      ? "svg"
      : "html";
  const compatible =
    plain ||
    (flow ? !!languages[kind] : kind === "html" || (vector && kind === "svg"));
  const k = keyFor(mode, path),
    prior = book.blocks.get(k);
  const same =
    prior &&
    source.text.includes(prior.code) &&
    source.text.indexOf(prior.code) === source.text.lastIndexOf(prior.code);
  const standalone = same ? prior.standalone : !source.text.trim() || plain;
  const code = flow
    ? flowCode(m, lang, standalone)
    : vector
      ? vectorCode(m)
      : layoutCode(m);
  const next = insert(source.text, code, mode, lang, same ? prior.code : null);
  const conflict =
    flow &&
    !plain &&
    !same &&
    (lang === "go"
      ? /\bfunc\s+kikiFlow\s*\(/
      : lang === "js"
        ? /\bkikiFlow\b/
        : /\bkiki_flow\b/
    ).test(source.text);
  const invalidSVG =
    kind === "svg" &&
    source.text.trim() &&
    !same &&
    !/<\/svg\s*>\s*$/i.test(source.text);
  const issue = !compatible
    ? "대상 파일을 선택하거나 소스를 내려받으세요."
    : conflict
      ? "같은 이름의 함수가 있습니다. 다른 파일을 선택하세요."
      : invalidSVG
        ? "SVG 종료 태그를 확인하세요."
        : !m.items.length
          ? "요소를 추가하세요."
          : next === source.text
            ? "동일한 코드가 있습니다."
            : new TextEncoder().encode(next).length > 131072
              ? "128 KiB 제한을 초과합니다."
              : "";
  function begin() {
    past.current = [...past.current.slice(-49), m];
    future.current = [];
    note("");
  }
  function change(patch, skip = false) {
    if (!skip) begin();
    set({ ...m, ...patch });
  }
  function modify(i, patch, skip = false) {
    change(
      { items: m.items.map((x, j) => (i === j ? { ...x, ...patch } : x)) },
      skip,
    );
  }
  function step(from, to) {
    const x = from.current.pop();
    if (!x) return;
    to.current.push(m);
    set(x);
    select(0);
    note("");
  }
  function tab(key) {
    if (key === mode) return;
    drawMode(false);
    switchMode(key);
    past.current = [];
    future.current = [];
    select(0);
    set(book[key] || initial(key));
    note("");
  }
  async function load(p) {
    wait(true);
    note("");
    try {
      let d = docs.get(p);
      if (!d) {
        const value = await call("read", { Path: p });
        d = { ...value, text: value.Base.replace(/\r\n?/g, "\n") };
      }
      target(p);
      read(d);
    } catch (e) {
      note(e.message);
    } finally {
      wait(false);
    }
  }
  function add(type, at = m.items.length, pt) {
    if (type === "pen" && !pt?.points) {
      drawMode(!pen);
      return;
    }
    drawMode(false);
    if (m.items.length >= 60) return;
    const list = m.items.slice(),
      entry = item(mode, type, list.length);
    if (pt) Object.assign(entry, pt);
    list.splice(at, 0, entry);
    change({ items: list });
    select(at);
  }
  function move(i, to) {
    const list = m.items.slice();
    const [entry] = list.splice(i, 1);
    list.splice(to, 0, entry);
    change({ items: list });
    select(to);
  }
  function drag(e, value) {
    e.dataTransfer.setData("application/x-kiki", String(value));
  }
  function drop(e, at) {
    e.preventDefault();
    e.stopPropagation();
    const data = e.dataTransfer.getData("application/x-kiki");
    if (Object.hasOwn(tools[mode], data)) {
      let pt;
      if (vector) {
        const svg = e.currentTarget.querySelector("svg.vectorBoard");
        if (svg) {
          const pos = new DOMPoint(e.clientX, e.clientY).matrixTransform(
            svg.getScreenCTM().inverse(),
          );
          pt = { x: bound(pos.x - 75, 0, 450), y: bound(pos.y - 48, 0, 264) };
        }
      }
      add(data, at, pt);
    } else if (/^\d+$/.test(data) && +data < m.items.length)
      move(+data, Math.min(m.items.length - 1, at));
  }
  function field(label, key, options = {}, global = false) {
    const value = (global ? m : it)[key];
    return (
      <Field
        {...{ label, value, ...options }}
        on={(v) =>
          global ? change({ [key]: v }) : modify(index, { [key]: v })
        }
      />
    );
  }
  async function send(review) {
    if (locked || loading || issue) return;
    book.blocks.set(k, { code, standalone });
    apply(path, source, next, review);
  }
  function download() {
    const a = document.createElement("a");
    const url = URL.createObjectURL(
      new Blob([(flow ? flowCode(m, lang, true) : code) + "\n"], {
        type: "text/plain;charset=utf-8",
      }),
    );
    a.href = url;
    a.download = "kiki-studio." + (vector ? "svg" : lang);
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 5000);
  }
  return (
    <dialog className="studio" ref={box} onCancel={close}>
      {making ? (
        <Maker
          shelf={shelf}
          saveStudio={saveStudio}
          status={status}
          {...{
            book,
            files,
            docs,
            file,
            call,
            apply,
            play,
            state,
            dirty,
            locked,
          }}
          back={() => make(false)}
          close={close}
        />
      ) : (
        <>
          <div className="studioTop">
            <b>
              <span className="yellow">KIKI</span> Studio
            </b>
            {Object.entries(modes).map(([key, [label, I]]) => (
              <button
                key={key}
                aria-pressed={mode === key}
                onClick={() => tab(key)}
              >
                <I />
                {label}
              </button>
            ))}
            <button className="studioOpen" onClick={() => make(true)}>
              프로그램 설계
            </button>
            {shelf(loading)}
            <span className="grow" />
            <small role="status">{status}</small>
            <Toggle
              label="실행 취소"
              action={() => step(past, future)}
              disabled={!past.current.length}
            >
              <Undo2 />
            </Toggle>
            <Toggle
              label="다시 실행"
              action={() => step(future, past)}
              disabled={!future.current.length}
            >
              <Redo2 />
            </Toggle>
            <Toggle label="Studio 닫기" action={close}>
              <X />
            </Toggle>
          </div>
          <div className="studioBody">
            <div className="palette">
              <h3>{flow ? "단계" : vector ? "도형" : "구성 요소"}</h3>
              <button
                onClick={() => {
                  drawMode(false);
                  select(0);
                  change({ items: [] });
                }}
                disabled={!m.items.length}
              >
                비우기
              </button>
              {Object.entries(tools[mode]).map(([type, label]) => (
                <button
                  disabled={m.items.length >= 60}
                  key={type}
                  draggable={type !== "pen"}
                  aria-pressed={type === "pen" ? pen : undefined}
                  onDragStart={(e) => drag(e, type)}
                  onClick={() => add(type)}
                >
                  <Plus />
                  {label}
                </button>
              ))}
              <h3>
                {flow ? "실행 순서" : "레이어"} · {m.items.length}
              </h3>
              {m.items.map((x, i) => (
                <button
                  key={i}
                  aria-pressed={index === i}
                  onClick={() => select(i)}
                  draggable
                  onDragStart={(e) => drag(e, i)}
                  onDragOver={(e) => e.preventDefault()}
                  onDrop={(e) => drop(e, i)}
                >
                  {i + 1}　{tools[mode][x.type]}
                </button>
              ))}
            </div>
            <div className="studioCenter">
              <div
                className="canvas"
                onDragOver={(e) => e.preventDefault()}
                onDrop={(e) => drop(e, m.items.length)}
              >
                {html ? (
                  <div className="layoutBoard" style={boxStyle(m)}>
                    {m.items.map((x, i) => (
                      <div
                        key={i}
                        className={index === i ? "selected" : ""}
                        draggable
                        onDragStart={(e) => drag(e, i)}
                        onDrop={(e) => drop(e, i)}
                        onClick={() => select(i)}
                      >
                        {x.type === "image" && x.src ? (
                          <img src={x.src} alt={x.text} style={fieldStyle(x)} />
                        ) : x.type === "image" ? (
                          <span style={fieldStyle(x)}>
                            <Picture /> {x.text} · image.png
                          </span>
                        ) : (
                          React.createElement(
                            tags[x.type],
                            {
                              style: fieldStyle(x),
                              ...(x.type === "input"
                                ? { readOnly: true, placeholder: x.text }
                                : {}),
                            },
                            ["input", "line"].includes(x.type)
                              ? undefined
                              : x.text,
                          )
                        )}
                      </div>
                    ))}
                  </div>
                ) : vector ? (
                  <Vector
                    {...{ m, select, index, modify, begin, pen }}
                    finish={(points) =>
                      add("pen", m.items.length, {
                        ...points,
                        color: "#303339",
                      })
                    }
                  />
                ) : (
                  <Flow {...{ m, index, select, drag, drop }} />
                )}
              </div>
              <div className="codeTitle">
                <b>생성 코드</b>
                {flow ? (
                  <select
                    aria-label="생성 언어"
                    value={lang}
                    disabled={!!languages[kind]}
                    onChange={(e) => choose(e.target.value)}
                  >
                    {Object.entries(languages).map(([id, name]) => (
                      <option key={id} value={id}>
                        {name}
                      </option>
                    ))}
                  </select>
                ) : vector ? (
                  "SVG"
                ) : (
                  "HTML"
                )}
                <span className="grow" />
                <Toggle
                  label="Playground"
                  action={() =>
                    play({
                      lang: flow ? lang : vector ? "svg" : "html",
                      text: flow ? flowCode(m, lang, true) : code,
                    })
                  }
                >
                  Play
                </Toggle>
                <Toggle
                  label="코드 복사"
                  action={async () => {
                    try {
                      await navigator.clipboard.writeText(code);
                      note("복사했습니다.");
                    } catch {
                      note("코드를 선택해 직접 복사하세요.");
                    }
                  }}
                >
                  <Copy />
                </Toggle>
                <Toggle label="코드 다운로드" action={download}>
                  <Download />
                </Toggle>
              </div>
              <pre className="studioCode" tabIndex={0}>
                {code}
              </pre>
            </div>
            <div className="inspector">
              {html && (
                <>
                  <h3>레이아웃</h3>
                  {field(
                    "배치",
                    "layout",
                    {
                      choices: {
                        column: "세로",
                        row: "가로",
                        grid: "2열 그리드",
                      },
                    },
                    true,
                  )}
                  {field("배경", "bg", { color: true }, true)}
                  {field("안쪽 여백", "pad", { max: 100 }, true)}
                  {field("간격", "gap", { max: 100 }, true)}
                  {field("모서리", "radius", { max: 100 }, true)}
                </>
              )}
              {flow &&
                field("시작 값", "number", { min: -99999, max: 99999 }, true)}
              {it && (
                <>
                  <h3>{tools[mode][it.type]} 속성</h3>
                  {flow ? (
                    <>
                      {it.type === "branch" &&
                        field("비교", "op", {
                          choices: Object.fromEntries(ops.map((o) => [o, o])),
                        })}
                      {["branch", "add"].includes(it.type) &&
                        field(it.type === "add" ? "더할 값" : "비교 값", "n", {
                          min: -99999,
                          max: 99999,
                        })}
                      {it.type === "branch" && (
                        <>
                          {field("참일 때 출력", "text")}
                          {field("참일 때 더하기", "yesDelta", {
                            min: -9999,
                            max: 9999,
                          })}
                          {field("거짓일 때 출력", "no")}
                          {field("거짓일 때 더하기", "noDelta", {
                            min: -9999,
                            max: 9999,
                          })}
                        </>
                      )}
                      {it.type === "print" && field("출력 내용", "text")}
                    </>
                  ) : vector ? (
                    <>
                      {field("색상", "color", { color: true })}
                      {field("X", "x", { max: 600 - it.w })}
                      {field("Y", "y", { max: 360 - it.h })}
                      {it.type === "label" ? (
                        <>
                          {field("내용", "text")}
                          {field("글자 크기", "font", { min: 8, max: 90 })}
                        </>
                      ) : (
                        <>
                          {field("너비", "w", { min: 8, max: 600 - it.x })}
                          {field("높이", "h", { min: 8, max: 360 - it.y })}
                        </>
                      )}
                      {it.type === "rect" &&
                        field("곡률", "radius", { max: 160 })}
                      {["line", "arrow", "pen"].includes(it.type) &&
                        field("선 두께", "stroke", { min: 1, max: 40 })}
                    </>
                  ) : (
                    <>
                      {it.type !== "line" &&
                        field(
                          it.type === "image" ? "대체 텍스트" : "내용",
                          "text",
                        )}
                      {it.type === "image" ? (
                        <label>
                          그림 파일
                          <input
                            type="file"
                            accept="image/png,image/jpeg,image/webp"
                            onChange={(e) => {
                              const f = e.target.files[0];
                              if (!f) return;
                              if (
                                ![
                                  "image/png",
                                  "image/jpeg",
                                  "image/webp",
                                ].includes(f.type) ||
                                f.size > 49152
                              ) {
                                note("PNG, JPEG, WebP · 최대 48 KiB");
                                return;
                              }
                              const reader = new FileReader();
                              reader.onload = () => {
                                if (
                                  typeof reader.result === "string" &&
                                  /^data:image\/(png|jpeg|webp);base64,[A-Za-z0-9+/=]+$/.test(
                                    reader.result,
                                  )
                                )
                                  modify(index, { src: reader.result });
                              };
                              reader.readAsDataURL(f);
                            }}
                          />
                        </label>
                      ) : (
                        field("색상", "fg", { color: true })
                      )}
                      {it.type !== "line" &&
                        field("글자 크기", "font", { min: 8, max: 96 })}
                      {["button", "badge", "input"].includes(it.type) && (
                        <>
                          {field("채우기", "bg", { color: true })}
                          {field("여백", "pad", { max: 64 })}
                          {field("곡률", "radius", { max: 100 })}
                        </>
                      )}
                    </>
                  )}
                  <div className="row">
                    <Toggle
                      label="앞으로 이동"
                      disabled={!index}
                      action={() => move(index, index - 1)}
                    >
                      <ArrowUp />
                    </Toggle>
                    <Toggle
                      label="뒤로 이동"
                      disabled={index === m.items.length - 1}
                      action={() => move(index, index + 1)}
                    >
                      <ArrowDown />
                    </Toggle>
                    <Toggle
                      label="선택 삭제"
                      action={() => {
                        change({
                          items: m.items.filter((_, i) => i !== index),
                        });
                        select(Math.max(0, index - 1));
                      }}
                    >
                      <Trash2 />
                    </Toggle>
                  </div>
                </>
              )}
              <p>
                {vector
                  ? pen
                    ? "캔버스 위에 자유선을 그리세요."
                    : "도형을 끌어 옮기고 오른쪽 아래 점으로 크기를 바꾸세요."
                  : flow
                    ? "단계를 끌어 순서를 바꾸세요. 각 분기는 출력 후 다음 단계로 합쳐집니다."
                    : "요소를 끌어 배치하세요. 그림에 48 KiB 이하 이미지를 넣을 수 있습니다."}
              </p>
            </div>
          </div>
          <div className="studioBottom">
            <select
              aria-label="대상 파일"
              disabled={loading}
              value={path}
              onChange={(e) => load(e.target.value)}
            >
              {files
                .filter(
                  (p) =>
                    p === path || /\.(html?|svg|go|js|py|txt|md)$/i.test(p),
                )
                .map((p) => (
                  <option key={p} value={p}>
                    {p}
                  </option>
                ))}
            </select>
            <small className="grow" role="status">
              {message ||
                issue ||
                (same
                  ? "직전 생성 부분 교체"
                  : standalone
                    ? "코드 삽입"
                    : flow
                      ? "함수 추가"
                      : "기존 코드에 추가")}
            </small>
            <button
              className="btn"
              disabled={locked || loading || !!issue}
              onClick={() => send(false)}
            >
              편집기에 넣기
            </button>
            <button
              className="primary"
              disabled={locked || loading || !!issue}
              onClick={() => send(true)}
            >
              <Check />
              변경 검토
            </button>
          </div>
        </>
      )}
    </dialog>
  );
}
