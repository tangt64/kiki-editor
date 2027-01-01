import { Comparison } from "./python-check";
import React from "react";

const verdict = { pass: "충족", fail: "미충족", unknown: "미확인" };
const tests = { pass: "통과", fail: "실패", skip: "건너뜀" };
function linked(rule, run) {
  const name = rule.match(/\[([\w./-]+(?:::[\w./-]+)?)\]\s*$/u)?.[1];
  return name ? { name, status: run?.Tests?.[name] } : {};
}
export function Evidence({ s, text, ide, cases, python }) {
  const audit = s.Audit,
    exact = audit?.Requirements.join("\n") === text;
  const rules = text ? text.split("\n") : [];
  const run = s.Execution?.Candidate === s.Candidate ? s.Execution : null;
  const prior = s.Previous;
   const current = run?.Python && run.Python.Inputs===cases && run.Python.Rules.join("\n")===text;
   function pythonStatus(i) {
     const checks = current ? run.Python.Cases.filter(c=>c.Rule===i+1) : [];
     return {name:"Python",status:checks.length ? (checks.every(c=>c.Pass)?"pass":"fail") : undefined};
   }
  const rows = rules.map((rule, i) => {
    const check = exact ? audit.Checks[i] : null;
    const old = prior?.Audit?.Requirements.indexOf(rule) ?? -1;
    const before = old < 0 ? null : prior.Audit.Checks[old];
    return {
      rule,
      check,
      before,
      test: python && run?.Python ? pythonStatus(i) : linked(rule, run),
      last: linked(rule, prior?.Execution),
    };
  });
  const unchecked = rows.filter(
    (x) => !x.test.status || x.test.status === "skip",
  ).length;
  const gap = rows.filter(
    (x) => x.check?.Status === "pass" && x.test.status === "fail",
  ).length;
  return (
    <section className="evidence">
       {rows.length>0 && <Comparison rename={exact && audit.Rename} boundary={exact && audit.Boundary} rows={rows} run={run} current={current}/>}
      <div className="proofSummary">
        <b>요구사항 {rows.length}개</b>
        <small>실행 미확인 {unchecked}개</small>
      </div>
      <small>
        AI 미확인{" "}
        {rows.filter((x) => !x.check || x.check.Status === "unknown").length}개
        · 테스트 실패 {rows.filter((x) => x.test.status === "fail").length}개
      </small>
      <br />
      {!python && <small>
        요구사항 끝에 [TestName]을 적으면 격리된 Go 테스트 결과를 연결합니다.
        이름이 겹치면 [패키지경로::TestName]을 사용하세요. Python unittest는 결과에 표시된 전체 이름을 대괄호에 넣으세요.
      </small>}
      {audit && !exact && (
        <p className="yellow">요구사항 변경 · 다시 검토하세요</p>
      )}
      {gap > 0 && (
        <p role="alert">
          AI가 충족으로 판단했지만 테스트가 실패한 항목 {gap}개
        </p>
      )}
      {exact && audit?.Blocked && (
        <button className="btn" onClick={ide.fix}>
          검토 근거로 수정 요청
        </button>
      )}
      {rows.map(({ rule, check, before, test, last }, i) => (
        <div
          key={i}
          className={
            "finding " +
            (test.status === "fail" ? "fail" : check?.Status || "unknown")
          }
        >
          <strong>
            {i + 1}. {rule}
          </strong>
          <p>
            AI 판단 · {before && verdict[before.Status] + " → "}
            <b>{verdict[check?.Status] || "검토 전"}</b> {check?.Severity}
          </p>
          <p
            className={
              test.status === "fail"
                ? "red"
                : test.status === "pass"
                  ? "green"
                  : "dim"
            }
          >
            실행 · {last.status && tests[last.status] + " → "}
            {tests[test.status] || (test.name ? "미확인" : "테스트 미연결")}
          </p>
          {check && (
            <>
              <p>{check.Evidence}</p>
              <small>{check.Example}</small>
              {check.Path && (
                <button onClick={() => ide.action({ ...check, Column: 1 })}>
                  {check.Path}:{check.Line || 1}
                </button>
              )}
            </>
          )}
          {before && (
            <details>
              <summary>이전 판단 근거</summary>
              {before.Evidence}
            </details>
          )}
        </div>
      ))}
      {prior && (
        <p className="dim">
          이전 후보 {prior.Candidate.slice(0, 8)} ·{" "}
          {prior.Verification || "실행 미확인"}
        </p>
      )}
      {run?.Packages && (
        <details>
          <summary>패키지별 검사 {Object.keys(run.Packages).length}개</summary>
          {Object.entries(run.Packages).map(([name, status]) => (
            <div key={name}>
              {name} · {tests[status]}
            </div>
          ))}
          {Object.entries(run.Tests)
            .filter(([k]) => k.includes("::"))
            .map(([k, v]) => (
              <div key={k}>
                [{k}] · {tests[v]}
              </div>
            ))}
        </details>
      )}
      {run && (
        <p className="dim">
          현재 후보 {s.Candidate.slice(0, 8)} · {run.Path} · {run.Environment} ·{" "}
          {new Date(run.CheckedAt).toLocaleTimeString()}
        </p>
      )}
    </section>
  );
}
