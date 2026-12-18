import React, { useState, useRef, useEffect } from "react";
import { Lightbulb, X } from "lucide-react";
import { can } from "./access";
import "./coach.css";

export function Coach({
  selection,
  lang,
  state,
  call,
  disabled,
  apply,
  label,
}) {
  const box = useRef(),
    abort = useRef();
  const [part, setPart] = useState(null),
    [question, ask] = useState(""),
    [level, setLevel] = useState(0),
    [result, setResult] = useState(null),
    [busy, setBusy] = useState(false);
  useEffect(() => () => abort.current?.abort(), []);
  function open() {
    const range = selection.current?.(true);
    setPart(range);
    setResult(null);
    setLevel(0);
    ask("");
    box.current.showModal();
  }
  function close() {
    abort.current?.abort();
    box.current.close();
    setPart(null);
  }
  async function request(mode) {
    if (busy || disabled || !part?.text.trim()) return;
    const controller = new AbortController();
    abort.current = controller;
    setBusy(true);
    setResult(null);
    try {
      const answer = await call(
        "coach",
        {
          Version: state.Version,
          Lang: lang,
          Text: part.text,
          Choice: question,
          Confirmed: true,
          Mode: mode,
          Slot: level,
        },
        controller.signal,
      );
      if (controller.signal.aborted) return;
      setResult({ mode, answer });
      if (mode === "hint") setLevel(level + 1);
    } catch (err) {
      if (!controller.signal.aborted)
        setResult({ mode: "error", answer: err.message });
    } finally {
      if (controller === abort.current) setBusy(false);
    }
  }
  const ready = part?.text.trim() && !busy && !disabled;
  return (
    <>
      <button
        className="studioOpen"
        disabled={disabled || !can("send_to_model") || !can("propose")}
        aria-label="AI 코치"
        title="코드를 선택하고 AI 코치 열기"
        onClick={open}
      >
        <Lightbulb />
        코치
      </button>
      <dialog
        className="coach"
        ref={box}
        onCancel={(e) => {
          e.preventDefault();
          close();
        }}
        onKeyDown={(e) => e.stopPropagation()}
      >
        <div className="row">
          <strong>AI 코치</strong>
          <span className="grow" />
          <button aria-label="코치 닫기" onClick={close}>
            <X />
          </button>
        </div>
        {!part?.text.trim() ? (
          <p>코드에서 궁금한 부분을 선택한 뒤 코치를 다시 열어 주세요.</p>
        ) : (
          <>
            <p>
              {state.Model || "설정된 모델"}에 아래 선택 영역과 언어({lang}),
              질문만 전송합니다.
            </p>
            <pre>{part.text}</pre>
            <textarea
              aria-label="코치 질문"
              disabled={busy}
              placeholder="어떤 부분이 궁금한가요? (선택)"
              maxLength={500}
              value={question}
              onChange={(e) => {
                ask(e.target.value);
                setLevel(0);
                setResult(null);
              }}
            />
            <small>
              수정 제안이 원본과 같으면 같은 범위로 한 번 더 요청합니다.
            </small>
            <div className="coachActions">
              <button
                className="primary"
                disabled={!ready || level === 3}
                onClick={() => request("hint")}
              >
                {level === 3 ? "힌트 완료" : "힌트 " + (level + 1) + "/3"}
              </button>
              <button
                className="btn"
                disabled={!ready}
                onClick={() => request("explain")}
              >
                코드 설명
              </button>
              <button
                className="btn"
                disabled={!ready}
                onClick={() => request("suggest")}
              >
                수정 제안
              </button>
              {busy && (
                <button
                  className="btn"
                  onClick={() => {
                    abort.current.abort();
                    setBusy(false);
                  }}
                >
                  요청 취소
                </button>
              )}
            </div>
            <div role="status">
              {busy
                ? "코치가 살펴보고 있습니다…"
                : result && (
                    <>
                      <p>
                        {
                          {
                            hint: "생각해 볼 질문",
                            explain: "AI 설명",
                            suggest: "AI 수정 제안 · 실행 및 검사 전",
                            error: "요청 실패",
                          }[result.mode]
                        }
                      </p>
                      <pre>{result.answer}</pre>
                      {result.mode === "suggest" &&
                        (apply ? (
                          <button
                            className="btn"
                            disabled={!ready || result.answer === part.text}
                            onClick={() => {
                              apply(part, result.answer);
                              close();
                            }}
                          >
                            {label}
                          </button>
                        ) : (
                          <p>미저장 변경을 먼저 검토하세요.</p>
                        ))}
                    </>
                  )}
            </div>
          </>
        )}
      </dialog>
    </>
  );
}
