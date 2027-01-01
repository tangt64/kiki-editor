import React, { useState } from "react";
import { Lightbulb, PencilLine } from "lucide-react";

export function ReviewHints({s, block, call, busy, setBusy, state, revise}) {
  const [error, fail] = useState("");
  if (!block || block.Decision === "exclude" || s.Final) return null;
  const hint = s.ReviewHints?.[block.ID];
  const level = hint?.Level || 0;
  const test = hint?.Test || (s.Execution?.Suite ? s.Execution.Suite.HintTest : Object.keys(s.Execution?.Tests || {})
    .filter(k => s.Execution.Tests[k] === "fail").sort()[0]) || "";
  async function ask() {
    if (busy || s.Busy) return;
    if (!level && !confirm(block.path + " · " + (block.At + 1) + "행\n선택 블록의 변경 전후 코드와 언어" +
        (test ? " 및 실패한 테스트 이름(" + test + ")" : "") +
        "을 모델에 전송해 힌트 주제를 고릅니다. 다음 단계는 추가 전송 없이 열립니다.")) return;
    setBusy("hint");
    fail("");
    try {
      await call("coach", {Mode:"reviewHint", ID:block.ID, Path:block.path,
        Choice:s.Candidate, Version:s.Version, Confirmed:true, Slot:level, Text:test});
      state(await call("state"));
    } catch (e) { fail(e.message); }
    finally { setBusy(""); }
  }
  return <div className="reviewHints">
    <div className="hintHeading"><Lightbulb size={15}/> 직접 풀어보기
      <span>블록 {block.ID + 1} · {level}/3</span>
    </div>
    {test && <small>{hint?.Earlier ? "수정 전" : hint ? "힌트 요청 당시" : "실패"} · {test}</small>}
    {level > 0 && <ol>{hint.Questions.map((q,i)=><li key={i}>{q}</li>)}</ol>}
    <div className="hintActions">
      {level < 3 && <button disabled={!!busy || s.Busy} onClick={ask}>
        {busy === "hint" ? "힌트 준비 중…" : level ? "다음 힌트" : "힌트 받기"}
      </button>}
      <button disabled={!!busy || s.Busy} onClick={revise}><PencilLine size={12}/> 직접 고치기</button>
    </div>
    {error && <small role="alert">{error}</small>}
  </div>;
}
