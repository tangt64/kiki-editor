import React, { useState, useMemo, useEffect, useRef } from "react";
import { createRoot } from "react-dom/client";
import Admin from "./admin";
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
import { Playground, Standalone, sendToBook } from "./playground";
import { readDraft, writeDraft } from "./local-session";
import { Revision } from "./revise";
import { PendingReview } from "./pending-review";
import { CodeHistory } from "./code-history";
import { Coach } from "./coach";
import { FlaskConical } from "lucide-react";
import { Studio } from "./studio";
import { Preview } from "./preview";
import { PanelsTopLeft } from "lucide-react";
import { Editor, ext, lines, diffRows } from "./editor";
import { useIDE } from "./ide";
import "./style.css";
import "./ide.css";
import { TerminalDock } from "./terminal";
import { useAudit } from "./audit";
import { Workspace } from "./workspace";
import { Projects } from "./projects";
import { FolderOpen, SquareTerminal } from "lucide-react";

import { localRecovery, rememberLocal } from "./local-session";
import {
  Access,
  SessionButton,
  key,
  shared,
  can,
  expire,
  prepareLocal,
  ConnectionError,
} from "./access";
async function call(Action, data = {}, signal) {
  if (Action === "state" && localRecovery) await prepareLocal();
  const token = key;
  const response = await fetch("/api", {
    method: "POST",
    headers: { "X-Kiki": token },
    body: JSON.stringify({ Action, ...data }),
    signal,
  });
  if (response.status === 401) expire(token);
  if (!response.ok)
    throw Error(
      response.status === 403
        ? shared
          ? "이 작업에 필요한 권한이 없습니다."
          : localRecovery
            ? "로컬 세션 인증이 필요합니다."
            : "세션 주소가 올바르지 않습니다. 터미널에 표시된 전체 주소를 여세요."
        : await response.text(),
    );
  if (Action === "state" && localRecovery) await rememberLocal(token);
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
    [designVersion, refreshDesign] = useState(0),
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
  const editRef = useRef(),
    playBook = useRef({}),
    playSelection = useRef(),
    historyEditor = useRef(),
    studio = useRef({ blocks: new Map() }),
    [cursor, point] = useState(null),
    [jumpPos, jumpTo] = useState(null);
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
  const [draftStatus, setDraftStatus] = useState(""),
    [conflicts, preserve] = useState([]),
    draftLoaded = useRef(false),
    hadDraft = useRef(false);
  useEffect(() => {
    if (
      !draftLoaded.current ||
      !s ||
      pending ||
      waiting ||
      s.ReadOnly ||
      (!edits.length && !hadDraft.current)
    )
      return;
    hadDraft.current = !!edits.length;
    const files = edits.map((path) => ({ path, ...docs.get(path) }));
    setDraftStatus("초안 보관 중");
    writeDraft(
      "files",
      files.length || conflicts.length
        ? { file, files: [...files, ...conflicts] }
        : null,
    ).then(setDraftStatus);
  }, [docs, file, conflicts]);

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
      if (!studio.current.loaded) {
        const saved = await readDraft("studio");
        Object.assign(studio.current, saved, { loaded: true });
      }
      if (!playBook.current.slots)
        Object.assign(playBook.current, (await readDraft("play")) || {});
      if (
        !next.Review?.length &&
        !next.Busy &&
        !next.ReadOnly &&
        !(next.Plan?.length > next.Step)
      ) {
        const data = await readDraft("files");
        const restored = new Map(),
          stale = [];
        for (const d of data?.files || []) {
          let base;
          try {
            if (next.Files.includes(d.path))
              base = await call("read", { Path: d.path });
          } catch {}
          if (base && base.Base === d.Base && !d.conflict)
            restored.set(d.path, { ...base, text: d.text });
          else stale.push({ ...d, conflict: true });
        }
        preserve(stale);
        draftLoaded.current = true;
        if (restored.size) {
          state(next);
          documents(restored);
          current(
            restored.has(data.file) ? data.file : restored.keys().next().value,
          );
          resetDoc((n) => n + 1);
          return;
        }
      } else if (!next.Busy) draftLoaded.current = true;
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
      if (
        dialog === "revise" ||
        dialog === "studio" ||
        dialog === "play" ||
        document.querySelector("dialog.coach[open]")
      )
        return;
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
      if (action === "edit" && next.Review?.length) {
        const submitted = new Set(next.Review.map((d) => d.Path));
        const remaining = edits
          .filter((path) => !submitted.has(path))
          .map((path) => ({ path, ...docs.get(path) }));
        hadDraft.current = !!remaining.length;
        await writeDraft(
          "files",
          conflicts.length || remaining.length
            ? { file, files: [...remaining, ...conflicts] }
            : null,
        ).then(setDraftStatus);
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
    return error ? (
      <ConnectionError error={error} retry={() => load()} />
    ) : (
      <div className="chat">로컬 세션을 여는 중…</div>
    );
  const previewable =
    !!doc && (["html", "css"].includes(ide.lang) || /\.svg$/i.test(file));
  const preview = [
    "HTML/CSS 미리보기",
    () => {
      point(null);
      O({ html: true });
    },
    !!busy || !previewable,
  ];
  const restore = [
    "체크포인트 복원",
    () => run("restore"),
    !s.Checkpoint || locked || edits.length,
  ];
  const test = [
    "테스트 실행",
    () => show("test"),
    !s.Test || pending || !!busy || edits.length,
  ];
  function studioApply(path, d, text, send) {
    if (locked) return;
    D("");
    O(null);
    if (send) {
      run("edit", { Changes: [{ Path: path, Base: d.Base, Text: text }] });
      return;
    }
    documents(new Map(docs).set(path, { ...d, text }));
    choose(path);
    if (output?.html && path === file) O({ html: true });
    resetDoc((n) => n + 1);
  }
  const commands = [
    [
      "후보 직접 수정",
      () => show("revise"),
      !proposal || !!busy || s.Busy || s.ReadOnly || !can("propose"),
    ],
    ["Playground · 코드 실험", () => show("play"), locked],
    ["프로젝트 및 Git", () => show("projects"), !!busy || s.ReadOnly],
    ["파일 저장소 · 생성 및 업로드", () => show("storage"), !!s.Remote || locked],
    ["변경 검토", manual, !edits.length || locked],
    restore,
    test,
    preview,
    [
      "KIKI Studio · 화면 조립 / SVG 도형 / 순서도",
      () => show("studio"),
      !doc || locked,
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
          {document.documentElement.hasAttribute("data-beta") && (
            <small className="yellow" style={{ fontSize: 12, whiteSpace: "nowrap" }}>데모용</small>
          )}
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
            {s.Project} {s.StorageLimit>0 && <span title="개인 저장소 · 마지막 조회 기준"> · {(s.StorageUsed/1048576).toFixed(2)} / {s.StorageLimit/1048576} MiB</span>} {s.ReadOnly && " · 읽기 전용"}{" "}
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
          {conflicts.length > 0 && (
            <div className="notice row">
              <span className="grow cut">
                원본 변경 · 충돌 초안 {conflicts[0].path}
              </span>
              <button
                className="btn"
                onClick={() => {
                  const a = document.createElement("a");
                  a.href = URL.createObjectURL(
                    new Blob([conflicts[0].text], { type: "text/plain" }),
                  );
                  a.download = basename(conflicts[0].path) + ".draft.txt";
                  a.click();
                  setTimeout(() => URL.revokeObjectURL(a.href), 2000);
                }}
              >
                초안 받기
              </button>
              <button
                className="btn"
                onClick={() => {
                  if (confirm("충돌 초안을 삭제할까요?")) {
                    hadDraft.current = true;
                    preserve(conflicts.slice(1));
                  }
                }}
              >
                초안 삭제
              </button>
            </div>
          )}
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
            {doc && !s.ReadOnly && !s.Remote && can("propose") && (
              <CodeHistory
                key={file + ":" + s.Version}
                {...{ file, doc, call, focus, pending }}
                openFile={open}
                propose={!edits.length && !conflicts.length && !final && (!pending || s.Paths?.length===1) ? run : null}
                state={s}
                selection={playSelection}
                editorView={historyEditor}
                dirty={dirty(file)}
                disabled={!!busy || s.Busy}
                jump={(Line) => jumpTo({
                  file, Line, Column: 1, history: s.Version, previous: ide.editorProps.loc,
                })}
              />
            )}
            {proposal && (
              <button
                className="studioOpen"
                disabled={!!busy || s.Busy || s.ReadOnly || !can("propose")}
                onClick={() => show("revise")}
              >
                후보 직접 수정
              </button>
            )}
            {doc && !pending && (
              <Coach
                key={file}
                state={s}
                call={call}
                selection={playSelection}
                lang={ide.lang}
                disabled={locked}
                label="선택 영역 변경 검토"
                apply={
                  !edits.length && can("propose")
                    ? ({ from, to }, answer) =>
                        studioApply(
                          file,
                          doc,
                          doc.text.slice(0, from) + answer + doc.text.slice(to),
                          true,
                        )
                    : null
                }
              />
            )}
            {!pending && (
              <button
                className="studioOpen"
                title="Playground"
                aria-label="Playground"
                disabled={locked}
                onClick={() => show("play")}
              >
                <FlaskConical />
                Play
              </button>
            )}
            {doc && (
              <button
                className="studioOpen"
                aria-label="KIKI Studio"
                title="화면 조립 · SVG 도형 · 순서도"
                disabled={locked}
                onClick={() => show("studio")}
              >
                <PanelsTopLeft />
                Studio
              </button>
            )}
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
                cursor={output?.html ? point : null}
                selectionRef={playSelection}
                editorView={historyEditor}
                editRef={editRef}
                loc={
                  jumpPos?.file === file &&
                  jumpPos.previous === ide.editorProps.loc &&
                  (output?.html || jumpPos.history === s.Version)
                    ? jumpPos
                    : ide.editorProps.loc
                }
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
            {output?.html && previewable && (
              <Preview
                key={file}
                {...{ file, doc, docs, review, call, cursor, editRef, locked }}
                lang={/\.svg$/i.test(file) ? "svg" : ide.lang}
                files={s.Files}
                close={() => O(null)}
                jump={(offset) => {
                  const prefix = doc.text.slice(0, offset);
                  point(offset);
                  jumpTo({
                    file,
                    previous: ide.editorProps.loc,
                    Line: prefix.split("\n").length,
                    Column: offset - prefix.lastIndexOf("\n"),
                  });
                }}
              />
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
              {((!shared&&!s.Remote&&!s.ReadOnly&&!s.Beta)||s.SharedPythonSuite)&&s.Files?.length>0&&<PendingReview
               {...{s,call,rules,state}} block={target} setBusy={B} revise={()=>{move(target);show("revise")}} dirty={!!(edits.length||conflicts.length)} busy={busy}
               restore={async (criteria)=>{if(criteria===null){state(await call("state"));return}setRules(criteria);await load(file)}}
               compare={()=>show("projects")}
               questions={()=>window.dispatchEvent(new Event("kiki-open-questions"))}
              />}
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
        {!preview[2] && (
          <Icon
            label="HTML/CSS 미리보기"
            disabled={preview[2]}
            onClick={preview[1]}
          >
            <Monitor />
          </Icon>
        )}
        {s.Checkpoint && (
          <Icon
            label="체크포인트 복원"
            disabled={!!restore[2]}
            onClick={restore[1]}
          >
            <RotateCcw />
          </Icon>
        )}
        {s.Test && (
          <Icon label="테스트 실행" disabled={!!test[2]} onClick={test[1]}>
            <Play />
          </Icon>
        )}
        {draftStatus && <small role="status">{draftStatus}</small>}
        <span className={locked ? "yellow" : ""}>●　{label}</span>
      </footer>
      {ide.popup}
      {dialog === "revise" && proposal && (
        <Revision
          proposal={proposal}
          s={s}
          ide={ide}
          busy={busy}
          call={call}
          close={() => D("")}
          done={(next) => {
            D("");
            O(null);
            E("");
            apply(next);
          }}
        />
      )}
      {dialog === "studio" && doc && (
        <Studio
          key={designVersion}
          restore={data=>{
            studio.current={...data,blocks:new Map(),loaded:true};
            refreshDesign(n=>n+1);
          }}
          state={s}
          dirty={!!edits.length}
          {...{ file, doc, docs, call, locked }}
          files={s.Files}
          book={studio.current}
          close={() => D("")}
          play={(value) => {
            if (sendToBook(playBook.current, value)) show("play");
          }}
          apply={studioApply}
        />
      )}
      {dialog === "play" && (
        <Playground
          book={playBook.current}
          call={call}
          state={s}
          close={() => D("")}
          blocked={(shared && !s.PreviewRun) || s.Remote || locked}
          source={
            doc && {
              file,
              lang: /\.svg$/i.test(file) ? "svg" : ide.lang,
              text: playSelection.current?.() || doc.text,
            }
          }
          review={
            doc && !edits.length && !locked
              ? (text) => studioApply(file, doc, text, true)
              : null
          }
        />
      )}
      {dialog &&
        dialog !== "revise" &&
        dialog !== "play" &&
        dialog !== "studio" &&
        !ide.popup && (
          <Dialog close={() => D("")}>
            <div className="row">
              <b>
                {
                  {
                    discard: "직접 수정한 내용 폐기",
                    search: "파일 및 명령 검색",
                    projects: "프로젝트 및 Git",
                    storage: "프로젝트 및 Git",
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
            {(dialog === "projects" || dialog === "storage") && (
              <Projects
                storage={dialog==="storage"}
                s={s}
                call={call}
                dirty={!!edits.length}
                rules={rules}
                setRules={setRules}
                refresh={(preferred) => load(preferred || file)}
                review={(change)=>run("edit",{Changes:[change]})}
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
                  {edits.join(", ")} 파일의 저장하지 않은 수정을 모두
                  취소할까요?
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
  document.documentElement.hasAttribute("data-trial") && location.hash === "#admin" ? <Admin /> :
  document.documentElement.hasAttribute("data-playground") ? (
    <Standalone call={call} />
  ) : (
    <Access>
      <App />
    </Access>
  ),
);
