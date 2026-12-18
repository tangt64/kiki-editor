import React, { useEffect, useRef, useState } from "react";
import { readDraft, writeDraft } from "./local-session";
import { Editor } from "./editor";
import { candidate } from "./ide";
import "./revise.css";

export function Revision({ proposal, s, ide, busy, call, close, done }) {
  const box = useRef();
  const [base] = useState(() => candidate(proposal, true));
  const [text, edit] = useState(base),
    [saving, save] = useState(false),
    [error, fail] = useState("");
  const [origin] = useState({
    Version: s.Version,
    Choice: s.Candidate,
    Path: proposal.Path,
  });
  const [ready, loaded] = useState(false),
    [status, note] = useState("");
  useEffect(() => {
    let active = true;
    readDraft("revision").then((d) => {
      if (!active) return;
      if (
        d?.Choice === origin.Choice &&
        d.Path === origin.Path &&
        d.Version === origin.Version
      )
        edit(d.text);
      loaded(true);
    });
    return () => {
      active = false;
    };
  }, []);
  useEffect(() => {
    if (ready)
      writeDraft("revision", text === base ? null : { ...origin, text }).then(
        note,
      );
  }, [ready, text]);
  useEffect(() => {
    box.current.showModal();
  }, []);
  function cancel() {
    if (!saving && (text === base || confirm("직접 수정한 초안을 버릴까요?"))) {
      writeDraft("revision", null);
      close();
    }
  }
  async function submit() {
    if (busy || saving || text === base) return;
    save(true);
    fail("");
    try {
      const next = await call("revise", { ...origin, Text: text });
      await writeDraft("revision", null);
      done(next);
    } catch (e) {
      fail(e.message);
      save(false);
    }
  }
  return (
    <dialog
      ref={box}
      className="revision"
      onCancel={(e) => {
        e.preventDefault();
        cancel();
      }}
    >
      <div className="revBar">
        <strong>후보 직접 수정</strong>
        <span className="cut grow">{origin.Path}</span>
        <span>원본 미저장</span>
      </div>
      <div className="revNote">
        제외한 블록은 빠지고 나머지 파일의 변경은 유지됩니다. 새 후보는 모든
        블록을 다시 검토합니다.
      </div>
      {ready && (
        <Editor
          path={origin.Path}
          value={text}
          lang={ide.lang}
          settings={ide.settings}
          update={edit}
          loc={ide.editorProps.loc}
          locked={saving}
        />
      )}
      {status && <small>{status}</small>}
      {error && (
        <div role="alert" className="revNote red">
          {error}
        </div>
      )}
      <div className="revBar">
        <small className="grow">
          문법 자동 검사 · AI 검토 및 격리 검증은 기존 설정에 따라 실행
        </small>
        <button className="btn" onClick={cancel} disabled={saving}>
          취소
        </button>
        <button
          className="primary"
          onClick={submit}
          disabled={!!busy || saving || text === base}
        >
          새 후보 검토
        </button>
      </div>
    </dialog>
  );
}

const status = { pass: "통과", fail: "실패", skip: "건너뜀" };
export function Attempts({ s, ide, busy }) {
  const now = s.Execution?.Candidate === s.Candidate ? s.Execution : null,
    before = s.LastExecution;
  if (!now && !before) return null;
  const same =
    before &&
    now &&
    before.Environment === now.Environment &&
    before.Path === now.Path;
  const tests = same
    ? [
        ...new Set([
          ...Object.keys(before.Tests || {}),
          ...Object.keys(now.Tests || {}),
        ]),
      ].filter((k) => before.Tests?.[k] !== now.Tests?.[k])
    : [];
  const locations = new Map();
  for (const item of ide.failures) {
    const label = item.Path + ":" + item.Line + ":" + item.Column;
    if (!locations.has(label)) locations.set(label, item);
  }
  return (
    <section className="attempts">
      <strong>격리 검사 비교</strong>
      {before && (
        <div>
          직전 · {before.Path} · {before.Environment}
          <br />
          {before.Status}
        </div>
      )}
      <div>
        현재 · {now ? now.Path + " · " + now.Environment : "검증 전"}
        {now && (
          <>
            <br />
            {now.Status}
          </>
        )}
      </div>
      {before && now && !same && (
        <small>
          검사 대상 또는 환경이 달라 개별 테스트 비교를 생략했습니다.
        </small>
      )}
      {tests.map((key) => (
        <div key={key}>
          {key} · {status[before.Tests?.[key]] || "미확인"} →{" "}
          {status[now.Tests?.[key]] || "미확인"}
        </div>
      ))}
      {now &&
        [...locations].slice(0, 15).map(([label, item]) => (
          <button
            type="button"
            className="btn"
            key={label}
            disabled={!!busy}
            title={item.Message}
            onClick={() => ide.action(item)}
          >
            실패 위치 · {label}
          </button>
        ))}
    </section>
  );
}
