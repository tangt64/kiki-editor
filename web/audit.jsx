import React, { useState, useEffect, useRef } from "react";
import { syntax } from "./languages";
import "./audit.css";
export function useAudit({
  rules,
  set,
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
}) {
  const [auto, enable] = useState(false),
    [environment, env] = useState(""),
    [status, message] = useState(""),
    [running, work] = useState(false),
    [temp, preview] = useState(""),
    [logs, log] = useState(""),
    [scope, allow] = useState("");
  const controller = useRef(),
    seen = useRef("");
  const candidate = s?.Candidate;
  const text = (rules.trim() || s?.Prompt || prompt)
    .split("\n")
    .map((x) => x.trim())
    .filter(Boolean)
    .join("\n");
  const files = (pending ? s.Paths : selected) || [];
  const key = JSON.stringify(files);
  const latest = useRef(stream);
  latest.current = stream;
  useEffect(() => {
    if (!stream) {
      preview("");
      return;
    }
    let active = true,
      last = null;
    const timer = setInterval(async () => {
      const current = latest.current;
      if (!current || current === last) return;
      last = current;
      try {
        const r = await call("inspect", {
          Path: current.Path,
          Text: current.Text,
        });
        if (!active || last !== current) return;
        const n = r.Issues?.length || syntax(r.Lang, current.Text).length;
        preview("임시 진단 · " + n + "건");
      } catch {
        if (active) preview("작성 중 · 검사 보류");
      }
    }, 180);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [stream?.Path]);
  useEffect(() => {
    log("");
    message("");
    if (!candidate) {
      seen.current = "";
      enable(false);
      env("");
    }
    return () => controller.current?.abort();
  }, [candidate]);
  async function check(kind, verify = false) {
    if (running) return;
    const ctl = new AbortController();
    controller.current = ctl;
    work(true);
    message("검사 중…");
    const version = s.Version;
    B("audit");
    try {
      if (kind) {
        const r = await call(
          kind,
          {
            Version: version,
            Choice: candidate,
            Text: kind === "criteria" ? prompt : text,
            Confirmed: true,
          },
          ctl.signal,
        );
        if (ctl.signal.aborted) throw Error("검사 중지");
        if (kind === "criteria") {
          set(r.Audit.Requirements.join("\n"));
          state((old) => ({
            ...old,
            Tokens: r.Tokens,
            Calls: r.Calls,
            ReviewCostUSD: r.ReviewCostUSD,
          }));
        } else
          state((old) =>
            old.Candidate === candidate ? { ...old, ...r } : old,
          );
      }
      message("");
    } catch (e) {
      message(ctl.signal.aborted ? "검사 중지" : e.message);
    }
    if (verify && !ctl.signal.aborted) {
      B("verify");
      message("격리 검증 중…");
      log("");
      try {
        const r = await call(
          "verify",
          {
            Path: s.Review[0].Path,
            Version: version,
            Environment: environment,
            Confirmed: true,
            progress: (x) => log((old) => (old + x.Log).slice(-5000)),
          },
          ctl.signal,
        );
        const next = await call("state");
        state((old) =>
          old.Candidate === candidate && old.Version === next.Version
            ? next
            : old,
        );
        message(r.OK ? "" : "격리 검증 실패");
      } catch (e) {
        message(ctl.signal.aborted ? "검증 취소" : e.message);
      } finally {
        B("");
      }
    }
    if (ctl.signal.aborted) message("검사 중지");
    work(false);
    B("");
  }
  useEffect(() => {
    if (
      !candidate ||
      busy ||
      running ||
      scope !== key ||
      (!auto && !environment)
    )
      return;
    const id = JSON.stringify([
      candidate,
      auto,
      environment,
      text,
      ide.settings.delay,
    ]);
    if (seen.current === id) return;
    const timeout = setTimeout(() => {
      seen.current = id;
      check(auto ? "audit" : "", !!environment);
    }, ide.settings.delay);
    return () => clearTimeout(timeout);
  }, [
    candidate,
    busy,
    running,
    scope,
    key,
    auto,
    environment,
    text,
    ide.settings.delay,
  ]);
  const a = s?.Audit;
  if (!s) return null;
  return (
    <details className="audit" open={!!pending || !!stream}>
      <summary>
        검토 에이전트{" "}
        <small>
          {running
            ? "검사 중"
            : a?.Blocked
              ? "문제 발견"
              : a
                ? "검토 완료"
                : "설정 및 이력"}
        </small>
      </summary>
      {stream && <div>{temp || "작성 중 · 임시 진단"}</div>}
      <label>
        요구사항 · 예상 동작과 확인 방법을 한 줄씩
        <textarea
          aria-label="검토 요구사항"
          placeholder="비우면 요청 원문을 사용합니다"
          value={rules}
          disabled={running}
          onChange={(e) => {
            enable(false);
            set(e.target.value);
          }}
        />
      </label>
      {!pending && (
        <button
          className="btn"
          disabled={!prompt.trim() || busy || running}
          onClick={() => check("criteria")}
        >
          요청문만 전송해 항목 분석
        </button>
      )}
      {pending && (
        <>
          <div>
            검토 모델 · {s.Reviewer || "미설정"}
            <br />
            전송 대상 · 요구사항과 원본 및 후보
            <br />
            {s.Review.map((d) => d.Path).join(", ")}
          </div>
          <label>
            <input
              type="checkbox"
              disabled={!text || running}
              checked={auto && scope === key}
              onChange={(e) => {
                allow(key);
                enable(e.target.checked);
              }}
            />
            이 작업의 후보가 바뀔 때마다 AI 검토
          </label>
          {!running && (
            <button
              className="btn"
              disabled={!text || busy}
              onClick={() => check("audit")}
            >
              AI 검토 요청
            </button>
          )}
          {a && (
            <>
              {a.Requirements.join("\n") !== text && (
                <strong>요구사항 변경 · 다시 검토하세요</strong>
              )}
              {a.Blocked && (
                <button className="btn" disabled={!!busy} onClick={ide.fix}>
                  검토 근거로 수정 요청
                </button>
              )}
              {a.Checks.map((f, i) => (
                <div key={i} className={"finding " + f.Status}>
                  <b>
                    {
                      ["충족", "미충족", "미확인"][
                        ["pass", "fail", "unknown"].indexOf(f.Status)
                      ]
                    }{" "}
                    · {f.Severity}{" "}
                  </b>
                  {a.Requirements[i]}
                  <br />
                  {f.Evidence}
                  <br />
                  {f.Example}
                  {f.Path && (
                    <button onClick={() => ide.action({ ...f, Column: 1 })}>
                      {f.Path}:{f.Line || 1}
                    </button>
                  )}
                </div>
              ))}
            </>
          )}
          {s.Tools.Enabled && (
            <label>
              후보별 반복 검증 · {s.Review[0].Path}
              <br />
              프로젝트 {s.Files.length}개 파일을 선택한 환경으로 전송
              <select
                disabled={running || busy}
                aria-label="반복 검증 환경"
                value={scope === key ? environment : ""}
                onChange={(e) => {
                  allow(key);
                  env(e.target.value);
                }}
              >
                <option value="">사용 안 함</option>
                {ide.envs.slice(1).map((k) => (
                  <option key={k} value={k}>
                    {k} {k === "ssh" ? s.Tools.SSH : ""}
                  </option>
                ))}
              </select>
            </label>
          )}
          <div>실행 근거 · {s.Verification || "검증 전"}</div>
          {logs && <pre>{logs}</pre>}
        </>
      )}
      {running && (
        <button
          onClick={() => {
            controller.current?.abort();
            enable(false);
            env("");
          }}
        >
          검사 중지
        </button>
      )}
      <div role="status">{status}</div>
      <small>
        검토·분석 {s.Calls}회 · 보고된 토큰 {s.Tokens}
        {s.ReviewCostUSD > 0 && " · 예상 $" + s.ReviewCostUSD.toFixed(5)}
      </small>
      {(s.History || [])
        .slice(-6)
        .reverse()
        .map((h, i) => (
          <div className="dim" key={i}>
            v{h.Version} · {h.Action}
          </div>
        ))}
    </details>
  );
}
