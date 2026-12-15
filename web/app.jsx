import React, { useState, useMemo, useEffect, useRef } from "react";
import { createRoot } from "react-dom/client";
import {
  Search,
  PanelLeft,
  PanelRight,
  ChevronRight,
  ChevronLeft,
  Check,
  X,
  ArrowUp,
  GitBranch,
  FileCode2,
  Square,
  RotateCcw,
  Play,
  Monitor,
  RefreshCw,
  Paperclip,
} from "lucide-react";
import { Editor, ext, lines, diffRows } from "./editor";
import { useIDE } from "./ide";
import "./style.css";
import "./ide.css";
import { TerminalDock } from "./terminal";
import { useAudit } from "./audit";
import { Workspace } from "./workspace";
import { Projects } from "./projects";
import { FolderOpen, SquareTerminal } from "lucide-react";

import { Access, SessionButton, key, shared, can, expire } from "./access";
async function call(Action, data = {}, signal) {
  const token = key;
  const response = await fetch("/api", {
    method: "POST",
    headers: { "X-Kiki": key },
    body: JSON.stringify({ Action, ...data }),
    signal,
  });
  if (response.status === 401) expire(token);
  if (!response.ok)
    throw Error(
      response.status === 403
        ? shared
          ? "이 작업에 필요한 권한이 없습니다."
          : "세션 주소가 올바르지 않습니다. 터미널에 표시된 전체 주소를 여세요."
        : await response.text(),
    );
  if (!response.headers.get("Content-Type")?.includes("ndjson"))
    return response.json();
  let result,
    buffer = "";
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  for (;;) {
    const { value, done } = await reader.read();
    if (done) break;
    buffer += value;
    const list = buffer.split("\n");
    buffer = list.pop();
    for (const line of list) {
      const event = JSON.parse(line);
      if (event.Error) throw Error(event.Error);
      if (event.State) result = event.State;
      else data.progress(event);
    }
  }
  if (!result) throw Error("연결이 끊겼습니다. 다시 시도하세요.");
  return result;
}
function Icon({ label, children, ...props }) {
  return (
    <button title={label} aria-label={label} {...props}>
      {children}
    </button>
  );
}
function Tree({ paths, prefix = "", select, active, status, changed }) {
  const entries = new Set(
    paths.map((p) => p.slice(prefix.length).split("/")[0]),
  );
  return [...entries].map((name) => {
    const path = prefix + name;
    const group = paths.filter((p) => p.startsWith(path + "/"));
    return group.length ? (
      <details key={path} open={active.startsWith(path + "/")}>
        <summary>
          <ChevronRight />
          {name}
        </summary>
        <div>
          <Tree
            paths={group}
            prefix={path + "/"}
            {...{ active, status, select, changed }}
          />
        </div>
      </details>
    ) : (
      <button
        key={path}
        title={path}
        className={path === active ? "active" : ""}
        onClick={() => select(path)}
      >
        <FileCode2 />
        <span className="cut">{name}</span>
        <span className="grow" />
        {changed(path) ? "●" : status?.[path]}
      </button>
    );
  });
}
function Dialog({ close, children }) {
  const box = useRef();
  useEffect(() => {
    box.current.showModal();
    box.current.querySelector("input[type=search],textarea")?.focus();
  }, []);
  return (
    <dialog
      ref={box}
      onCancel={close}
      onClick={(e) => {
        if (e.target === box.current) close();
      }}
    >
      {children}
    </dialog>
  );
}
const narrow = () => innerWidth <= 1040;
const basename = (p) => p.split("/").pop();
const normal = (t) => t.replace(/\r\n?/g, "\n");
function App() {
  const [s, state] = useState(),
    [docs, documents] = useState(new Map()),
    [file, current] = useState(""),
    [left, L] = useState(!narrow()),
    [right, R] = useState(!narrow()),
    [dialog, D] = useState(""),
    [query, Q] = useState(""),
    [error, E] = useState(""),
    [prompt, P] = useState(""),
    [rules, setRules] = useState(""),
    [feedback, F] = useState(""),
    [picked, pick] = useState([]),
    [focus, H] = useState(0),
    [busy, B] = useState(""),
    [stream, S] = useState(null),
    [output, O] = useState(null),
    [revision, resetDoc] = useState(0);
  const controller = useRef(),
    activeTab = useRef();
  const review = s?.Review || [],
    pending = review.length > 0,
    final = s?.Final,
    waiting = !pending && s?.Plan?.length > s?.Step,
    locked = pending || !!busy || waiting || s?.Busy || s?.ReadOnly;
  const blocks = review.flatMap((d) =>
    d.Blocks.map((h) => ({ ...h, path: d.Path })),
  );
  const target = blocks.find((h) => h.ID === focus),
    doc = docs.get(file),
    proposal = review.find((d) => d.Path === file);
  const dirty = (p) => {
    const d = docs.get(p);
    return d && normal(d.Base) !== d.text;
  };
  const edits = [...docs.keys()].filter(dirty);
  const selected =
    pending || waiting
      ? s.Paths
      : [...new Set([file, ...picked])].filter(
          (p) => p && s?.Files.includes(p),
        );
  const decisions = blocks.filter((h) => h.Decision).length,
    all = decisions === blocks.length;
  const kept = blocks.filter((h) => h.Decision === "keep");
  const visible = final ? kept : blocks;
  const index = visible.findIndex((h) => h.ID === focus);
  const rows = useMemo(
    () => (proposal ? diffRows(proposal.Base, proposal.Blocks, final) : null),
    [proposal, final],
  );
  const count = (k) =>
    visible
      .filter((h) => h.path === file)
      .reduce((n, h) => n + (h[k]?.length || 0), 0);
  const move = (h) => {
    if (h) {
      H(h.ID);
      current(h.path);
    }
  };
  const collapse = () => {
    if (narrow()) {
      L(false);
      R(false);
    }
  };
  function show(name) {
    D(name);
    Q("");
  }
  function choose(p) {
    O(null);
    current(p);
    H(visible.find((h) => h.path === p)?.ID ?? -1);
    collapse();
  }
  async function open(p) {
    if (busy || s?.Busy) return;
    if (!docs.has(p)) {
      try {
        const data = await call("read", { Path: p });
        documents((m) =>
          new Map(m).set(p, { ...data, text: normal(data.Base) }),
        );
      } catch (e) {
        E(e.message);
        return;
      }
    }
    choose(p);
  }
  function close(p) {
    if (dirty(p) || review.some((d) => d.Path === p)) return;
    O(null);
    const m = new Map(docs);
    m.delete(p);
    if (m.size === 0) return;
    documents(m);
    if (p === file) choose([...m.keys()].pop());
  }
  function apply(next, reset = false) {
    state(next);
    let m = reset ? new Map() : new Map(docs);
    for (const d of next.Review || [])
      m.set(d.Path, { Base: d.Base, text: normal(d.Base) });
    if (next.Review?.length) {
      documents(m);
      const list = next.Review.flatMap((d) =>
        d.Blocks.map((b) => ({ ...b, path: d.Path })),
      );
      move(
        list.find((b) => (next.Final ? b.Decision === "keep" : !b.Decision)) ||
          list[0],
      );
    } else if (reset) {
      documents(m);
      current("");
    }
  }
  async function load(preferred) {
    try {
      const next = await call("state");
      O(null);
      E("");
      pick([]);
      apply(next, true);
      if (!next.Review?.length && next.Files.length)
        await openFresh(
          next.Files.includes(preferred) ? preferred : next.Files[0],
        );
    } catch (e) {
      E(e.message);
    }
  }
  async function openFresh(p) {
    const d = await call("read", { Path: p });
    documents(new Map([[p, { ...d, text: normal(d.Base) }]]));
    current(p);
  }
  useEffect(() => {
    load();
    const mq = matchMedia("(max-width:1040px)"),
      resize = () => {
        L(!mq.matches);
        R(!mq.matches);
      };
    mq.addEventListener("change", resize);
    return () => mq.removeEventListener("change", resize);
  }, []);
  useEffect(() => {
    if (!s?.Busy) return;
    const timer = setTimeout(() => load(file), 1000);
    return () => clearTimeout(timer);
  }, [s]);
  useEffect(() => {
    const tab = activeTab.current;
    if (!tab) return;
    const reveal = () =>
      tab.scrollIntoView({ block: "nearest", inline: "nearest" });
    const observer = new ResizeObserver(reveal);
    observer.observe(tab.parentElement);
    reveal();
    return () => observer.disconnect();
  }, [file]);
  useEffect(() => {
    const warn = (e) => {
      if (edits.length || busy || pending) {
        e.preventDefault();
        e.returnValue = true;
      }
    };
    const shortcuts = (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key === "," && !dialog && !busy) {
        e.preventDefault();
        show("prefs");
        return;
      }
      if (e.target.closest?.(".termDock")) return;
      if (
        !dialog &&
        pending &&
        !busy &&
        !final &&
        e.altKey &&
        !e.ctrlKey &&
        !e.metaKey &&
        !e.target.closest?.("input,textarea,select")
      ) {
        const k = e.key.toLowerCase();
        if (["k", "x", "enter"].includes(k)) {
          e.preventDefault();
          if (e.repeat) return;
          if (k === "enter") {
            if (all && kept.length) run("final");
          } else if (target) decision(k === "k" ? "keep" : "exclude");
          return;
        }
      }
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "p") {
        e.preventDefault();
        show("search");
      }
      if (e.key === "Escape" && !dialog) {
        collapse();
        O(null);
      }
      if (
        !dialog &&
        pending &&
        e.altKey &&
        ["ArrowDown", "ArrowUp"].includes(e.key)
      ) {
        e.preventDefault();
        jump(e.key === "ArrowDown" ? 1 : -1);
      }
    };
    addEventListener("keydown", shortcuts);
    addEventListener("beforeunload", warn);
    return () => {
      removeEventListener("keydown", shortcuts);
      removeEventListener("beforeunload", warn);
    };
  });
  function jump(n) {
    O(null);
    move(visible[(index + n + visible.length) % visible.length]);
  }
  async function run(action, extra = {}) {
    if (busy || s?.Busy) return;
    E("");
    B(action);
    D("");
    O(null);
    collapse();
    const ctl = new AbortController();
    controller.current = ctl;
    let timer, partial;
    const progress = (event) => {
      partial =
        partial?.Path === event.Path
          ? { ...partial, Text: partial.Text + event.Delta }
          : { ...event, Text: event.Delta };
      if (!timer)
        timer = setTimeout(() => {
          S(partial);
          timer = null;
        }, 60);
    };
    try {
      const next = await call(
        action,
        { Version: s.Version, ...extra, progress },
        ctl.signal,
      );
      if (action === "test") {
        O({ log: next.Log });
        return;
      }
      apply(next);
      if (!next.Review?.length) {
        const m = new Map(docs);
        for (const d of review) {
          const saved = next.Saved?.[d.Path] ?? d.Base;
          m.set(d.Path, { Base: saved, text: normal(saved) });
        }
        documents(m);
        if (action === "approve" || action === "abandon") P("");
      }
      if (["ask", "rewrite", "next", "reject"].includes(action)) F("");
    } catch (e) {
      E(ctl.signal.aborted ? "생성을 취소했습니다." : e.message);
    } finally {
      clearTimeout(timer);
      B("");
      S(null);
    }
  }
  const ide = useIDE({
    state,
    s,
    file,
    docs,
    doc,
    edits,
    review,
    pending,
    final,
    locked,
    busy,
    B,
    E,
    run,
    call,
    open,
    show,
    D,
    dialog,
    Dialog,
    documents,
    resetDoc,
    O,
    collapse,
    F,
    P,
    R,
  });
  const audit = useAudit({
    rules,
    set: setRules,
    s,
    state,
    call,
    prompt,
    stream,
    pending,
    busy,
    ide,
    selected,
    B,
  });
  const manual = () =>
    ide.settings.auto
      ? ide.formatFiles(edits, true)
      : run("edit", {
          Changes: edits.map((Path) => ({
            Path,
            Base: docs.get(Path).Base,
            Text: docs.get(Path).text,
          })),
        });
  const ask = () => {
    const [Text, ...Plan] = prompt.split(/\n---\n/);
    run(waiting ? "next" : "ask", {
      Paths: selected,
      Text,
      Plan,
      Bases: Object.fromEntries(
        selected.filter((p) => docs.has(p)).map((p) => [p, docs.get(p).Base]),
      ),
    });
  };
  const decision = (Choice) => run("decide", { ID: focus, Choice });
  const generating = ["ask", "rewrite", "next"].includes(busy);
  const phase =
    busy === "test" ? 3 : generating ? (stream ? 1 : 0) : pending ? 2 : -1;
  const label = s?.Busy
    ? "다른 화면에서 작업 중"
    : busy === "test"
      ? "테스트 중"
      : generating
        ? stream
          ? "코드 작성 중"
          : "요청 분석 중"
        : busy
          ? "처리 중"
          : pending
            ? final
              ? "최종 확인"
              : "승인 대기"
            : edits.length
              ? "수정 중"
              : s?.Result || "편집 가능";
  if (!s)
    return (
      <div className="chat">
        {error || "로컬 세션을 여는 중…"}
        {error && (
          <button className="btn" onClick={() => load()}>
            다시 연결
          </button>
        )}
      </div>
    );
  const commands = [
    ["프로젝트 및 Git", () => show("projects"), !!busy || s.ReadOnly],
    ["변경 검토", manual, !edits.length || locked],
    [
      "체크포인트 복원",
      () => run("restore"),
      !s.Checkpoint || locked || edits.length,
    ],
    [
      "테스트 실행",
      () => show("test"),
      !s.Test || pending || !!busy || edits.length,
    ],
    [
      "HTML/CSS 미리보기",
      () => O({ html: true }),
      !!busy || !doc || !["html", "css"].includes(ide.lang),
    ],
    ["파일 목록 새로고침", () => load(file), locked || edits.length],
    ["탐색기 전환", () => L(!left)],
    ["Assistant 전환", () => R(!right)],
    [
      "SSH 작업공간",
      () => show("workspace"),
      locked || !s.Tools.Enabled || !!s.Remote,
    ],
    [
      "Git 변경 비교",
      async () => {
        D("");
        try {
          const out = await call("gitDiff", { Path: file });
          O({ log: out.Log || "변경 없음" });
        } catch (e) {
          E(e.message);
        }
      },
      !file || !!busy,
    ],
    ...ide.commands,
  ];
  const matches = (v) => v.toLowerCase().includes(query.toLowerCase());
  const source = stream?.Path || file;
  return (
    <>
      <header>
        <div className="brand">
          <svg viewBox="0 0 28 26">
            <path d="M0 0h7v26H0zm8 13L18 0h9L16 13l11 13h-9z" />
          </svg>
          <b>KIKI</b>
          <span>Editor</span>
        </div>
        <button
          className="projectOpen"
          aria-label="프로젝트 및 Git"
          title="프로젝트 및 Git"
          disabled={!!busy || s.ReadOnly}
          onClick={() => show("projects")}
        >
          <FolderOpen />
          <span className="cut">
            {s.Remote && "SSH · " + s.Remote + " / "}
            {s.Project} {s.ReadOnly && " · 읽기 전용"}{" "}
            {ide.settings.git && s.Branch && " / " + s.Branch}
          </span>
        </button>
        <span className="grow" />
        <button
          className="search"
          onClick={() => show("search")}
          aria-label="파일 및 명령 검색"
        >
          <Search />
          파일 및 명령 검색<small>Ctrl P</small>
        </button>
        {ide.toolbar}
        <SessionButton />
        <Icon
          label="탐색기 전환"
          onClick={() => {
            L(!left);
            if (narrow()) R(false);
          }}
        >
          <PanelLeft />
        </Icon>
        <Icon
          label="Assistant 전환"
          onClick={() => {
            R(!right);
            if (narrow()) L(false);
          }}
        >
          <PanelRight />
        </Icon>
      </header>
      <main>
        {left && (
          <aside>
            <div className="bar">
              탐색기
              <span className="grow" />
              <Icon
                label="새로고침"
                disabled={locked || !!edits.length}
                onClick={() => load(file)}
              >
                <RefreshCw />
              </Icon>
            </div>
            <div className="tree">
              <details open>
                <summary>
                  <ChevronRight />
                  <strong className="cut">{s.Project.toUpperCase()}</strong>
                </summary>
                <Tree
                  paths={s.Files}
                  active={file}
                  status={ide.settings.git ? s.Git : {}}
                  changed={(p) => dirty(p) || review.some((d) => d.Path === p)}
                  select={open}
                />
              </details>
            </div>
          </aside>
        )}
        <article className={output?.html ? "previewing" : ""}>
          <nav>
            <div className="tabs grow">
              {[...docs.keys()].map((p) => (
                <div
                  key={p}
                  ref={file === p ? activeTab : null}
                  className={"tab " + (p === file ? "active" : "")}
                >
                  <button title={p} onClick={() => open(p)}>
                    <small>{ext(p).toUpperCase().slice(0, 4)}</small>
                    <span className="cut">{basename(p)}</span>
                    {dirty(p) && " •"}
                  </button>
                  {docs.size > 1 &&
                    !dirty(p) &&
                    !review.some((d) => d.Path === p) && (
                      <Icon label={p + " 닫기"} onClick={() => close(p)}>
                        <X />
                      </Icon>
                    )}
                </div>
              ))}
            </div>
            {pending && (
              <>
                <span className="green">+ {count("New")}</span>
                <span className="red">− {count("Old")}</span>
                <Icon label="이전 변경" onClick={() => jump(-1)}>
                  <ChevronLeft />
                </Icon>
                <Icon label="다음 변경" onClick={() => jump(1)}>
                  <ChevronRight />
                </Icon>
              </>
            )}
          </nav>
          {error && (
            <div className="notice row" role="alert">
              <span className="grow">{error}</span>
              <Icon label="알림 닫기" onClick={() => E("")}>
                <X />
              </Icon>
            </div>
          )}
          <div className="crumb cut">
            <span className="cut grow">{source.split("/").join("　/　")}</span>
            {ide.toolsBar}
            {stream && "　·　작성 중"}
          </div>
          <div className="workbench">
            {stream ? (
              <Stream data={stream} />
            ) : doc ? (
              <Editor
                key={
                  proposal
                    ? file + ":review"
                    : file + ":" + s.Version + ":" + revision
                }
                path={file}
                value={doc.text}
                {...ide.editorProps}
                update={(text) =>
                  documents(new Map(docs).set(file, { ...doc, text }))
                }
                rows={rows}
                focus={focus}
                locked={locked}
              />
            ) : (
              <div className="grow chat">
                열 수 있는 텍스트 파일이 없습니다.
              </div>
            )}
            {output?.html && doc && ["html", "css"].includes(ide.lang) && (
              <div className="live">
                <div className="bar">
                  {ide.lang === "css"
                    ? "CSS 미리보기 · 예제 요소"
                    : "HTML 미리보기"}
                  <span className="grow" />
                  <Icon label="닫기" onClick={() => O(null)}>
                    <X />
                  </Icon>
                </div>
                <iframe
                  title="미리보기"
                  sandbox=""
                  referrerPolicy="no-referrer"
                  srcDoc={
                    "<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'\">" +
                    ((source) =>
                      ide.lang === "css"
                        ? "<style>" +
                          source.replaceAll("<", "\\3c ") +
                          "</style><main class='container'><article class='card'><h1>KIKI Editor</h1><p>본문과 <a href='#'>링크</a> 예시입니다.</p><input placeholder='입력 필드'> <button class='btn'>버튼</button></article></main>"
                        : source)(
                      rows
                        ? rows
                            .filter((r) => r.type !== "del")
                            .map((r) => r.value)
                            .join("")
                        : doc.text,
                    )
                  }
                />
              </div>
            )}
          </div>
          {ide.consolePane}
          <TerminalDock
            {...{ ide, s, call, file, dialog }}
            sessionKey={key}
            locked={!!busy || pending || s.Busy}
            draftLocked={!!busy || waiting || s.Busy}
            draft={(text) => {
              if (pending) {
                F(text);
                show("repair");
              } else {
                P((old) => (old.trim() ? old + "\n\n" + text : text));
                R(true);
              }
            }}
          />
          <div className="actions" role="group" aria-label="검토 동작">
            <div className="grow">
              <b>
                {waiting ? "다음 단계 준비" : pending ? "변경 검토" : label}
              </b>
              　
              {pending && (
                <span className="dim" aria-live="polite">
                  {index >= 0 ? index + 1 : "–"} / {visible.length}
                </span>
              )}
              <small className="cut">
                {waiting
                  ? s.Plan[s.Step]
                  : pending
                    ? final
                      ? "승인 후 원본 파일에 반영됩니다."
                      : decisions +
                        " / " +
                        blocks.length +
                        "개 결정 · " +
                        kept.length +
                        "개 포함"
                    : edits.length
                      ? edits.length + "개 파일 수정됨"
                      : "승인 전까지 원본을 유지합니다."}
              </small>
            </div>
            {generating ? (
              <button
                className="btn"
                onClick={() => controller.current.abort()}
              >
                <Square />
                생성 취소
              </button>
            ) : waiting ? (
              <>
                <button
                  className="btn"
                  disabled={!!busy}
                  onClick={() => run("abandon")}
                >
                  계획 종료
                </button>
                <button className="primary" disabled={!!busy} onClick={ask}>
                  다음 단계 시작
                </button>
              </>
            ) : pending ? (
              <ReviewButtons
                ide={ide}
                {...{ run, busy, final, target, decision, all, kept, show }}
              />
            ) : (
              <>
                {edits.length > 0 && (
                  <button
                    className="btn"
                    disabled={locked}
                    onClick={() => show("discard")}
                  >
                    수정 취소
                  </button>
                )}
                <button
                  className="primary"
                  disabled={!edits.length || locked}
                  onClick={manual}
                >
                  수정 내용 검토
                </button>
              </>
            )}
          </div>
          {output?.log != null && (
            <div className="panel">
              <div className="bar">
                출력
                <span className="grow" />
                <Icon label="닫기" onClick={() => O(null)}>
                  <X />
                </Icon>
              </div>
              <pre>{output.log}</pre>
            </div>
          )}
        </article>
        {right && (
          <aside className="right">
            <div className="bar">
              <span className="yellow">✦</span>KIKI Assistant
              <span className="grow" />
              <small className="cut">{s.Model || "모델 미설정"}</small>
            </div>
            <div className="chat">
              {audit}
              {(generating || s.Prompt) && (
                <div className="bubble">
                  {generating
                    ? busy === "next"
                      ? s.Plan[s.Step]
                      : busy === "rewrite"
                        ? feedback
                        : prompt.split("\n---\n")[0]
                    : s.Prompt}
                </div>
              )}
              <b>
                <span className="yellow">✦</span>　KIKI
              </b>
              <p>
                {generating
                  ? label
                  : pending
                    ? final
                      ? kept.length +
                        "곳을 반영합니다. 최종 변경 내용을 확인해 주세요."
                      : review.length +
                        "개 파일의 변경 " +
                        blocks.length +
                        "곳을 검토해 주세요."
                    : s.Result ||
                      "수정할 내용을 입력하거나 왼쪽에서 코드를 직접 편집하세요."}
              </p>
              {s.Plan?.length > 1 && (
                <div className="plan">
                  <b>작업 계획</b>
                  {s.Plan.map((step, i) => (
                    <div key={i} className={i === s.Step ? "yellow" : "dim"}>
                      {i < s.Step ? "✓" : i + 1}　{step}
                    </div>
                  ))}
                </div>
              )}
              {proposal && (s.Prompt || s.Feedback) && (
                <details className="response">
                  <summary>모델 응답 · {basename(file)}</summary>
                  <pre>
                    {diffRows(proposal.Base, proposal.Blocks, false)
                      .filter((r) => r.type !== "del")
                      .map((r) => r.value)
                      .join("")}
                  </pre>
                </details>
              )}
              {s.Feedback && <p className="dim">재작성 의견 · {s.Feedback}</p>}
              {["요청 분석", "코드 작성", "변경 검토", "테스트 실행"].map(
                (title, i) => (
                  <div
                    key={title}
                    className={"step " + (phase === i ? "on" : "")}
                  >
                    <i>
                      {phase > i && s.Prompt ? (
                        <Check className="green" />
                      ) : (
                        i + 1
                      )}
                    </i>
                    {title}
                    <span className="grow" />
                    {phase === i && label}
                  </div>
                ),
              )}
            </div>
            <div className="compose">
              <small>
                {waiting
                  ? "다음 단계도 아래 파일을 사용합니다."
                  : pending
                    ? "검토를 마치면 다음 요청이 열립니다."
                    : edits.length
                      ? "직접 수정한 내용을 먼저 검토하세요."
                      : "요청 시 아래 파일 전체를 모델에 전송합니다."}
              </small>
              <div className="field">
                <textarea
                  aria-label="작업 요청"
                  placeholder="작업 요청 · 단계 구분은 별도 줄에 ---"
                  disabled={locked || !!edits.length}
                  value={prompt}
                  onChange={(e) => P(e.target.value)}
                  onKeyDown={(e) => {
                    if (
                      e.key === "Enter" &&
                      !e.shiftKey &&
                      !e.nativeEvent.isComposing &&
                      prompt.trim() &&
                      file
                    ) {
                      e.preventDefault();
                      ask();
                    }
                  }}
                />
                <div className="row">
                  <button
                    className="grow dim"
                    style={{ justifyContent: "start" }}
                    disabled={locked}
                    title={selected.join(", ")}
                    onClick={() => show("files")}
                  >
                    <Paperclip />
                    <span className="cut">
                      {selected.length > 1 ? selected.length + "개 · " : ""}
                      {selected.join(", ") || "파일 선택"}
                    </span>
                  </button>
                  <Icon
                    label="요청 전송"
                    className={prompt.trim() ? "primary" : ""}
                    disabled={
                      locked ||
                      !!edits.length ||
                      !file ||
                      !prompt.trim() ||
                      !can("send_to_model")
                    }
                    onClick={ask}
                  >
                    <ArrowUp />
                  </Icon>
                </div>
              </div>
            </div>
          </aside>
        )}
      </main>
      <footer>
        <Icon
          label="터미널 (Ctrl+`)"
          onClick={() => ide.panel(ide.pane === "terminal" ? "" : "terminal")}
        >
          <SquareTerminal />
        </Icon>
        {ide.status}
        {ide.settings.git && (
          <span className="branch row">
            <GitBranch />
            {s.Branch || "로컬"}
          </span>
        )}
        <span className="cut">
          UTF-8　·　
          {doc?.Base.includes("\r\n") ? "CRLF" : "LF"}
        </span>
        <span className="grow" />
        {!commands[3][2] && (
          <Icon
            label="HTML/CSS 미리보기"
            disabled={commands[3][2]}
            onClick={commands[3][1]}
          >
            <Monitor />
          </Icon>
        )}
        {s.Checkpoint && (
          <Icon
            label="체크포인트 복원"
            disabled={!!commands[1][2]}
            onClick={commands[1][1]}
          >
            <RotateCcw />
          </Icon>
        )}
        {s.Test && (
          <Icon
            label="테스트 실행"
            disabled={!!commands[2][2]}
            onClick={commands[2][1]}
          >
            <Play />
          </Icon>
        )}
        <span className={locked ? "yellow" : ""}>●　{label}</span>
      </footer>
      {ide.popup}
      {dialog && !ide.popup && (
        <Dialog close={() => D("")}>
          <div className="row">
            <b>
              {
                {
                  discard: "직접 수정한 내용 폐기",
                  search: "파일 및 명령 검색",
                  projects: "프로젝트 및 Git",
                  workspace: "SSH 작업공간",
                  files: "모델에 보낼 파일",
                  feedback: "같은 단계에서 재작성",
                  repair: "진단으로 수정 요청",
                  test: "로컬 테스트 실행",
                }[dialog]
              }
            </b>
            <span className="grow" />
            <Icon label="닫기" onClick={() => D("")}>
              <X />
            </Icon>
          </div>
          {dialog === "projects" && (
            <Projects
              s={s}
              call={call}
              dirty={!!edits.length}
              rules={rules}
              setRules={setRules}
              refresh={() => load(file)}
              close={() => D("")}
            />
          )}
          {dialog === "workspace" && <Workspace call={call} />}
          {dialog === "search" && (
            <>
              <input
                autoFocus
                type="search"
                placeholder="파일명 또는 명령"
                value={query}
                onChange={(e) => Q(e.target.value)}
              />
              {commands
                .filter(([name]) => matches(name))
                .map(([name, fn, off]) => (
                  <button
                    key={name}
                    className="option"
                    disabled={!!off}
                    onClick={() => {
                      D("");
                      fn();
                    }}
                  >
                    ›　{name}
                  </button>
                ))}
              {s.Files.filter(matches).map((p) => (
                <button
                  className="option"
                  key={p}
                  onClick={() => {
                    D("");
                    open(p);
                  }}
                >
                  <FileCode2 />
                  {p}
                </button>
              ))}
            </>
          )}
          {dialog === "discard" && (
            <>
              <p className="bubble">
                {edits.join(", ")} 파일의 저장하지 않은 수정을 모두 취소할까요?
              </p>
              <button className="btn" onClick={() => D("")}>
                돌아가기
              </button>{" "}
              <button
                className="primary"
                onClick={() => {
                  D("");
                  documents(
                    new Map(
                      [...docs].map(([p, d]) => [
                        p,
                        { ...d, text: normal(d.Base) },
                      ]),
                    ),
                  );
                  resetDoc(revision + 1);
                  E("");
                }}
              >
                모두 취소
              </button>
            </>
          )}
          {dialog === "files" && (
            <>
              {s.Files.map((p) => (
                <label key={p}>
                  <input
                    type="checkbox"
                    checked={selected.includes(p)}
                    disabled={p === file}
                    onChange={(e) =>
                      pick(
                        e.target.checked
                          ? [...picked, p]
                          : picked.filter((x) => x !== p),
                      )
                    }
                  />
                  {p}
                </label>
              ))}
              <button className="primary" onClick={() => D("")}>
                선택 완료
              </button>
            </>
          )}
          {(dialog === "feedback" || dialog === "repair") && (
            <>
              <p>원본과 제안을 다시 전송합니다. 기존 결정은 초기화됩니다.</p>
              <p>{s.Paths?.join(", ")}</p>
              <textarea
                autoFocus
                className="field"
                value={feedback}
                placeholder="수정할 부분을 알려주세요"
                onChange={(e) => F(e.target.value)}
              />
              <button
                className="primary"
                disabled={!feedback.trim()}
                onClick={() =>
                  run("rewrite", {
                    Text: feedback,
                    Choice: dialog === "repair" ? "repair" : "",
                  })
                }
              >
                재작성 요청
              </button>
            </>
          )}
          {dialog === "test" && (
            <>
              <p>
                디스크에 저장된 프로젝트 코드를 이 컴퓨터에서 실행합니다.
                신뢰하는 프로젝트에서만 실행하세요.
              </p>
              <pre className="bubble">{s.Test}</pre>
              <button className="primary" onClick={() => run("test")}>
                실행
              </button>
            </>
          )}
        </Dialog>
      )}
    </>
  );
}
function ReviewButtons({
  ide,
  run,
  busy,
  final,
  target,
  decision,
  all,
  kept,
  show,
}) {
  const back = useRef();
  useEffect(() => {
    if (final && !busy) back.current?.focus();
  }, [final, busy]);
  return (
    <>
      <button disabled={!!busy} className="btn" onClick={() => run("reject")}>
        폐기
      </button>
      {final ? (
        <>
          <button
            ref={back}
            className="btn"
            disabled={!!busy}
            onClick={() => run("back")}
          >
            이전
          </button>
          <button
            className="primary"
            disabled={!!busy || !ide.currentReport || !can("approve")}
            title={!can("approve") ? "승인 권한이 필요합니다" : undefined}
            onClick={ide.reviewSave}
          >
            <Check />
            승인 후 저장
          </button>
        </>
      ) : (
        <>
          <button
            className="btn"
            disabled={!!busy}
            onClick={() => show("feedback")}
          >
            재작성
          </button>
          <button
            aria-keyshortcuts="Alt+X"
            title="제외 (Alt+X)"
            aria-pressed={target?.Decision === "exclude"}
            disabled={!target || !!busy}
            className={"btn " + (target?.Decision === "exclude" ? "red" : "")}
            onClick={() => decision("exclude")}
          >
            제외
          </button>
          <button
            aria-keyshortcuts="Alt+K"
            title="포함 (Alt+K)"
            aria-pressed={target?.Decision === "keep"}
            disabled={!target || !!busy}
            className={"btn " + (target?.Decision === "keep" ? "green" : "")}
            onClick={() => decision("keep")}
          >
            포함
          </button>
          <button
            aria-keyshortcuts="Alt+Enter"
            title="최종 확인 (Alt+Enter)"
            disabled={!!busy || !all || !kept.length}
            className="primary"
            onClick={() => run("final")}
          >
            최종 확인
          </button>
        </>
      )}
    </>
  );
}
function Stream({ data }) {
  const rows = useMemo(() => {
    const old = lines(normal(data.Base)),
      updated = lines(normal(data.Text));
    let start = 0;
    while (start < updated.length && old[start] === updated[start]) start++;
    return [
      ...old.slice(0, start).map((value) => ({ value, type: "plain" })),
      ...old
        .slice(start, updated.length)
        .map((value) => ({ value, type: "del" })),
      ...updated.slice(start).map((value) => ({ value, type: "add" })),
    ];
  }, [data]);
  return <Editor path={data.Path} rows={rows} follow locked />;
}
createRoot(document.getElementById("root")).render(
  <Access>
    <App />
  </Access>,
);
