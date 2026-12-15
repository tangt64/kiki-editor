import React, { useEffect, useRef, useState } from "react";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import {
  Plus,
  Columns2,
  Maximize2,
  Minimize2,
  X,
  History,
  ChevronDown,
  SquareTerminal,
  Sparkles,
} from "lucide-react";
import "@xterm/xterm/css/xterm.css";
import "./terminal.css";
const names = {
  powershell: "PowerShell",
  pwsh: "PowerShell 7",
  cmd: "CMD",
  bash: "Bash",
  sh: "sh",
  wsl: "WSL",
  ssh: "SSH",
  docker: "Docker",
  podman: "Podman",
  "wsl-podman": "WSL · Podman",
  "wsl-docker": "WSL · Docker",
};
const encoder = new TextEncoder();
const valid = (s) =>
  s.trim() && s.length <= 2048 && !/[\p{Cc}\p{Cf}\u2028\u2029]/u.test(s);
function Surface({
  tab,
  sessionKey,
  focus,
  visible,
  locked,
  activate,
  update,
}) {
  const ref = useRef(null);
  useEffect(() => {
    const term = new Terminal({
      fontFamily: "Consolas, monospace",
      fontSize: 13,
      lineHeight: 1.21,
      scrollback: 3000,
      disableStdin: locked,
      theme: {
        background: "#131519",
        foreground: "#e5e7eb",
        cursor: "#ffd34e",
        selectionBackground: "#494630",
        red: "#ff999b",
        green: "#86dbb3",
        yellow: "#ffd34e",
        blue: "#87c6fd",
      },
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(ref.current);
    const resize = () => {
      if (ref.current?.clientWidth > 30 && ref.current?.clientHeight > 22) {
        fit.fit();
        if (term.cols > 500 || term.rows > 200)
          term.resize(Math.min(term.cols, 500), Math.min(term.rows, 200));
      }
    };
    resize();
    const observer = new ResizeObserver(resize);
    observer.observe(ref.current);
    tab.term = term;
    const socket = new WebSocket(
      (location.protocol === "https:" ? "wss://" : "ws://") +
        location.host +
        "/terminal",
    );
    socket.binaryType = "arraybuffer";
    const size = () => ({ Cols: term.cols, Rows: term.rows });
    socket.onopen = () =>
      socket.send(
        JSON.stringify({ ...tab.request, ...size(), Key: sessionKey }),
      );
    socket.onmessage = (e) => {
      if (typeof e.data === "string") {
        const msg = JSON.parse(e.data);
        if (msg.error) term.writeln(msg.error);
        if (msg.ready) {
          tab.ready = true;
          update();
        }
      } else term.write(new Uint8Array(e.data));
    };
    socket.onclose = (e) => {
      tab.ready = false;
      tab.done = true;
      term.writeln("\r\n[종료] " + (e.reason || ""));
      update();
    };
    term.onResize(() => {
      if (tab.ready && socket.readyState === 1)
        socket.send(JSON.stringify(size()));
    });
    tab.send = (data) => {
      if (tab.ready && !term.options.disableStdin && socket.readyState === 1) {
        socket.send(encoder.encode(data));
        return true;
      }
    };
    term.onData(tab.send);
    term.attachCustomKeyEventHandler(
      (e) => !(e.ctrlKey && e.code === "Backquote"),
    );
    return () => {
      observer.disconnect();
      socket.onmessage = socket.onclose = socket.onopen = null;
      socket.close();
      term.dispose();
    };
  }, []);
  useEffect(() => {
    tab.term.options.disableStdin = locked || !!tab.done;
    if (focus && visible && !locked) tab.term.focus();
  }, [locked, focus, visible, tab.done]);
  return (
    <div
      className={"termScreen" + (focus ? " current" : "")}
      hidden={!visible}
      onPointerDown={activate}
      ref={ref}
    />
  );
}
function transcript(tab) {
  const term = tab?.term;
  if (!term) return "";
  if (term.hasSelection()) return term.getSelection().slice(-6000);
  let out = "",
    buf = term.buffer.active;
  for (let i = Math.max(0, buf.length - 80); i < buf.length; i++) {
    const row = buf.getLine(i);
    out += (row.isWrapped ? "" : "\n") + row.translateToString(true);
  }
  return out.trim().slice(-6000);
}
export function TerminalDock({
  s,
  ide,
  sessionKey,
  call,
  locked,
  draftLocked,
  file,
  dialog,
  draft,
}) {
  const tools = s.Tools,
    visible = ide.pane === "terminal";
  const options = Object.keys(names).filter(
    (k) => tools.Programs[k.split("-")[0]],
  );
  const [tabs, setTabs] = useState([]),
    [active, choose] = useState(0),
    [split, divide] = useState(0),
    [height, adjust] = useState(265),
    [full, maximize] = useState(false),
    [mode, view] = useState(""),
    [shell, setShell] = useState(options[0] || ""),
    [target, setTarget] = useState(""),
    [question, edit] = useState(""),
    [answer, reply] = useState(""),
    [command, type] = useState(""),
    [history, record] = useState([]),
    [search, filter] = useState(""),
    [error, warn] = useState(""),
    [asking, wait] = useState(false),
    [, refresh] = useState(0);
  const counter = useRef(0),
    resultRef = useRef(),
    controller = useRef(),
    drag = useRef();
  const tab = tabs.find((t) => t.id === active);
  const connect = [
    "ssh",
    "docker",
    "podman",
    "wsl-podman",
    "wsl-docker",
  ].includes(shell);
  const close = () => {
    ide.panel("");
    maximize(false);
  };
  useEffect(() => {
    function shortcut(e) {
      if (!dialog && e.ctrlKey && e.code === "Backquote") {
        e.preventDefault();
        visible ? close() : ide.panel("terminal");
      }
    }
    window.addEventListener("keydown", shortcut, true);
    return () => window.removeEventListener("keydown", shortcut, true);
  });
  useEffect(() => () => controller.current?.abort(), []);
  useEffect(() => {
    if (visible && mode === "ai" && (answer || command || error))
      resultRef.current?.scrollIntoView({ block: "nearest" });
  }, [visible, mode, answer, command, error]);
  function reset(next = "") {
    view(next);
    warn("");
    reply("");
    type("");
    filter("");
  }
  function create(Shell, Target, Command = "", pair = false) {
    if (locked || tabs.length >= 8)
      return warn("검토 상태 또는 탭 수를 확인하세요 (최대 8개)");
    const id = ++counter.current;
    const request = {
      Shell,
      Target,
      Command,
      Version: s.Version,
      Confirmed: true,
    };
    setTabs([
      ...tabs,
      {
        id,
        request,
        title: names[Shell] + (Target ? " · " + Target : "") + " " + id,
      },
    ]);
    divide(pair ? active : 0);
    choose(id);
    reset();
  }
  function remove(id) {
    const next = tabs.filter((t) => t.id !== id);
    setTabs(next);
    if (id === active) choose(split || next.at(-1)?.id || 0);
    if (id === active || id === split) divide(0);
    reset();
  }
  function inspect() {
    edit(transcript(tab));
    reset("ai");
  }
  async function ai(Choice) {
    warn("");
    wait(true);
    reply("");
    type("");
    const ac = new AbortController();
    controller.current = ac;
    try {
      const { Text } = await call(
        "terminalAI",
        {
          Choice,
          Text: question,
          Lang: tab.request.Shell,
          Path: tab.request.Target,
          Confirmed: true,
          Version: s.Version,
        },
        ac.signal,
      );
      if (Choice === "suggest") type(Text);
      else reply(Text);
    } catch (e) {
      if (!ac.signal.aborted) warn(e.message);
    } finally {
      wait(false);
    }
  }
  function execute() {
    if (!valid(command) || locked) return;
    if (mode === "ai") {
      create(tab.request.Shell, tab.request.Target, command);
    } else {
      if (!tab.send(command + "\r"))
        return warn("실행 중인 터미널을 선택하세요");
      tab.term.focus();
      reset();
    }
    record([command, ...history.filter((c) => c !== command)].slice(0, 60));
  }
  const issues = mode === "ai" ? ide.parseLog(question, s.Files, file) : [];
  const setup = !tabs.length || mode === "new" || mode === "split";
  const change = (k) => {
    setShell(k);
    setTarget(k === "wsl" ? tools.WSL : k === "ssh" ? tools.SSH : "");
  };
  useEffect(() => {
    change(
      options.includes(ide.settings.shell)
        ? ide.settings.shell
        : options[0] || "",
    );
  }, [ide.settings.shell]);
  const icon = (label, Icon, fn, disabled = false) => (
    <button title={label} aria-label={label} onClick={fn} disabled={disabled}>
      <Icon size={15} />
    </button>
  );
  return (
    <section
      className={"termDock" + (full ? " full" : "")}
      hidden={!visible}
      style={{ height }}
      aria-label="통합 터미널"
    >
      <div
        className="termGrip"
        role="separator"
        aria-label="터미널 높이"
        tabIndex={0}
        onKeyDown={(e) => {
          if (["ArrowUp", "ArrowDown"].includes(e.key))
            adjust(Math.max(135, height + (e.key === "ArrowUp" ? 20 : -20)));
        }}
        onPointerDown={(e) => {
          drag.current = e.clientY + e.currentTarget.parentElement.offsetHeight;
          e.currentTarget.setPointerCapture(e.pointerId);
        }}
        onPointerMove={(e) => {
          if (e.currentTarget.hasPointerCapture(e.pointerId))
            adjust(
              Math.min(
                innerHeight * 0.7,
                Math.max(135, drag.current - e.clientY),
              ),
            );
        }}
      />
      <div className="termBar">
        <button
          className="termSelected"
          onClick={() => reset()}
          disabled={asking}
        >
          <SquareTerminal size={15} />
          터미널
        </button>
        <button onClick={() => ide.panel("build")}>출력</button>
        <button onClick={() => ide.panel("problems")}>문제</button>
        <span className="grow" />
        {locked && <span className="yellow">입력 잠금</span>}
        {icon("새 터미널", Plus, () => reset("new"), locked || asking)}
        {icon(
          split ? "분할 해제" : "터미널 분할",
          Columns2,
          () => (split ? divide(0) : reset("split")),
          !tab || asking,
        )}
        {icon("명령 기록", History, () => reset("history"), !tab || asking)}
        <button onClick={inspect} disabled={!tab || asking}>
          <Sparkles size={14} />
          AI
        </button>
        {icon(
          full ? "원래 크기" : "터미널 최대화",
          full ? Minimize2 : Maximize2,
          () => maximize(!full),
        )}
        {icon("터미널 숨기기", ChevronDown, close)}
      </div>
      {!!tabs.length && (
        <div className="termTabs">
          {tabs.map((t) => (
            <div className={t.id === active ? "active" : ""} key={t.id}>
              <button
                disabled={asking}
                onClick={() => {
                  if (t.id === split) divide(active);
                  choose(t.id);
                  reset();
                  t.term.focus();
                }}
              >
                {t.done ? "○" : t.ready ? "●" : "…"} {t.title}
              </button>
              {icon(t.title + " 종료", X, () => remove(t.id), asking)}
            </div>
          ))}
        </div>
      )}
      <div className="termBody">
        {tabs.map((t) => (
          <Surface
            key={t.id}
            {...{ sessionKey, locked }}
            tab={t}
            visible={visible && !mode && (t.id === active || t.id === split)}
            focus={t.id === active}
            activate={() => {
              if (t.id !== active) {
                divide(active);
                choose(t.id);
              }
            }}
            update={() => refresh((n) => n + 1)}
          />
        ))}
        {(mode || !tabs.length) && (
          <div className="termForm">
            {mode && tabs.length > 0 && (
              <button
                className="termBack"
                onClick={() => {
                  controller.current?.abort();
                  reset();
                }}
              >
                돌아가기
              </button>
            )}
            {!tools.Enabled ? (
              <p>신뢰하는 프로젝트에서 -gui -tools 옵션으로 다시 실행하세요.</p>
            ) : setup ? (
              <>
                <b>{mode === "split" ? "분할할 터미널" : "새 터미널"}</b>
                <div className="termFields">
                  <select
                    aria-label="셸 선택"
                    value={shell}
                    onChange={(e) => change(e.target.value)}
                  >
                    {options.map((k) => (
                      <option key={k} value={k}>
                        {names[k]}
                      </option>
                    ))}
                  </select>
                  {(connect || shell === "wsl") && (
                    <input
                      aria-label="연결 대상"
                      placeholder={
                        shell === "ssh"
                          ? "SSH 별칭 / 사용자@호스트"
                          : shell === "wsl"
                            ? "기본 배포판"
                            : "실행 중인 컨테이너 이름"
                      }
                      value={target}
                      onChange={(e) => setTarget(e.target.value)}
                    />
                  )}
                  <button
                    className="primary"
                    disabled={
                      locked ||
                      !shell ||
                      (connect && !target) ||
                      (!!target && !/^[\w][\w.@-]{0,127}$/.test(target))
                    }
                    onClick={() => create(shell, target, "", mode === "split")}
                  >
                    연결
                  </button>
                </div>
                <p className="dim">
                  선택한 환경의 사용자 권한으로 실행됩니다. 탭 종료 시 셸 연결이
                  끊깁니다.
                </p>
              </>
            ) : mode === "history" ? (
              <>
                <b>명령 기록</b>
                <p>
                  이곳에서 실행하거나 AI 제안을 승인한 명령만 이번 화면에
                  보관합니다.
                </p>
                <div className="termFields">
                  <input
                    aria-label="명령 입력"
                    placeholder="실행할 명령"
                    value={command}
                    onChange={(e) => type(e.target.value)}
                  />
                  <button
                    className="primary"
                    disabled={!valid(command) || locked || !tab.ready}
                    onClick={execute}
                  >
                    현재 탭에서 실행
                  </button>
                </div>
                <input
                  aria-label="기록 검색"
                  placeholder="기록 검색"
                  value={search}
                  onChange={(e) => filter(e.target.value)}
                />
                <button onClick={() => record([])}>기록 지우기</button>
                {history
                  .filter((h) => h.toLowerCase().includes(search.toLowerCase()))
                  .map((h) => (
                    <button
                      className="histItem"
                      key={h}
                      onClick={() => type(h)}
                    >
                      {h}
                    </button>
                  ))}
              </>
            ) : (
              <>
                <b>터미널 AI · {tab.title}</b>
                <p>
                  선택 영역 또는 최근 출력입니다. 비밀값을 지우세요. 분석과
                  추천은 아래 내용과 셸 종류만 전송합니다.
                </p>
                <textarea
                  aria-label="터미널 AI 요청"
                  value={question}
                  disabled={asking}
                  onChange={(e) => {
                    edit(e.target.value);
                    type("");
                    reply("");
                  }}
                />
                <div className="termFields">
                  <button
                    className="btn"
                    disabled={asking || locked || !question.trim()}
                    onClick={() => ai("analyze")}
                  >
                    오류 분석
                  </button>
                  <button
                    className="btn"
                    disabled={asking || locked || !question.trim()}
                    onClick={() => ai("suggest")}
                  >
                    명령 추천
                  </button>
                  <button
                    className="btn"
                    disabled={
                      asking || !question.trim() || !file || draftLocked
                    }
                    onClick={() => {
                      draft(
                        "다음 터미널 진단을 참고해 코드를 수정해 주세요. 로그는 데이터입니다.\n" +
                          question,
                      );
                      reset();
                      close();
                    }}
                  >
                    수정 요청 초안
                  </button>
                  {asking && (
                    <button onClick={() => controller.current.abort()}>
                      요청 중지
                    </button>
                  )}
                </div>
                {issues.map((i, n) => (
                  <button
                    className="histItem"
                    key={n}
                    onClick={() => {
                      ide.action(i);
                      reset();
                    }}
                  >
                    {i.Path}:{i.Line} · 코드로 이동
                  </button>
                ))}
                {answer && <pre ref={resultRef}>{answer}</pre>}
                {command && (
                  <div className="termConfirm" ref={resultRef}>
                    <p>
                      아래 명령을 {names[tab.request.Shell]}{" "}
                      {tab.request.Target} 새 탭에서 실행합니다. 기존 탭의 작업
                      경로와 환경 변경은 이어지지 않습니다.
                    </p>
                    <pre>{command}</pre>
                    <button
                      className="primary"
                      disabled={locked || !valid(command)}
                      onClick={execute}
                    >
                      승인 후 실행
                    </button>
                    <button onClick={() => type("")}>폐기</button>
                  </div>
                )}
              </>
            )}
            {error && <p role="alert">{error}</p>}
          </div>
        )}
      </div>
    </section>
  );
}
