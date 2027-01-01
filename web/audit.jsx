import { ReviewTimer } from "./review-timer";
import { PythonCheck, PythonSuite, ReviewStats } from "./python-check";
import { Attempts } from "./revise";
import { Evidence } from "./evidence";
import React, { useState, useEffect, useRef } from "react";
import { syntax } from "./languages";
import "./audit.css";
function Impact({ s, call, busy }) {
  const [result, set] = useState(null),
    [msg, note] = useState("");
  async function scan() {
    note("분석 중…");
    set(null);
    try {
      set(await call("impact", { Version: s.Version, Choice: s.Candidate }));
      note("");
    } catch (e) {
      note(e.message);
    }
  }
  return (
    <>
      <button
        className="btn"
        disabled={!!busy || msg === "분석 중…"}
        onClick={scan}
      >
        Go 변경 영향 분석
      </button>
      {msg}
      {result && (
        <section>
          <small>
            패키지 {result.Nodes?.length || 0}개 · 분석 제외 {result.Skipped}개
            · 정적 추정
          </small>
          {!result.Module && <p>루트 go.mod 없음 · 패키지 연결 미확인</p>}
          {result.Nodes?.map((n) => (
            <details key={n.Package}>
              <summary className={n.Changed || n.Affected ? "yellow" : ""}>
                {n.Changed ? "변경" : n.Affected ? "영향 예상" : "참고"} ·{" "}
                {n.Package} ({n.Files})
              </summary>
              {n.Imports?.map((x) => (
                <div key={x}>↳ {x}</div>
              ))}
              <small>호출 구문 · 최대 100건</small>
              {n.Calls?.map((x, i) => (
                <div key={i}>{x}</div>
              ))}
            </details>
          ))}
        </section>
      )}
    </>
  );
}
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
   const [phase,setPhase] = useState("");
   const [again,setAgain] = useState(null);
   const [cases, setCases] = useState("");
   const python = s?.PythonCheck && s?.Review?.length === 1 && /\.py$/i.test(s.Review[0].Path);
   useEffect(()=>{ if (!candidate) setCases(""); },[candidate]);
   const suite = s?.PythonSuite && s?.Review?.some(item => item.Path.endsWith(".py"));
   async function runPython(paths, runner, selectedTests, collect = false) {
     if (running || busy || (paths ? !suite : !python)) return;
     const ctl = new AbortController();
     controller.current = ctl;
     work(true);
     B("verify");
     setPhase(collect ? "pytest 목록 수집" : "Python 격리 테스트");
     message("");
     try {
       const next=await call(collect ? "pythonCollect" : paths ? "pythonSuite" : "pythonCheck",{Version:s.Version,Choice:candidate,Path:s.Review[0].Path,Paths:paths,
         Text:text,Mode:runner,PythonCases:cases,PythonTests:selectedTests,Confirmed:true},ctl.signal);
       state(old=>old.Candidate===candidate && old.Version===next.Version ? next : old);
       message(collect ? "pytest 목록 수집 완료" : next.Verification);
     } catch(e) {
       message(ctl.signal.aborted?"검사 중지":e.message);
       try { const next=await call("state");state(old=>old.Candidate===candidate && old.Version===next.Version ? next : old); } catch {}
     } finally {
       work(false);
       B("");
     }
   }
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
  useEffect(()=>{if(s?.Resumed){enable(false);env("");allow("");}},[s?.Resumed]);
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
  const retryKey = JSON.stringify([candidate,s?.Version,key,text,prompt,s?.Reviewer]);
  useEffect(()=>setAgain(null),[retryKey]);
  async function check(kind, verify = false, follow = false, retry = null, fresh = false) {
    setAgain(null);
    setPhase(kind==="criteria"?"요구사항 분석 중":"모델 응답 대기");
    if (running) return;
    const ctl = new AbortController();
    controller.current = ctl;
    work(true);
    message("");
    const version = s.Version;
    let reviewError = "";
    B("audit");
    try {
      if (kind) {
        const r = await call(
          kind,
          {
            Version: version,
            Choice: candidate,
            Text: kind === "criteria" ? prompt : text,
            FreshReview: fresh,
            RetryFormat: kind !== "criteria",
            ReviewProgress: kind !== "criteria",
            progress: ({Retry}) => {
              if (!ctl.signal.aborted) setPhase(Retry ? "형식 오류 · 재시도 1/1" : "모델 응답 대기");
            },
            Confirmed: true,
          },
          ctl.signal,
        );
        if (ctl.signal.aborted) throw Error("검사 중지");
        if (kind === "criteria") {
          set(r.Audit.Requirements.join("\n"));
          allow(key);
          enable(follow);
          state((old) => ({
            ...old,
            Tokens: r.Tokens,
            Calls: r.Calls,
            ReviewCostUSD: r.ReviewCostUSD,
          }));
        } else
          state((old) =>
            old.Version === version && old.Candidate === candidate
              ? { ...old, ...r }
              : old,
          );
      }
      message("");
    } catch (e) {
      reviewError = ctl.signal.aborted ? "검사 중지" : e.message;
      if (kind) setAgain({kind,follow,key:retryKey,fresh});
      message(reviewError);
    }
    if (verify && !ctl.signal.aborted) {
      B("verify");
      setPhase("격리 검증 중");
      log("");
      try {
        const r = await call(
          "verify",
          {
            Path: retry?.Path || s.Review[0].Path,
            Choice: candidate,
            Version: version,
            Environment: retry?.Environment || environment,
            Confirmed: true,
            progress: (x) => log((old) => (old + x.Log).slice(-5000)),
          },
          ctl.signal,
        );
        const next = await call("state");
        ide.rememberVerification(r, next.Execution?.CheckedAt);
        state((old) =>
          old.Candidate === candidate && old.Version === next.Version
            ? next
            : old,
        );
        message(
          [reviewError, r.OK ? "" : next.Execution?.Status || "격리 검증 실패"]
            .filter(Boolean)
            .join(" · "),
        );
      } catch (e) {
        const next = await call("state").catch(() => null);
        if (next && next.Candidate === candidate && next.Version === version)
          state(old => old.Candidate === candidate && old.Version === version ? next : old);
        message(
          [reviewError, ctl.signal.aborted ? "검증 취소" : e.message]
            .filter(Boolean)
            .join(" · "),
        );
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
      (s?.Resumed && !scope) ||
      busy ||
      running ||
      scope !== key ||
      (!auto && !environment)
    )
      return;
    const id = JSON.stringify([
      s.Generation,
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
    s?.Generation,
    s?.Resumed,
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
          {stream
            ? "생성 중"
            : running
              ? "검사 중"
              : a && a.Requirements.join("\n") !== text
                ? "재검토 필요"
                : a?.Blocked
                  ? "문제 발견"
                  : a?.Checks?.some((x) => x.Status === "unknown")
                    ? "미확인 항목 있음"
                    : a
                      ? "검토 완료"
                      : "설정 및 이력"}
        </small>
      </summary>
      {!stream && !s.ReadOnly && s.Files?.some((x) => x.endsWith(".go")) && (
        <Impact key={s.Version} s={s} call={call} busy={busy} />
      )}
      {stream && (
        <div>
          {temp || "작성 중 · 임시 진단"} · {stream.Path}
          {(
            rules.trim() ||
            (busy === "next"
              ? s.Plan[s.Step]
              : busy === "rewrite"
                ? s.Prompt
                : prompt.split("\n---\n")[0]) ||
            ""
          )
            .split("\n")
            .filter((x) => x.trim())
            .slice(0, 32)
            .map((rule, i) => {
              const refs = rule.match(/`[^`\n]+`|\[Test[\w/.-]+\]/g) || [];
              const missing = refs
                .map((x) => x.slice(1, -1))
                .filter((x) => !stream.Text.includes(x));
              return (
                <div className="finding" key={i}>
                  {rule}
                  <br />
                  <small>
                    {!refs.length
                      ? "완성 후 검토"
                      : missing.length
                        ? "현재 파일에서 찾지 못함 · " + missing.join(", ")
                        : "문자열 확인 · 동작 미검증"}
                  </small>
                </div>
              );
            })}
        </div>
      )}
      <label>
        요구사항 · 예상 동작과 확인 방법을 한 줄씩
        <textarea
          aria-label="검토 요구사항"
          placeholder="비우면 요청 원문을 사용합니다"
          value={rules}
          disabled={running || !!busy}
          onChange={(e) => {
            enable(false);
            set(e.target.value);
          }}
        />
      </label>
      {!pending && !stream && (
        <>
          <button
            className="btn"
            disabled={!prompt.trim() || busy || running}
            onClick={() => check("criteria")}
          >
            요청문만 전송해 항목 분석
          </button>
          <button
            className="btn"
            disabled={!prompt.trim() || busy || running || !files.length}
            onClick={() => check("criteria", false, true)}
          >
            항목 분석 후 후보별 AI 검토 켜기
          </button>
          <small>
            요청문 분석 후 원본·후보와 요구사항을 검토 모델로 전송합니다. 대상 ·{" "}
            {files.join(", ")} {auto && scope === key && " · 활성화"}
          </small>
          {auto && (
            <button onClick={() => enable(false)}>자동 검토 해제</button>
          )}
        </>
      )}
      {pending && !stream && (
        <>
          <div>
            검토 모델 · {s.Reviewer || "미설정"}
            <br/><small>응답 형식 오류 시 같은 후보로 1회 자동 재시도</small>
            {a?.Retried && <strong> · 재시도 완료</strong>}
            <br />
            전송 대상 · 요구사항과 원본 및 후보
            <br/><small>단순 Python 함수명 변경에서 동작만 검토할 때는 원본을 제외합니다.</small>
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
          {a?.Requirements.join("\n")===text && !running && <>
            <small>동일한 검토 요청은 캐시 사용 · 새로 검토하면 모델을 다시 호출합니다.</small>
            <button className="btn" disabled={!!busy} onClick={()=>check("audit",false,false,null,true)}>AI 새로 검토</button>
          </>}
          {s.Execution?.Candidate === candidate && s.Tools.Enabled &&
            ["test","environment","timeout","cancelled","build"].includes(s.Execution.Kind) && (
              <button className="btn" disabled={busy || running} onClick={()=>{
                if (confirm(s.Execution.Environment+" 환경에서 프로젝트 "+s.Files.length+"개 파일을 같은 후보로 다시 검사할까요?")) check("", true, false, s.Execution);
              }}>같은 후보 재검사</button>
            )}
          <Attempts s={s} ide={ide} busy={busy} />
          {suite && <PythonSuite key={s.Generation} s={s} disabled={running || !!busy || !!s.Busy} run={runPython} ide={ide} call={call} state={state} />}
          {python && <PythonCheck key={candidate} call={call} text={text} s={s} value={cases} setValue={setCases} disabled={running || !!busy} run={() => runPython()}/>}
           <ReviewStats s={s} exact={a?.Requirements.join("\n")===text} running={running} />
           <Evidence s={s} text={text} ide={ide} cases={cases} python={python} />{" "}
          {s.Tools.Enabled && (
            <label>
              후보별 반복 검증 · {s.Review[0].Path}
              {s.Review[0].Path.endsWith(".go") &&
                s.Files.includes("go.mod") &&
                " · 전체 패키지 vet 및 테스트"}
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
      {running && <ReviewTimer phase={phase} />}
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
      {!busy && !running && again?.key===retryKey &&
        <button className="btn" onClick={()=>check(again.kind,false,again.follow,null,again.fresh)}>검토 재시도</button>}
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
