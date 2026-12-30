import React, { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import {
  ArrowUp,
  GitBranch,
  MessagesSquare,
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

export function CodeHistory({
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
  const threads = view?.Threads || [];
  const thread = threads.find((t) => t.ID === selected) || threads[0];
  const turns = thread?.Turns || [];
  const linked = thread?.Matches && !dirty && !!thread.After;
  const [markers, setMarkers] = useState([]);
  const openRef = useRef();
  openRef.current = open;
  const lastDisplay = useRef({});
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
  }, [pending, dirty, disabled, state.Version, file, doc.Base, call]);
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
    const from = selection.current?.(true)?.from || 0;
    const line = doc.text.slice(0, from).split("\n").length;
    ask("");
    setView(null);
    box.current.showModal();
    perform("list", { Text: doc.Base }, (result) => {
      const match = markerID
        ? result.Threads?.find((t) => t.ID === markerID)
        : result.Threads?.find((t) =>
            pending
              ? t.Block === focus
              : !dirty &&
                t.Matches &&
                t.After &&
                line >= t.Line &&
                line < t.Line + t.After.replace(/\n$/, "").split("\n").length,
          );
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
          t.ID === updated.ID ? { ...updated, Matches: t.Matches } : t,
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
            <span className="cut grow">{file}</span>
            {thread && (
              <small className={pending ? "pendingHistory" : "savedHistory"}>
                {pending
                  ? "승인 대기"
                  : thread.Outcome + " 저장 · " + savedTime(thread.SavedAt)}
              </small>
            )}
            <button aria-label="AI 코드 이력 닫기" onClick={close}>
              <X size={18} />
            </button>
          </div>
          {view && (
            <div className="historyGrid">
              <div className="historySource">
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
                          {pending
                            ? "블록 " + (t.Block + 1)
                            : savedTime(t.SavedAt)}{" "}
                          · {t.Line}행 · 질문 {t.Turns?.length || 0}개
                        </option>
                      ))}
                    </select>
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
                    </h3>
                    <div className="historyDiff">
                      <DiffLines text={thread.Before} />
                      <DiffLines text={thread.After} added />
                    </div>
                    {!pending &&
                      (linked ? (
                        <button
                          className="btn"
                          onClick={() => {
                            close();
                            jump(thread.Line);
                          }}
                        >
                          현재 코드 {thread.Line}행으로 이동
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
                {view.Git && (
                  <details className="historyGit" open>
                    <summary>
                      <GitBranch size={14} /> 파일 Git 이력
                    </summary>
                    <pre>{view.Git}</pre>
                  </details>
                )}
                <div className="historyPrivacy">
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
                      {!pending && (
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
                            {turn.Model} · {turn.Level}
                            <small>{savedTime(turn.At)}</small>
                          </div>
                          <p className="historyAnswer">{turn.Answer}</p>
                        </div>
                      ))}
                    </div>
                    {can("send_to_model") && (pending || view.Enabled) && (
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
                        : "이 파일에 저장한 AI 코드 이력이 없습니다."}
                    </strong>
                    <p>
                      {pending
                        ? "직접 수정한 블록은 새로 생성한 코드와 구분됩니다."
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
