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



export function PythonSuite({s, disabled, run, ide, call, state}) {
  const [extra, choose] = React.useState(s.SuiteScope?.Files || []);
  const [runner, setRunner] = React.useState(s.SuiteScope?.Runner || "unittest");
  const [picked, setPicked] = React.useState(s.SuiteScope?.Selected || null);
  const [saving, setSaving] = React.useState(false);
  const [notice, setNotice] = React.useState("");
  const required = s.Review.map(item => item.Path).filter(path => path.endsWith(".py"));
  const paths = s.Files.filter(path => path.endsWith(".py"));
  const included = paths.filter(path => required.includes(path) || extra.includes(path));
  const result = s.Execution?.Candidate === s.Candidate ? s.Execution.Suite : null;
  const hasTest = included.some(path => /(^|\/)test_|_test\.py$/.test(path));
  const prior = result && s.SuitePrevious?.Suite ? s.SuitePrevious
    : s.RestoredSuite || (s.Previous?.Execution?.Suite ? s.Previous.Execution : null);
  const key = included.slice().sort().join("\n");
  const catalog = runner === "pytest" && s.SuiteCatalog?.Candidate === s.Candidate &&
    s.SuiteCatalog.Files.slice().sort().join("\n") === key ? s.SuiteCatalog : null;
  const selected = catalog && picked !== null ? catalog.Tests.filter(test => picked.includes(test.ID)).map(test => test.ID) : [];
  const same = result && (result.Runner || "unittest") === runner && result.Files.slice().sort().join("\n") === key &&
    (result.Selected || []).slice().sort().join(",") === selected.slice().sort().join(",");
  const unfinished = runner === "pytest" && picked !== null && (!catalog || selected.length === 0);
  const locked = disabled || saving || !hasTest || included.length > 16;

  async function applyScope() {
    setSaving(true);
    setNotice("");
    try {
      const next = await call("pythonScope", {Version:s.Version, Choice:s.Candidate,
        Paths:included, Mode:runner, PythonTests:selected, Confirmed:true});
      state(old => old.Candidate === next.Candidate && old.Version === next.Version ? next : old);
      setNotice("검사 범위 적용 · 검토를 보관하면 함께 저장합니다");
    } catch (e) {
      setNotice(e.message);
    } finally {
      setSaving(false);
    }
  }

  return (
    <section className="pyCheck" aria-label="Python 프로젝트 테스트">
      <strong>Python 프로젝트 테스트</strong>
      <label>테스트 실행기
        <select aria-label="Python 테스트 실행기" value={runner} disabled={disabled || saving}
          onChange={event => {setRunner(event.target.value);setNotice("");}}>
          <option value="unittest">unittest</option>
          <option value="pytest">pytest</option>
        </select>
      </label>
      <small>변경 파일은 자동 포함됩니다. 가져오는 모듈과 테스트 파일을 선택하세요.</small>
      <details>
        <summary>실행 파일 {included.length}/16개</summary>
        {paths.map(path => (
          <label key={path} className="suiteFile">
            <input type="checkbox" checked={included.includes(path)} disabled={disabled || saving || required.includes(path)}
              onChange={event => {choose(event.target.checked ? [...extra, path] : extra.filter(item => item !== path));setNotice("");}} />
            {path}
          </label>
        ))}
      </details>
      <small>선택 파일을 네트워크가 차단된 Podman 작업자에서 실행합니다.</small>
      {runner === "pytest" && <div className="suiteResults">
        <button className="btn" disabled={locked} onClick={() => run(included,runner,[],true)}>pytest 목록 수집</button>
        <small>목록 수집 중 모듈을 격리 환경에서 가져옵니다.</small>
        {catalog && <details open>
          <summary>pytest 사례 {catalog.Tests.length}개 · {picked === null ? "전체 실행" : selected.length+"개 선택"}</summary>
          {catalog.Tests.map(test => <label className="suiteFile" key={test.ID}>
            <input type="checkbox" checked={picked === null || selected.includes(test.ID)} disabled={disabled || saving}
              onChange={event => {
                const checked = picked === null ? catalog.Tests.map(item => item.ID) : selected;
                setPicked(event.target.checked ? [...checked,test.ID] : checked.filter(id => id !== test.ID));
              }} />
            {test.Name}
          </label>)}
        </details>}
        {picked !== null && <button disabled={disabled || saving} onClick={() => setPicked(null)}>전체 실행으로 전환</button>}
        {unfinished && <small>{catalog ? "한 사례 이상 선택하세요." : "현재 변경안과 파일로 목록을 다시 수집하세요."}</small>}
      </div>}
      <button className="btn" disabled={locked || unfinished}
        onClick={() => run(included,runner,selected)}>Python {runner} 실행</button>
      <button className="btn" disabled={locked || unfinished}
        onClick={applyScope}>검사 범위 적용</button>
      {notice && <small aria-live="polite">{notice}</small>}
      {result && !same && <small>파일, 실행기 또는 테스트 선택이 바뀌었습니다. 현재 범위를 다시 검사하세요.</small>}
      {prior && <details className="suiteResults">
        <summary>{s.RestoredSuite ? "보관에서 복구한 실행" : "이전 후보 실행"} · {prior.Status}</summary>
        <small>{prior.Suite.InputsChanged ? "검사 입력이 바뀌었거나 일치 여부를 확인할 수 없습니다." : "이전 실행 기록입니다."} 현재 결과는 다시 실행해 확인하세요.</small>
        <div>{prior.Suite.Files.join(", ")}</div>
        {(prior.Suite.Tests || []).map(test => <div key={test.Name}>{test.Status} · {test.Name}
          {test.Path && " · " + test.Path + ":" + test.Line}</div>)}
      </details>}
      {same && <div className="suiteResults" aria-live="polite">
        <b>{s.Execution.Status} · {seconds(result.ElapsedMS)}</b>
        {result.Image && <small>이미지 {result.Image.slice(0,12)}{result.Profile && " · 잠금 프로필 "+result.Profile}</small>}
        {result.Packages && <details><summary>고정 의존성 {Object.keys(result.Packages).length}개</summary>
          {Object.entries(result.Packages).sort().map(([name, version]) => <div key={name}><code>{name}=={version}</code></div>)}
        </details>}
        {prior?.Suite && <SuiteRunComparison before={prior.Suite} after={result} />}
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
      {s.SuiteRuns?.length > 1 && <SuiteRunHistory runs={s.SuiteRuns} />}
    </section>
  );
}

function SuiteRunHistory({runs}) {
  const [baseline, setBaseline] = React.useState(null);
  const [target, setTarget] = React.useState(null);
  const runKey = run => run.CheckedAt || "";
  const before = runs.find(run => runKey(run) === baseline) || runs.at(-2);
  const after = runs.find(run => runKey(run) === target) || runs.at(-1);
  const options = runs.map((run,i) =>
    <option key={runKey(run)} value={runKey(run)}>#{i+1} · {run.Status}</option>);
  return <details className="suiteResults">
    <summary>보관한 검사 결과 비교 · {runs.length}회</summary>
    <small>이전 실행 기록입니다. 현재 후보의 결과는 다시 실행해 확인하세요.</small>
    <label>기준 실행
      <select value={runKey(before)} onChange={e => setBaseline(e.target.value)}>{options}</select>
    </label>
    <label>비교 실행
      <select value={runKey(after)} onChange={e => setTarget(e.target.value)}>{options}</select>
    </label>
    {before === after ? <small>서로 다른 실행을 고르세요.</small>
      : <SuiteRunComparison before={before.Suite} after={after.Suite} />}
  </details>;
}

function SuiteRunComparison({before, after}) {
  const label = {pass:"통과", fail:"실패", skip:"건너뜀"};
  const testKey = (item, run) => item.ID || ((run.Runner || "unittest") === "unittest" ? item.Name : "");
  const oldRows = before.Tests || [];
  const newRows = after.Tests || [];
  const current = new Map(newRows.map(item => [testKey(item,after),item]).filter(([id]) => id));
  const prior = new Map(oldRows.map(item => [testKey(item,before),item]).filter(([id]) => id));
  const matchingRunner = (before.Runner || "unittest") === (after.Runner || "unittest");
  const changedFiles = before.Files.slice().sort().join("\n") !== after.Files.slice().sort().join("\n");
  const first = before.Packages || {}, next = after.Packages || {};
  const dependencies = [...new Set([...Object.keys(first), ...Object.keys(next)])].sort()
    .filter(name => first[name] !== next[name]);
  const rows = [
    ...oldRows.map(item => [item, matchingRunner ? current.get(testKey(item,before)) : null]),
    ...newRows.filter(item => !matchingRunner || !prior.has(testKey(item,after))).map(item => [null,item]),
  ];
  return <div className="suiteResults" aria-label="Python 실행 결과 비교">
    <b>이전 실행과 비교</b>
    <small>{before.InputDigest === after.InputDigest ? "검사 입력 동일" : "후보 또는 검사 입력 변경"}
      {before.Image !== after.Image || before.Profile !== after.Profile
        ? " · 실행 환경 " + (before.Profile || "") + " " + (before.Image || "").slice(0,12)
          + " → " + (after.Profile || "") + " " + (after.Image || "").slice(0,12) : ""}</small>
    {changedFiles && <small>검사 파일 · {before.Files.join(", ")} → {after.Files.join(", ")}</small>}
    {dependencies.map(name => <small key={name}>의존성 {name} · {first[name] || "없음"} → {next[name] || "없음"}</small>)}
    <table className="suiteCompare">
      <thead><tr><th>테스트</th><th>이전</th><th>현재</th></tr></thead>
      <tbody>{rows.map(([old, next],index) => <tr key={index}>
        <td>{(next || old).Name}</td>
        <td className={old?.Status === "fail" ? "red" : ""}>{label[old?.Status] || "미실행"}</td>
        <td className={next?.Status === "pass" ? "green" : next?.Status === "fail" ? "red" : ""}>{label[next?.Status] || "미실행"}</td>
      </tr>)}</tbody>
    </table>
  </div>;
}
