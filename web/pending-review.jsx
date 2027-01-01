import { ReviewHints } from "./review-hints";
import React, { useEffect, useState } from "react";
import { Archive, RefreshCw } from "lucide-react";
import "./pending-review.css";

export function PendingReview({
  s,
  call,
  dirty,
  busy,
  rules,
  restore,
  compare,
  questions, block, setBusy, state, revise,
}) {
  const [item, show] = useState(null),
    [error, fail] = useState(""),
    [working, wait] = useState(false);
  const pending = !!s.Review?.length;
  const info = () =>
    call("journal", { Choice: "info", Slot: 0, Version: s.Version });
  useEffect(() => {
    let active = true;
    const read = () =>
      info()
        .then((v) => {
          if (active) {
            show(v);
            fail("");
          }
        })
        .catch((e) => {
          if (active) fail(e.message);
        });
    read();
    window.addEventListener("focus", read);
    window.addEventListener("kiki-journal", read);
    return () => {
      active = false;
      window.removeEventListener("focus", read);
      window.removeEventListener("kiki-journal", read);
    };
  }, [s.Version, s.Generation]);
  const disabled = busy || s.Busy || working || dirty;
  async function run(save) {
    if (
      save &&
      !confirm(
        s.SharedPythonSuite
          ? "서버의 개인 보관함에 변경안, 요구사항과 Python 검사 범위·결과를 7일간 보관합니다. 계속할까요?"
          : "이 컴퓨터의 보관함 1에 원본·후보·요구사항·검사 기록과 블록 힌트·문답을 7일간 평문으로 보관합니다. 승인 또는 폐기하면 임시 기록이 삭제됩니다. 계속할까요?",
      )
    )
      return;
    wait(true);
    fail("");
    try {
      await call("journal", {
        Choice: save ? "save" : "resume",
        Version: s.Version,
        Slot: 0,
        ID: 7,
        IncludeQA: !s.SharedPythonSuite,
        Confirmed: true,
        Text: item.Digest,
        Plan: save ? [rules] : [],
      });
      if (save) {
        show(await info());
        await restore(null);
      } else
        await restore(
          item.Rules ||
            item.Audit?.Requirements?.join("\n") ||
            item.Prompt ||
            "",
        );
    } catch (e) {
      fail(e.message);
    } finally {
      wait(false);
    }
  }
  const execution = s.Execution?.Candidate === s.Candidate ? s.Execution : null;
  const changed =
    !!s.Audit &&
    s.Audit.Requirements.join("\n") !==
      (rules.trim() || s.Prompt || "")
        .split("\n")
        .map((x) => x.trim())
        .filter(Boolean)
        .join("\n");
  const mismatch =
    !changed &&
    execution &&
    s.Audit?.Checks?.some((x) => x.Status === "pass") &&
    Object.values(execution.Tests || {}).includes("fail");
  if (!pending && !item?.Pending && !error) return null;
  return (
    <section className="pendingReview" aria-label="검토 이어가기">
      <header>
        <Archive size={15} />
        <strong>
          {pending
            ? s.Resumed
              ? "복구한 검토"
              : s.PendingQA
                ? "문답 보관 중"
                : s.SharedPythonSuite && item?.Pending
                  ? "검토 보관 중"
                  : "검토 이어가기"
            : "승인 대기 중인 검토"}
        </strong>
        <button
          aria-label="검토 보관함 새로고침"
          disabled={disabled}
          onClick={() => window.dispatchEvent(new Event("kiki-journal"))}
        >
          <RefreshCw size={13} />
        </button>
      </header>
      {!pending && item?.Pending && (
        <>
          <div className="pendingPrompt">{item.Prompt || "직접 편집"}</div>
          <small>
            {item.From || "보관함 1"} · 문답 {item.Turns || 0}개 ·{" "}
            {new Date(item.Expires).toLocaleDateString()}까지
          </small>
          {item.Conflict ? (
            <p role="alert">원본 변경 · 최신 파일과 비교하세요.</p>
          ) : (
            <button
              className="resumeAction"
              disabled={disabled || s.Plan?.length > s.Step}
              onClick={() => run(false)}
            >
              검토 복구
            </button>
          )}
          <button disabled={disabled} onClick={compare}>
            보관함 열기
          </button>
        </>
      )}
      {pending && (
        <>
          {!s.PendingQA &&
            (item?.Pending ? (
              <button onClick={compare}>이전 보관본 확인</button>
            ) : (
              <button
                className="resumeAction"
                disabled={disabled || !item}
                onClick={() => run(true)}
              >
                {s.SharedPythonSuite ? "검토와 테스트 보관" : "문답과 함께 보관"}
              </button>
            ))}
          {s.PendingQA && (
            <small>승인 전 임시 보관 · {s.Candidate?.slice(0, 8)}</small>
          )}
          {s.Resumed && !s.Audit && (
            <small>이전 결정 초기화 · 블록을 다시 확인하세요.</small>
          )}
          <div className="pendingFacts">
            <span>AI 검토</span>
            <b>
              {!s.Audit
                ? "미실행"
                : changed
                  ? "재검토 필요"
                  : s.Audit.Blocked
                    ? "문제 발견"
                    : s.Audit.Checks.some((x) => x.Status !== "pass")
                      ? "미확인 항목"
                      : "충족"}
            </b>
            <span>실행 검사</span>
            <b>{execution?.Status || s.Verification || "미실행"}</b>
          </div>
          {!s.SharedPythonSuite && <ReviewHints key={s.Candidate + ":" + block?.ID}
            {...{s,block,call,busy,setBusy,state,revise}}/>}
          {mismatch && (
            <p role="alert">
              AI 충족 의견과 실패한 테스트가 있습니다. 요구사항별 근거를
              비교하세요.
            </p>
          )}
          {s.PendingQA && (
            <button disabled={disabled} onClick={questions}>
              블록 문답 열기
            </button>
          )}
        </>
      )}
      {error && <p role="alert">{error}</p>}
    </section>
  );
}
