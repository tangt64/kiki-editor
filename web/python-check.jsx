import React from "react";

const seconds = ms => (ms/1000).toFixed(2)+"초";
export function ReviewStats({s, exact, running}) {
 const a = s.Audit;
 if (!s.Reviews && !running) return null;
 return <section className="reviewStats" aria-label="검토 성능">
   <header><b>{s.Reviewer || "검토 모델"}</b><span>{running?"검사 중":exact?s.Cached?"캐시 사용":"응답 완료":"이전 검토"}</span></header>
   <div><span>최근 AI<b>{exact?seconds(a.ElapsedMS):"—"}</b></span>
    <span>평균 · {s.Reviews}회<b>{s.Reviews?seconds(s.ReviewMS/s.Reviews):"—"}</b></span>
    <span>캐시 사용<b>{s.CacheHits}회</b></span></div>
   {exact && a.Focus && <small>원본 대비 변경 {a.Focus}행 중심 · 전체 후보 재검토</small>}
   <small>세션 내 완료된 검토 기준 · 재시도 포함</small>
 </section>
}
export function PythonCheck({s, value, setValue, disabled, run, call, text}) {
  const [draft, show] = React.useState(null);
  const [loading, wait] = React.useState(false);
  const [error, warn] = React.useState("");
  React.useEffect(()=>{show(null);warn("")},[text,s.Version]);
  async function suggest(){
    wait(true);warn("");
    try {
     const plan = await call("pythonSuggest",{Version:s.Version,Choice:s.Candidate,Path:s.Review[0].Path,Text:text});
     show({...plan, text, version:s.Version});
    } catch(e){warn(e.message)} finally{wait(false)}
  }
  const valid=draft && draft.version===s.Version && draft.text===text;

  const result = s.Execution?.Candidate === s.Candidate && s.Execution?.Python;
  return (
    <section className="pyCheck">
      <strong>Python 격리 테스트</strong>
      <small>한 줄에 요구사항 번호와 함수 호출, JSON 기댓값을 적으세요.</small>
      <button className="btn" disabled={disabled||loading||!text} onClick={suggest}>경계값 테스트 자동 생성</button>
      <small>정수 비교 · 상하한 · 홀짝 규칙에서 생성 · 모델 전송 없음</small>
      {error && <small role="alert">{error}</small>}
      {valid && <section className="caseDraft">
        <b>테스트 초안 · 기댓값을 확인하세요</b>
        <pre>{draft.Inputs}</pre>
        {!!draft.Skipped?.length && <small>직접 작성 필요 · 요구사항 {draft.Skipped.join(", ")}</small>}
        <button className="btn" disabled={disabled} onClick={()=>{setValue(draft.Inputs);show(null)}}>{value?"기존 사례를 초안으로 교체":"초안 적용"}</button>
        <button disabled={disabled} onClick={()=>show(null)}>취소</button>
      </section>}
      <textarea aria-label="Python 테스트 사례" rows={4} spellCheck={false}
        placeholder={'1 clamp_percent(-1) => 0\n2 progress_bar(45) => "[####------] 45%"'}
        value={value} disabled={disabled} onChange={e=>setValue(e.target.value)} />
      <small>후보 한 파일과 입력값만 전송 · 네트워크 차단 · 저장 안 함</small>
      <button className="btn" disabled={disabled || !value.trim()} onClick={run}>Python 격리 실행 및 테스트</button>
      {result && result.Inputs !== value && <small>사례 변경 · 다시 실행하세요</small>}
    </section>
  );
}

export function Comparison({rows, run, current, boundary, rename}) {
  const count = rows.filter(x=>x.check?.Status==="pass").length;
  const passed = rows.filter(x=>x.test.status==="pass").length;
  const mark={pass:"통과",fail:"실패",skip:"건너뜀"};
  const label={pass:"충족",fail:"미충족",unknown:"미확인"};
  return <section className="checkBoard" aria-label="요구사항 검토 결과 비교">
    {rename && <section className="renameNotice">
      <strong>함수명 변경 · {rename}</strong>
      <small>반환 동작만 검토했습니다. 기존 호출부가 새 이름을 사용하는지 확인하세요.</small>
    </section>}
    <div className="checkRow"><b>요구사항</b><b>AI {count}/{rows.length}</b><b>실행 {passed}/{rows.length}</b></div>
    {rows.map(({rule,check,test},i)=>
      <React.Fragment key={i}><div className="checkRow">
        <span title={rule}>{i+1}. {rule}</span>
        <b className={check?.Status}>{label[check?.Status] || "검토 전"}</b>
        <b className={test.status}>{mark[test.status] || "미확인"}</b>
      </div>
       {boundary?.[i+1] && <div className="boundaryAlert"><b>정적 반례 · 실행과 별도</b><br/>{boundary[i+1]}</div>}
       {check?.Status==="pass" && test.status==="fail" && <div className="boundaryAlert">AI 판단과 실행 불일치 · 수정 필요</div>}
       {check?.Status==="fail" && test.status==="pass" && <div className="boundaryAlert">실행은 통과했지만 AI 판정과 다릅니다. 근거와 테스트 범위를 확인하세요.</div>}
       </React.Fragment>)}
    {current && run?.Python && <>
      <strong className={run.Kind?"red":"green"}>{run.Status} · {seconds(run.Python.ElapsedMS || 0)}</strong>
      {run.Python.Cases.map((c,i)=>
        <div className="pyCase" key={i}><b className={c.Pass?"green":"red"}>{c.Pass?"✓":"×"}</b>
        <code>{run.Python.Inputs.trim().split("\n")[i]}{!c.Pass && " · 실제 "+c.Actual.slice(0,120)}</code></div>)}
    </>}
    {run?.Python && !current && <small>요구사항 또는 사례 변경 · 이전 실행 결과 제외</small>}
    {run && !run.Python && run.Environment==="Python · Podman" && <b className="red">{run.Status}</b>}
  </section>;
}


export function PythonSuite({s, disabled, run, ide}) {
  const [extra, choose] = React.useState([]);
  const required = s.Review.map(item => item.Path).filter(path => path.endsWith(".py"));
  const paths = s.Files.filter(path => path.endsWith(".py"));
  const included = paths.filter(path => required.includes(path) || extra.includes(path));
  const result = s.Execution?.Candidate === s.Candidate ? s.Execution.Suite : null;
  const same = result && result.Files.join("\n") === included.join("\n");
  const hasTest = included.some(path => /(^|\/)test_/.test(path));
  return (
    <section className="pyCheck" aria-label="Python 프로젝트 테스트">
      <strong>Python 프로젝트 테스트</strong>
      <small>변경 파일은 자동 포함됩니다. 가져오는 모듈과 test_*.py를 선택하세요.</small>
      <details>
        <summary>실행 파일 {included.length}/16개</summary>
        {paths.map(path => (
          <label key={path} className="suiteFile">
            <input type="checkbox" checked={included.includes(path)} disabled={disabled || required.includes(path)}
              onChange={event => choose(event.target.checked ? [...extra, path] : extra.filter(item => item !== path))} />
            {path}
          </label>
        ))}
      </details>
      <small>선택 파일을 네트워크가 차단된 Podman 작업자에서 실행합니다.</small>
      <button className="btn" disabled={disabled || !hasTest || included.length > 16}
        onClick={() => run(included)}>Python unittest 실행</button>
      {result && !same && <small>파일 선택이 바뀌었습니다. 현재 범위를 다시 검사하세요.</small>}
      {same && <div className="suiteResults" aria-live="polite">
        <b>{s.Execution.Status} · {seconds(result.ElapsedMS)}</b>
        {(result.Tests || []).map(test => (
          <div key={test.Name} className="suiteResult">
            <span className={test.Status === "fail" ? "red" : test.Status === "pass" ? "green" : "dim"}>
              {{fail:"실패", pass:"통과", skip:"건너뜀"}[test.Status]} · {test.Name}
            </span>
            {test.Status === "fail" && test.Path && <button disabled={disabled}
              onClick={() => ide.action({...test, Column:1})}>실패 위치 · {test.Path}:{test.Line}</button>}
          </div>
        ))}
      </div>}
    </section>
  );
}
