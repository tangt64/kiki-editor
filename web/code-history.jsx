import React, { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import {
  ArrowUp,
  GitBranch,
  MessagesSquare,
  RefreshCw,
  Sparkles,
  Trash2,
  X,
} from "lucide-react";
import { can } from "./access";
import { showHistoryLinks } from "./history-links";
import "./code-history.css";

function savedTime(time) {
  return new Date(time).toLocaleString("ko-KR", {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function DiffLines({ text, added }) {
  if (!text) return null;
  return text
    .replace(/\n$/, "")
    .split("\n")
    .map((line, i) => (
      <div key={i} className={added ? "added" : "removed"}>
        <span>{added ? "+" : "−"}</span>
        {line}
      </div>
    ));
}

function Timeline({ thread, pending }) {
  const rows = [
    ...(thread.Events || []),
    ...(thread.Turns || []).map((t) => ({
      At: t.At,
      Label: "질문 · " + t.Question,
    })),
    ...(!pending
      ? [
          {
            At: thread.SavedAt,
            Label: thread.Imported ? "백업에 기록된 저장 시점" : "승인 저장",
          },
        ]
      : []),
  ].sort((a, b) => Date.parse(a.At) - Date.parse(b.At));
  return (
    <details className="historyTimeline">
      <summary>타임라인 · {rows.length}건</summary>
      {rows.map((e, i) => (
        <div key={i}>
          <time>{savedTime(e.At)}</time>
          <span>{e.Label}</span>
        </div>
      ))}
    </details>
  );
}

export function CodeHistory({
  propose,
  openFile,
  file,
  doc,
  state,
  call,
  pending,
  focus,
  selection,
  editorView,
  dirty,
  disabled,
  jump,
}) {
  const box = useRef(),
    request = useRef(),
    messages = useRef();
  const [view, setView] = useState(null);
  const [selected, select] = useState("");
  const [level, setLevel] = useState("중급");
  const [question, ask] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [mode, show] = useState("file");
  const [query, search] = useState("");
  const [found, results] = useState([]);
  const [notice, inform] = useState("");
  const project = mode === "search";
  const threads = project ? found : view?.Threads || [];
  const thread = threads.find((t) => t.ID === selected) || threads[0];
  const turns = thread?.Turns || [];
  const linked = thread?.Matches && !dirty && !!thread.After;
  const [markers, setMarkers] = useState([]);
  const openRef = useRef();
  openRef.current = open;
  const lastDisplay = useRef({});
  const [epoch, bump] = useState(0);
  useEffect(() => {
    function onFocus() {
      if (!box.current?.open) bump((value) => value + 1);
    }
    function onShortcut(event) {
      if (
        !disabled &&
        event.ctrlKey &&
        event.shiftKey &&
        event.code === "KeyH" &&
        !event.repeat &&
        !event.isComposing &&
        !document.querySelector("dialog[open]")
      ) {
        event.preventDefault();
        openRef.current();
      }
    }
    function onQuestions(){if(!disabled&&!document.querySelector("dialog[open]"))openRef.current()}
    window.addEventListener("kiki-open-questions", onQuestions);
    window.addEventListener("focus", onFocus);
    window.addEventListener("keydown", onShortcut);
    return () => {
      window.removeEventListener("kiki-open-questions",onQuestions);
      window.removeEventListener("focus", onFocus);
      window.removeEventListener("keydown", onShortcut);
    };
  }, [disabled]);
  useEffect(() => {
    if (pending || dirty || disabled) return;
    const controller = new AbortController();
    call(
      "codeHistory",
      {
        Version: state.Version,
        Path: file,
        Choice: "markers",
        Text: doc.Base,
      },
      controller.signal,
    )
      .then((rows) => {
        if (!controller.signal.aborted) setMarkers(rows || []);
      })
      .catch(() => {});
    return () => controller.abort();
  }, [pending, dirty, disabled, state.Version, file, doc.Base, call, epoch]);
  useEffect(() => {
    const editor = editorView.current;
    if (pending || dirty || disabled || !editor) return;
    if (
      editor === lastDisplay.current.editor &&
      markers === lastDisplay.current.markers
    )
      return;
    lastDisplay.current = { editor, markers };
    showHistoryLinks(editor, markers, (id) => openRef.current(id));
  });

  useEffect(() => () => request.current?.abort(), []);
  useEffect(() => {
    if (messages.current)
      messages.current.scrollTop = messages.current.scrollHeight;
  }, [thread?.ID, turns.length]);

  async function perform(choice, data, apply) {
    const controller = new AbortController();
    request.current = controller;
    setBusy(true);
    setError("");
    try {
      const result = await call(
        "codeHistory",
        {
          Version: state.Version,
          Path: file,
          Choice: choice,
          Confirmed: choice !== "list",
          ID: thread?.Block,
          Thread: thread?.ID,
          ThreadRevision: thread?.Revision,
          ...data,
        },
        controller.signal,
      );
      if (!controller.signal.aborted) apply(result);
    } catch (err) {
      if (!controller.signal.aborted) setError(err.message);
    } finally {
      if (request.current === controller) setBusy(false);
    }
  }

  function open(markerID) {
    show("file");
    search("");
    results([]);
    inform("");
    const from = selection.current?.(true)?.from || 0;
    const line = doc.text.slice(0, from).split("\n").length;
    ask("");
    setView(null);
    if (!box.current.open) box.current.showModal();
    perform("list", { Text: doc.Base }, (result) => {
      const match = markerID
        ? result.Threads?.find((t) => t.ID === markerID)
        : result.Threads?.find((t) =>
            pending
              ? t.Block === focus
              : !dirty &&
                t.Matches &&
                t.After &&
                line >= t.CurrentLine &&
                line <
                  t.CurrentLine + t.After.replace(/\n$/, "").split("\n").length,
          );
      setLevel(result.Level || "중급");
      select(match?.ID || "");
      setView(result);
    });
  }

  function close() {
    request.current?.abort();
    box.current.close();
    setView(null);
  }

  function send() {
    if (!question.trim() || busy) return;
    perform("ask", { Text: question.trim(), Lang: level }, (updated) => {
      setView({
        ...view,
        Threads: threads.map((t) =>
          t.ID === updated.ID
            ? { ...updated, Matches: t.Matches, CurrentLine: t.CurrentLine }
            : t,
        ),
      });
      setMarkers(
        markers.map((m) =>
          m.ID === updated.ID ? { ...m, Questions: updated.Turns.length } : m,
        ),
      );
      ask("");
    });
  }

  function refresh(message) {
    perform("list", { Text: doc.Base }, (result) => {
      setView(result);
      setMarkers(
        (result.Threads || [])
          .filter((t) => t.Matches)
          .map((t) => ({
            ID: t.ID,
            Line: t.CurrentLine,
            Questions: t.Turns?.length || 0,
          })),
      );
      inform(message);
      results([]);
      const same = result.Threads?.some((t) => t.ID === thread?.ID);
      select(same ? thread.ID : "");
      if (!same) ask("");
      if (!question) setLevel(result.Level || "중급");
    });
  }

  function proposeChange() {
    const text = question.trim();
    if (!text || !propose || busy) return;
    if (
      !confirm(
        file +
          " 파일 전체" +
          (pending ? "와 현재 후보" : "") +
          ", 최근 문답 " +
          Math.min(3, turns.length) +
          "개와 요청을 모델에 보낼까요? 새 변경은 다시 검토해야 합니다.",
      )
    )
      return;
    close();
    propose(pending ? "rewrite" : "ask", {
      Choice: "conversation",
      Path: file,
      Paths: [file],
      Bases: { [file]: doc.Base },
      ID: thread.Block,
      Thread: thread.ID,
      ThreadRevision: thread.Revision,
      Confirmed: true,
      Text: text,
    });
  }

  function find() {
    perform("search", { Text: query.trim() }, (rows) => {
      results(rows || []);
      select("");
    });
  }

  function backup() {
    if (
      !confirm(
        "현재 프로젝트의 접근 가능한 코드와 문답이 평문 JSON으로 저장됩니다. 내보낼까요?",
      )
    )
      return;
    perform("export", {}, (data) => {
      const a = document.createElement("a");
      a.href = URL.createObjectURL(
        new Blob([JSON.stringify(data)], { type: "application/json" }),
      );
      a.download = "kiki-history.json";
      a.click();
      setTimeout(() => URL.revokeObjectURL(a.href), 1000);
      inform((data.Threads?.length || 0) + "건을 내보냈습니다.");
    });
  }

  async function restore(e) {
    const input = e.target.files[0];
    e.target.value = "";
    if (!input) return;
    try {
      if (input.size > 7 * 1024 * 1024) throw Error();
      const data = JSON.parse(await input.text());
      if (!Array.isArray(data?.Threads) || !data.Threads.length) throw Error();
      if (
        confirm(
          "현재 프로젝트에 " +
            data.Threads.length +
            "건을 가져올까요? 중복·만료 기록은 건너뜁니다. 코드와 승인 상태는 바뀌지 않습니다.",
        )
      ) {
        perform("import", { Backup: data }, (n) =>
          refresh(n + "건을 가져왔습니다."),
        );
      }
    } catch {
      setError("7 MiB 이하의 KIKI 이력 백업 JSON을 선택하세요.");
    }
  }

  function remove() {
    if (!confirm("이 변경 블록의 질문과 답변을 모두 삭제할까요?")) return;
    perform("delete", {}, () => {
      setMarkers(markers.filter((m) => m.ID !== thread.ID));
      setView({ ...view, Threads: threads.filter((t) => t.ID !== thread.ID) });
      ask("");
    });
  }

  return (
    <>
      <button
        className="studioOpen"
        disabled={disabled}
        onClick={() => open()}
        aria-label="AI 코드 이력"
        title="AI 코드 이력 (Ctrl+Shift+H)"
      >
        <MessagesSquare size={15} />
        {pending ? "AI 질문" : "AI 이력"}
      </button>
      {createPortal(
        <dialog
          ref={box}
          className="codeHistory"
          aria-label="AI 코드 이력"
          onCancel={(e) => {
            e.preventDefault();
            close();
          }}
          onKeyDown={(e) => e.stopPropagation()}
        >
          <div className="historyHeading">
            <MessagesSquare size={20} />
            <strong>AI 코드 이력</strong>
            {view?.Client && (
              <span className="historyClient">{view.Client}</span>
            )}
            <span className="cut grow">{thread?.Path || file}</span>
            {thread && (
              <small className={pending ? "pendingHistory" : "savedHistory"}>
                {pending
                  ? "승인 대기"
                  : (thread.Imported
                      ? "가져온 기록"
                      : thread.Outcome + " 저장") +
                    " · " +
                    savedTime(thread.SavedAt)}
              </small>
            )}
            {view && mode === "file" && !pending && (
              <button
                aria-label="공유 이력 새로고침"
                title="다른 화면의 최신 문답 확인"
                disabled={busy}
                onClick={() => refresh("최신 이력을 불러왔습니다.")}
              >
                <RefreshCw size={16} />
              </button>
            )}
            <button aria-label="AI 코드 이력 닫기" onClick={close}>
              <X size={18} />
            </button>
          </div>
          {view && !pending && (
            <nav className="historyNav" aria-label="이력 도구">
              {[
                ["file", "현재 파일"],
                ["search", "프로젝트 검색"],
                ["manage", "보관 및 백업"],
              ].map(([key, title]) => (
                <button
                  key={key}
                  disabled={busy}
                  aria-pressed={mode === key}
                  onClick={() => {
                    show(key);
                    select("");
                    ask("");
                    setError("");
                    inform("");
                    if (key === "search") find();
                  }}
                >
                  {title}
                </button>
              ))}
            </nav>
          )}
          {view && mode === "manage" && (
            <div className="historyManage">
              <h3>자동 삭제</h3>
              <p>
                승인 저장일을 기준으로 보관합니다. 기간을 줄이면 만료된 문답이
                즉시 삭제됩니다.
              </p>
              <select
                aria-label="보관 기간"
                disabled={busy}
                value={view.Days}
                onChange={(e) => {
                  const Days = Number(e.target.value);
                  if (
                    !Days ||
                    confirm(
                      "승인한 지 " +
                        Days +
                        "일이 지난 이력을 삭제할까요? 되돌릴 수 없습니다.",
                    )
                  )
                    perform("retention", { Days }, () =>
                      refresh("보관 기간을 변경했습니다."),
                    );
                }}
              >
                {[0, 7, 30, 90].map((n) => (
                  <option key={n} value={n}>
                    {n ? n + "일" : "기간 제한 없음"}
                  </option>
                ))}
              </select>
              <h3>문답 백업</h3>
              <p>
                코드와 문답이 포함된 평문 파일입니다. 공개 저장소에 넣지 마세요.
                민감 정보 탐지는 완전하지 않습니다.
              </p>
              <p>
                저장 한도 100건 · 8 MiB / 백업 한도 7 MiB · 현재 프로젝트의
                파일만 복원합니다.
              </p>
              <div>
                <button className="btn" disabled={busy} onClick={backup}>
                  JSON 내보내기
                </button>
                <label className="btn">
                  백업 가져오기
                  <input
                    type="file"
                    aria-label="백업 가져오기"
                    disabled={busy || !view.Enabled}
                    accept=".json"
                    onChange={restore}
                  />
                </label>
              </div>
              {!view.Enabled && (
                <small>가져오려면 현재 파일 탭에서 이력 저장을 켜세요.</small>
              )}
              {notice && <p role="status">{notice}</p>}
            </div>
          )}
          {view && mode !== "manage" && (
            <div className="historyGrid">
              <div className="historySource">
                {project && (
                  <form
                    className="historySearch"
                    onSubmit={(e) => {
                      e.preventDefault();
                      find();
                    }}
                  >
                    <input
                      type="search"
                      aria-label="이력 검색어"
                      placeholder="파일명, 요청, 질문 또는 답변"
                      maxLength={240}
                      value={query}
                      onChange={(e) => search(e.target.value)}
                    />
                    <button className="btn" disabled={busy}>
                      검색
                    </button>
                    <small>프로젝트 이력 {found.length}건 · 최신순</small>
                  </form>
                )}
                {!project &&
                  !dirty &&
                  view.Candidates?.map((t) => (
                    <button
                      className="btn"
                      key={t.ID}
                      disabled={busy}
                      onClick={() => {
                        if (
                          confirm(
                            t.Path +
                              "의 " +
                              t.Line +
                              "행 이력을 " +
                              file +
                              "에 다시 연결할까요?",
                          )
                        )
                          perform(
                            "relink",
                            {
                              Thread: t.ID,
                              ThreadRevision: t.Revision,
                              Text: doc.Base,
                            },
                            () => refresh("파일을 다시 연결했습니다."),
                          );
                      }}
                    >
                      {t.Path} · {t.Line}행 이력 연결
                    </button>
                  ))}
                {!project && notice && <small role="status">{notice}</small>}
                {thread && (
                  <>
                    <select
                      aria-label="변경 블록"
                      value={thread.ID}
                      disabled={busy}
                      onChange={(e) => {
                        select(e.target.value);
                        ask("");
                        setError("");
                      }}
                    >
                      {threads.map((t) => (
                        <option value={t.ID} key={t.ID}>
                          {project && t.Path + " · "}
                          {pending
                            ? "블록 " + (t.Block + 1)
                            : savedTime(t.SavedAt)}{" "}
                          · {t.Line}행 · 질문 {t.Turns?.length || 0}개
                        </option>
                      ))}
                    </select>
                    {project && (
                      <button
                        className="btn"
                        disabled={busy}
                        onClick={() => {
                          if (thread.Path === file) open(thread.ID);
                          else {
                            close();
                            openFile(thread.Path);
                          }
                        }}
                      >
                        {thread.Path} 열기
                      </button>
                    )}
                    <Timeline thread={thread} pending={pending} />
                    <h3>최초 요청</h3>
                    <p>{thread.Prompt || "기존 후보 재작성"}</p>
                    {thread.Feedback && (
                      <>
                        <h3>재작성 요청</h3>
                        <p>{thread.Feedback}</p>
                      </>
                    )}
                    <h3>
                      {pending ? "제안한 변경" : "승인 당시 변경"} ·{" "}
                      {thread.Model}
                      {thread.Client && " · " + thread.Client}
                    </h3>
                    <div className="historyDiff">
                      <DiffLines text={thread.Before} />
                      <DiffLines text={thread.After} added />
                    </div>
                    {!pending &&
                      !project &&
                      (linked ? (
                        <button
                          className="btn"
                          onClick={() => {
                            close();
                            jump(thread.CurrentLine);
                          }}
                        >
                          현재 코드 {thread.CurrentLine}행으로 이동
                        </button>
                      ) : (
                        <small>
                          {thread.After
                            ? "파일이 달라져 승인 당시 위치를 표시합니다."
                            : "삭제된 코드입니다."}
                        </small>
                      ))}
                    {thread.Verification && (
                      <p>실행 검사 · {thread.Verification}</p>
                    )}
                    {thread.Head && (
                      <p>
                        승인 시점 HEAD · {thread.Branch}{" "}
                        {thread.Head.slice(0, 8)}
                      </p>
                    )}
                  </>
                )}
                {!project && view.Git && (
                  <details className="historyGit" open>
                    <summary>
                      <GitBranch size={14} /> 파일 Git 이력
                    </summary>
                    <pre>{view.Git}</pre>
                  </details>
                )}
                <div className="historyPrivacy" hidden={project}>
                  <label>
                    <input
                      type="checkbox"
                      checked={view.Enabled}
                      disabled={busy}
                      onChange={() =>
                        perform(
                          view.Enabled ? "disable" : "enable",
                          {},
                          (enabled) => setView({ ...view, Enabled: enabled }),
                        )
                      }
                    />
                    이 프로젝트의 AI 코드 이력 저장
                  </label>
                  <small>
                    승인한 블록과 요청·문답을 개인 저장소에 평문으로 최대 100건
                    보관합니다.
                  </small>
                </div>
              </div>
              <div className="historyChat">
                {thread ? (
                  <>
                    <div className="historyChatTop">
                      <strong>코드 질문과 답변</strong>
                      <span className="grow" />
                      {!pending && !project && (
                        <button
                          disabled={busy}
                          aria-label="이력 삭제"
                          onClick={remove}
                        >
                          <Trash2 size={16} />
                          삭제
                        </button>
                      )}
                    </div>
                    <div
                      className="historyTurns"
                      ref={messages}
                      aria-live="polite"
                    >
                      {!turns.length && (
                        <div className="historyIdeas">
                          <p>이 변경에서 궁금한 점을 질문하세요.</p>
                          {[
                            "이렇게 바꾼 이유가 뭐야?",
                            "예외가 생기는 입력을 알려줘.",
                            "더 단순한 방법도 있을까?",
                          ].map((text) => (
                            <button key={text} onClick={() => ask(text)}>
                              {text}
                            </button>
                          ))}
                        </div>
                      )}
                      {turns.map((turn, i) => (
                        <div key={i}>
                          <p className="historyQuestion">{turn.Question}</p>
                          <div className="historyAuthor">
                            <Sparkles size={15} />
                            {turn.Client && (
                              <span className="historyClient">
                                {turn.Client}
                              </span>
                            )}
                            {turn.Model} · {turn.Level}
                            <small>{savedTime(turn.At)}</small>
                          </div>
                          <p className="historyAnswer">{turn.Answer}</p>
                        </div>
                      ))}
                    </div>
                    {!project &&
                      can("send_to_model") &&
                      (pending || view.Enabled) && (
                        <div className="historyComposer">
                          <div className="historyLevels">
                            {["초급", "중급", "고급"].map((value) => (
                              <button
                                key={value}
                                disabled={busy}
                                aria-pressed={level === value}
                                onClick={() => setLevel(value)}
                              >
                                {value}
                              </button>
                            ))}
                          </div>
                          <div className="historyHints">
                            {["동작 순서", "입출력 예제", "관련 개념"].map(
                              (label, i) => (
                                <button
                                  key={label}
                                  disabled={busy}
                                  onClick={() =>
                                    ask(
                                      [
                                        "이 코드가 어떤 순서로 실행되는지 단계별로 설명해 줘.",
                                        "일반 입력과 예외 입력의 예시와 예상 결과를 보여 줘.",
                                        "관련된 핵심 개념과 다른 코드에서의 활용법을 설명해 줘.",
                                      ][i],
                                    )
                                  }
                                >
                                  {label}
                                </button>
                              ),
                            )}
                          </div>
                          <div className="historyInput">
                            <textarea
                              aria-label="코드 질문"
                              value={question}
                              maxLength={500}
                              disabled={busy}
                              onChange={(e) => ask(e.target.value)}
                              placeholder="이 코드에 대해 질문하세요"
                              onKeyDown={(e) => {
                                if (
                                  e.ctrlKey &&
                                  e.key === "Enter" &&
                                  !e.nativeEvent.isComposing
                                )
                                  send();
                              }}
                            />
                            <button
                              className="primary"
                              disabled={busy || !question.trim()}
                              aria-label="코드 질문 전송"
                              onClick={send}
                            >
                              <ArrowUp size={18} />
                            </button>
                          </div>
                          {propose &&
                            turns.length > 0 &&
                            (pending || linked) && (
                              <button
                                className="btn historyPropose"
                                disabled={busy || !question.trim()}
                                onClick={proposeChange}
                              >
                                대화로 수정 제안
                              </button>
                            )}
                          <small>
                            {busy
                              ? "처리 중…"
                              : (state.Model || "설정한 모델") +
                                "에 변경 전후 코드, 최근 문답 " +
                                Math.min(3, turns.length) +
                                "개와 질문을 보냅니다."}
                          </small>
                        </div>
                      )}
                    {!pending && !view.Enabled && (
                      <p>후속 질문을 저장하려면 이력 저장을 켜세요.</p>
                    )}
                  </>
                ) : (
                  <div className="historyIdeas">
                    <strong>
                      {pending
                        ? "이 파일에 AI가 생성한 변경 블록이 없습니다."
                        : project
                          ? "일치하는 문답이 없습니다."
                          : "이 파일에 저장한 AI 코드 이력이 없습니다."}
                    </strong>
                    <p>
                      {pending
                        ? "직접 수정한 블록은 새로 생성한 코드와 구분됩니다."
                        : project
                          ? "다른 검색어로 찾아보세요."
                          : "기존 코드는 편집기에서 선택한 뒤 코치에게 질문할 수 있습니다."}
                    </p>
                  </div>
                )}
              </div>
            </div>
          )}
          {busy && !view && <p role="status">코드 이력을 불러오는 중…</p>}
          {error && <p role="alert">{error}</p>}
        </dialog>,
        document.body,
      )}
    </>
  );
}
