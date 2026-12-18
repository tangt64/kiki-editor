import React, { useState, useEffect, useRef, useMemo } from "react";
import {
  ArrowUp,
  ArrowDown,
  Trash2,
  Plus,
  Download,
  Play,
  Pause,
  ChevronLeft,
  X,
  RotateCcw,
  Undo2,
  Redo2,
} from "lucide-react";
import {
  panels,
  fields,
  labels,
  initialDesign,
  compile,
  create,
  validate,
  schema,
  advance,
} from "./maker-model";
import { can } from "./access";
import "./maker.css";
const directions = {
  ArrowLeft: "left",
  ArrowRight: "right",
  ArrowUp: "up",
  ArrowDown: "down",
};
const icons = { gem: "◆", trap: "▲", wall: "▧" };
function Game({ design, moveTile, selected }) {
  const start = { x: 0, y: 0, items: design.items, score: 0 };
  const [game, update] = useState(null);
  const board = useRef();
  const active = game || start;
  function walk(dir) {
    if (game) update(advance(game, dir));
  }
  return (
    <div
      className="mkGame"
      ref={board}
      tabIndex={0}
      onKeyDown={(e) => {
        if (game && directions[e.key]) {
          e.preventDefault();
          walk(directions[e.key]);
        }
      }}
    >
      <b>
        {design.title}　{active.score}점
      </b>
      <div className="mkGrid">
        {Array.from({ length: 70 }, (_, i) => {
          const tile = active.items.find((t) => t.x + t.y * 10 === i);
          const player = i === active.x + active.y * 10;
          return (
            <button
              key={i}
              aria-label={"칸 " + (i % 10) + "," + Math.floor(i / 10)}
              className={
                player
                  ? "green"
                  : tile?.type === "trap"
                    ? "red"
                    : tile?.type === "gem"
                      ? "yellow"
                      : ""
              }
              aria-pressed={!game && tile === design.items[selected]}
              onClick={() => {
                if (!game && i) moveTile(i);
              }}
            >
              {player ? "●" : icons[tile?.type]}
            </button>
          );
        })}
      </div>
      <div className="mkRow">
        <button
          className="btn"
          onClick={() => {
            update(game ? null : start);
            board.current.focus();
          }}
        >
          {game ? "배치로 돌아가기" : "게임 시작"}
        </button>
        {game &&
          Object.entries(directions).map(([key, dir], i) => (
            <button
              key={key}
              aria-label={dir}
              className="btn"
              onClick={() => walk(dir)}
            >
              {"←→↑↓"[i]}
            </button>
          ))}
      </div>
      <p>
        {game
          ? game.end || "방향키로 보석을 모으세요. 삼각형은 함정입니다."
          : "목록에서 도형을 선택하고 빈 칸을 클릭해 이동하세요."}
      </p>
    </div>
  );
}
function WindowDemo({ design }) {
  const [out, show] = useState("");
  const ref = useRef(),
    count = useRef(0);
  return (
    <div className="mkWindow" ref={ref}>
      <div>●　{design.title}</div>
      {design.items.map(({ type, color, text, action }, i) => {
        const style = { color };
        if (type === "button")
          return (
            <button
              className="btn"
              style={style}
              key={i}
              onClick={() => {
                if (action === "clear") {
                  ref.current
                    .querySelectorAll("input")
                    .forEach((el) => (el.value = ""));
                  show("");
                  return;
                }
                if (action === "count") {
                  show(++count.current);
                  return;
                }
                show(
                  [
                    text,
                    ...Array.from(
                      ref.current.querySelectorAll("input"),
                      (el) => el.value,
                    ),
                  ].join(" · "),
                );
              }}
            >
              {text}
            </button>
          );
        if (type === "input")
          return <input key={i} style={style} placeholder={text} />;
        return (
          <div
            style={{ ...style, fontSize: type === "heading" ? 25 : 15 }}
            key={i}
          >
            {text}
          </div>
        );
      })}
      <output>{out}</output>
    </div>
  );
}
function RequestDemo({ design, select, index }) {
  const [body, change] = useState('{"name":"KIKI"}'),
    [reply, set] = useState(null);
  const route = design.items[index];
  function test() {
    try {
      if (
        route.kind === "echo" &&
        new TextEncoder().encode(body).length > 65536
      )
        throw Error();
      set([
        route.status,
        route.kind === "echo" ? JSON.parse(body) : { message: route.text },
      ]);
    } catch {
      set([400, "Invalid JSON"]);
    }
  }
  return (
    <div className="mkRequest">
      {design.items.map((x, i) => (
        <button
          className="btn"
          aria-pressed={i === index}
          key={i}
          onClick={() => {
            select(i);
            set(null);
          }}
        >
          {x.method} {x.path} → {x.kind} → {x.status}
        </button>
      ))}
      {route?.kind === "echo" && (
        <textarea
          aria-label="JSON 요청 본문"
          value={body}
          onChange={(e) => {
            change(e.target.value);
            set(null);
          }}
        />
      )}
      <button className="btn" disabled={!route} onClick={test}>
        요청 시뮬레이션
      </button>
      {reply && (
        <pre>
          HTTP {reply[0]}
          {"\n"}
          {JSON.stringify(reply[1], null, 2)}
        </pre>
      )}
    </div>
  );
}
function Debugger({ trace, step, seek, breaks }) {
  const [playing, run] = useState(false);
  const event = trace[step - 1];
  useEffect(() => {
    if (!playing) return;
    if (step >= trace.length) {
      run(false);
      return;
    }
    const id = setTimeout(() => {
      seek(step + 1);
      if (breaks.includes(trace[step].index)) run(false);
    }, 400);
    return () => clearTimeout(id);
  }, [playing, step, trace, breaks]);
  return (
    <div className="mkDebug">
      <b>
        시각 디버거 · {step} / {trace.length}
      </b>
      <div className="mkRow">
        <button
          aria-label="처음으로"
          className="btn"
          onClick={() => {
            run(false);
            seek(0);
          }}
        >
          <RotateCcw />
        </button>
        <button
          className="btn"
          disabled={!step || playing}
          onClick={() => seek(step - 1)}
        >
          이전
        </button>
        <button
          className="btn"
          disabled={step === trace.length || playing}
          onClick={() => seek(step + 1)}
        >
          한 단계
        </button>
        <button
          className="btn"
          aria-label={playing ? "일시 정지" : "연속 실행"}
          onClick={() => {
            if (step === trace.length) seek(0);
            run(!playing);
          }}
        >
          {playing ? <Pause /> : <Play />}
        </button>
      </div>
      <input
        aria-label="실행 단계"
        type="range"
        min="0"
        max={trace.length}
        value={step}
        onChange={(e) => {
          run(false);
          seek(+e.target.value);
        }}
      />
      <p>
        {event
          ? "블록 " +
            (event.index + 1) +
            " · " +
            event.iteration +
            "회차 · " +
            event.line +
            "줄" +
            (event.skip ? " · 조건 불충족" : "")
          : "블록 번호 옆 원을 누르면 실행 후 멈춥니다."}
      </p>
      {["x", "y"].map((k) => (
        <div key={k} className="mkVar">
          {k}　{event?.before[k] ?? 0} → <strong>{event?.after[k] ?? 0}</strong>
        </div>
      ))}
      <pre>
        출력{"\n"}
        {trace
          .slice(0, step)
          .filter((t) => t.output !== undefined)
          .map((t) => t.output)
          .join("\n")}
      </pre>
    </div>
  );
}
function Property({ desc, value, change }) {
  const [label, a, b, ...rest] = desc;
  return (
    <label>
      {label}
      {typeof a === "string" && a !== "color" ? (
        <select
          aria-label={label}
          value={value}
          onChange={(e) => change(e.target.value)}
        >
          {[a, b, ...rest].map((x) => (
            <option key={x} value={x}>
              {labels[x] || x}
            </option>
          ))}
        </select>
      ) : (
        <input
          type={a === "color" ? "color" : a === undefined ? "text" : "number"}
          aria-label={label}
          maxLength={160}
          min={a === undefined ? undefined : a}
          max={b}
          value={value}
          onChange={(e) =>
            change(
              typeof a === "number" ? Number(e.target.value) : e.target.value,
            )
          }
        />
      )}
    </label>
  );
}
export function Maker({
  book: studioBook,
  shelf,
  saveStudio,
  status,
  files,
  docs,
  file,
  call,
  apply,
  play,
  state,
  dirty,
  locked,
  back,
  close,
}) {
  const book = (studioBook.maker ??= {});
  const [kind, tab] = useState(book.tab || "blocks");
  const [design, set] = useState(() => book[kind] || initialDesign(kind)),
    [index, select] = useState(0),
    [language, lang] = useState("go"),
    [step, seek] = useState(0),
    [breaks, stop] = useState([]),
    [prompt, ask] = useState(""),
    [preview, propose] = useState(null),
    [busy, wait] = useState(false),
    [note, notify] = useState(""),
    [path, target] = useState(file);
  const past = useRef([]),
    future = useRef([]),
    abort = useRef(),
    codeRef = useRef();
  useEffect(() => () => abort.current?.abort(), []);
  useEffect(() => {
    book[kind] = design;
    book.tab = kind;
    saveStudio();
  }, [kind, design]);
  const model = preview || design;
  const ext = kind === "blocks" ? language : kind === "game" ? "html" : "go";
  const output = useMemo(() => {
    try {
      return compile(kind, model, ext);
    } catch (e) {
      return { error: e.message };
    }
  }, [kind, model, ext]);
  const active = output.trace?.[step - 1];
  useEffect(() => {
    codeRef.current
      ?.querySelector(".mkActive")
      ?.scrollIntoView({ block: "nearest" });
  }, [active]);
  const item = model.items[index];
  const compatible = files.filter((p) => p.toLowerCase().endsWith("." + ext));
  const dest = compatible.includes(path) ? path : compatible[0];
  const frozen = locked || busy || !!preview;
  function reset() {
    seek(0);
    stop([]);
    notify("");
  }
  function change(next, i = index, record = true) {
    if (record) {
      past.current = [...past.current.slice(-39), design];
      future.current = [];
    }
    set(next);
    select(Math.max(0, Math.min(i, next.items.length - 1)));
    reset();
  }
  function patch(obj) {
    change({
      ...design,
      items: design.items.map((x, i) => (i === index ? { ...x, ...obj } : x)),
    });
  }
  function add() {
    if (design.items.length >= 32) return;
    const x = create(kind, design.items.length);
    if (kind === "game") {
      const n = Array.from({ length: 69 }, (_, i) => i + 1).find(
        (n) => !design.items.some((t) => t.x + t.y * 10 === n),
      );
      x.x = n % 10;
      x.y = Math.floor(n / 10);
    }
    change({ ...design, items: [...design.items, x] }, design.items.length);
  }
  function move(from, to) {
    if (
      to < 0 ||
      to >= design.items.length ||
      from === to ||
      !design.items[from]
    )
      return;
    const list = design.items.slice();
    list.splice(to, 0, list.splice(from, 1)[0]);
    change({ ...design, items: list }, to);
  }
  function undo(src, dst) {
    if (!src.current.length) return;
    dst.current.push(design);
    change(src.current.pop(), 0, false);
  }
  function switchTo(k) {
    if (k === kind) return;
    tab(k);
    change(book[k] || initialDesign(k), 0, false);
    past.current = [];
    future.current = [];
    ask("");
  }
  async function ai() {
    if (
      !prompt.trim() ||
      frozen ||
      !confirm(
        "요청과 현재 설계 데이터(문구 포함), 요소 규격을 모델에 전송할까요? 프로젝트 파일은 전송하지 않습니다.",
      )
    )
      return;
    wait(true);
    notify("");
    abort.current = new AbortController();
    try {
      const reply = await call(
        "coach",
        {
          Version: state.Version,
          Lang: kind,
          Mode: "design",
          Confirmed: true,
          Choice: prompt,
          Text: JSON.stringify({ design, itemSchema: schema(kind) }),
        },
        abort.current.signal,
      );
      const next = validate(kind, JSON.parse(reply));
      compile(kind, next, ext);
      if (JSON.stringify(design) === JSON.stringify(next))
        throw Error("변경된 설계가 없습니다.");
      propose(next);
      select(0);
      reset();
    } catch (e) {
      notify(e.name === "AbortError" ? "요청을 취소했습니다." : e.message);
    } finally {
      wait(false);
    }
  }
  async function review() {
    if (!dest || frozen || dirty || !output.code) return;
    wait(true);
    try {
      const d = docs.get(dest) || (await call("read", { Path: dest }));
      apply(dest, d, output.code, true);
    } catch (e) {
      notify(e.message);
    } finally {
      wait(false);
    }
  }
  function download() {
    const a = document.createElement("a");
    a.href = URL.createObjectURL(
      new Blob([output.code], { type: "text/plain;charset=utf-8" }),
    );
    a.download = ext === "go" ? "main.go" : "kiki." + ext;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 3000);
  }
  return (
    <>
      <div className="studioTop">
        <button disabled={busy} onClick={back}>
          <ChevronLeft />
          Studio
        </button>
        {Object.entries(panels).map(([k, title]) => (
          <button
            key={k}
            disabled={frozen}
            aria-pressed={kind === k}
            onClick={() => switchTo(k)}
          >
            {title}
          </button>
        ))}
        <span className="grow" />
        <button
          aria-label="설계 실행 취소"
          disabled={frozen || !past.current.length}
          onClick={() => undo(past, future)}
        >
          <Undo2 />
        </button>
        <button
          aria-label="설계 다시 실행"
          disabled={frozen || !future.current.length}
          onClick={() => undo(future, past)}
        >
          <Redo2 />
        </button>
        {shelf(frozen)}
        <small role="status">{status}</small>
        <button aria-label="프로그램 설계 닫기" onClick={close}>
          <X />
        </button>
      </div>
      <div className="maker">
        <div className="mkEdit">
          <div className="mkRow">
            <strong>구성 요소</strong>
            <span className="grow" />
            <button
              className="btn"
              onClick={add}
              disabled={frozen || design.items.length >= 32}
            >
              <Plus />
              요소 추가
            </button>
          </div>
          <input
            aria-label="설계 제목"
            maxLength={160}
            disabled={frozen}
            value={model.title}
            onChange={(e) => change({ ...design, title: e.target.value })}
          />
          <div className="mkList">
            {model.items.map((t, i) => (
              <div
                key={i}
                className={"mkRow " + (active?.index === i ? "mkActive" : "")}
                draggable={!frozen}
                onDragStart={(e) =>
                  e.dataTransfer.setData("application/x-kiki-index", String(i))
                }
                onDragOver={(e) => e.preventDefault()}
                onDrop={(e) => {
                  e.preventDefault();
                  const n = e.dataTransfer.getData("application/x-kiki-index");
                  if (!frozen && /^\d+$/.test(n)) move(+n, i);
                }}
              >
                {kind === "blocks" && (
                  <button
                    aria-label={"중단점 " + (i + 1)}
                    aria-pressed={breaks.includes(i)}
                    onClick={() =>
                      stop(
                        breaks.includes(i)
                          ? breaks.filter((n) => n !== i)
                          : [...breaks, i],
                      )
                    }
                  >
                    {breaks.includes(i) ? "●" : "○"}
                  </button>
                )}
                <button
                  className="grow cut"
                  aria-pressed={index === i}
                  onClick={() => select(i)}
                >
                  <span style={{ color: "var(--dim)", marginRight: 12 }}>
                    {i + 1}
                  </span>
                  {t.op
                    ? t.target +
                      " · " +
                      labels[t.op] +
                      (["copy", "print"].includes(t.op) ? "" : " " + t.value) +
                      (t.repeat > 1 ? " × " + t.repeat : "")
                    : t.method
                      ? t.method + " " + t.path
                      : labels[t.type] + " " + (t.text ?? t.x + "," + t.y)}
                </button>
              </div>
            ))}
          </div>
          <div className="mkRow">
            <button
              className="btn"
              aria-label="위로 이동"
              disabled={frozen || !index}
              onClick={() => move(index, index - 1)}
            >
              <ArrowUp />
            </button>
            <button
              className="btn"
              aria-label="아래로 이동"
              disabled={frozen || index === model.items.length - 1}
              onClick={() => move(index, index + 1)}
            >
              <ArrowDown />
            </button>
            <span className="grow" />
            <button
              className="btn"
              aria-label="요소 삭제"
              disabled={frozen || model.items.length === 1}
              onClick={() =>
                change({
                  ...design,
                  items: design.items.filter((_, i) => i !== index),
                })
              }
            >
              <Trash2 />
            </button>
          </div>
          <fieldset disabled={frozen}>
            {item &&
              Object.entries(fields[kind]).map(([key, desc]) =>
                (key === "value" && ["copy", "print"].includes(item.op)) ||
                (key === "points" && item.type !== "gem") ||
                (key === "action" && item.type !== "button") ||
                (key === "text" && item.kind === "echo") ? null : (
                  <Property
                    key={key}
                    desc={desc}
                    value={item[key]}
                    change={(value) => patch({ [key]: value })}
                  />
                ),
              )}
          </fieldset>
        </div>
        <div className="mkPreview">
          <strong>{kind === "blocks" ? "실행 추적" : "미리보기"}</strong>
          {output.error ? (
            <p className="red">{output.error}</p>
          ) : kind === "blocks" ? (
            <Debugger {...{ step, seek, breaks }} trace={output.trace} />
          ) : kind === "gui" ? (
            <WindowDemo design={model} />
          ) : kind === "api" ? (
            <RequestDemo
              key={JSON.stringify([index, model])}
              design={model}
              index={index}
              select={select}
            />
          ) : (
            <Game
              key={JSON.stringify(model)}
              design={model}
              selected={index}
              moveTile={(n) => {
                if (frozen) return;
                const hit = model.items.findIndex((t) => t.x + t.y * 10 === n);
                if (hit >= 0) select(hit);
                else patch({ x: n % 10, y: Math.floor(n / 10) });
              }}
            />
          )}
          <div className="mkAI">
            <strong>AI 디자이너</strong>
            {preview ? (
              <>
                <p>
                  제안 미리보기 · {design.items.length}개 →{" "}
                  {preview.items.length}개
                </p>
                <details>
                  <summary>설계 전후 비교</summary>
                  <pre>
                    {JSON.stringify(design, null, 2)}
                    {"\n→\n"}
                    {JSON.stringify(preview, null, 2)}
                  </pre>
                </details>
                <div className="mkRow">
                  <button
                    className="btn"
                    onClick={() => {
                      propose(null);
                      select(0);
                      reset();
                    }}
                  >
                    제안 취소
                  </button>
                  <button
                    className="primary"
                    onClick={() => {
                      change(preview, 0);
                      propose(null);
                    }}
                  >
                    설계 반영
                  </button>
                </div>
              </>
            ) : (
              <>
                <textarea
                  placeholder="만들거나 바꾸고 싶은 내용을 입력하세요"
                  aria-label="디자인 요청"
                  value={prompt}
                  maxLength={500}
                  disabled={busy}
                  onChange={(e) => ask(e.target.value)}
                />
                {busy ? (
                  <button
                    className="btn"
                    onClick={() => abort.current?.abort()}
                  >
                    요청 중지
                  </button>
                ) : (
                  <button
                    className="btn"
                    disabled={
                      frozen ||
                      !prompt.trim() ||
                      !can("send_to_model") ||
                      !can("propose")
                    }
                    onClick={ai}
                  >
                    설계 제안 요청
                  </button>
                )}
              </>
            )}
          </div>
        </div>
        <div className="mkSource">
          <div className="mkRow">
            <strong>생성 코드</strong>
            <span className="grow" />
            {kind === "blocks" ? (
              <select
                aria-label="생성 언어"
                value={language}
                onChange={(e) => {
                  lang(e.target.value);
                  seek(0);
                }}
              >
                <option value="go">Go</option>
                <option value="py">Python</option>
                <option value="js">JavaScript</option>
              </select>
            ) : (
              ext.toUpperCase()
            )}
          </div>
          <pre ref={codeRef}>
            {output.code?.split("\n").map((line, i) => (
              <div key={i} className={active?.line === i + 1 ? "mkActive" : ""}>
                <span>{i + 1}</span>
                {line || " "}
              </div>
            ))}
          </pre>
          <small>
            {
              {
                gui: "Windows · Go + WebView2 모듈 필요",
                api: "Go · 127.0.0.1:8080 · 요청은 브라우저에서 모의 처리",
                game: "독립 HTML 게임 · 방향키로 이동",
                blocks:
                  "블록 모델 시뮬레이션 · 실제 실행은 Playground에서 확인",
              }[kind]
            }
          </small>
        </div>
      </div>
      <div className="studioBottom">
        <button
          className="btn"
          disabled={!output.code || frozen}
          onClick={download}
        >
          <Download />
          내려받기
        </button>
        {kind === "blocks" && (
          <button
            className="btn"
            disabled={!output.code || frozen}
            onClick={() => play({ lang: ext, text: output.code })}
          >
            Playground
          </button>
        )}
        <span role="status" className="grow">
          {note ||
            (dirty
              ? "먼저 미저장 변경을 검토하세요."
              : !dest
                ? "대상 ." + ext + " 파일이 없습니다."
                : "선택한 파일 전체를 교체하는 후보입니다.")}
        </span>
        <select
          aria-label="프로그램 대상"
          value={dest || ""}
          onChange={(e) => target(e.target.value)}
        >
          {compatible.map((p) => (
            <option key={p}>{p}</option>
          ))}
        </select>
        <button
          className="primary"
          disabled={!dest || dirty || !output.code || frozen || !can("propose")}
          onClick={review}
        >
          교체 검토
        </button>
      </div>
    </>
  );
}
