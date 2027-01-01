import React, { useEffect, useState } from "react";
import { FolderOpen, Star, GitBranch, RefreshCw } from "lucide-react";
import { Storage } from "./storage";
import { Workspace } from "./workspace";
import "./projects.css";
const labels = {
  init: "현재 폴더에 Git 저장소 만들기",
  stage: "스테이징",
  unstage: "스테이징 해제",
  commit: "커밋",
  fetch: "Fetch",
  pull: "Pull",
  push: "Push",
  origin: "origin 등록",
  open: "열기",
  clone: "복제 후 열기",
  compare: "보관 코드 비교",
  save: "검토 보관",
  resume: "검토 복원",
  delete: "보관본 삭제",
};
export function Projects({
  s,
  call,
  dirty,
  refresh,
  close,
  rules,
  setRules,
  review,
  storage,
}) {
  const pending = !!s.Review?.length,
    local =
      s.Tools.Enabled && !s.Remote && !pending && !(s.Plan?.length > s.Step);
  const [tick, bump] = useState(0);
  const [tab, select] = useState(
      storage ? 4 : local ? 0 : s.Beta && !pending ? 4 : 3,
    ),
    [r, repo] = useState(null),
    [j, journal] = useState(null),
    [slot, choose] = useState(0),
    [comparison, compare] = useState(null),
    [msg, note] = useState(""),
    [error, fail] = useState(""),
    [busy, wait] = useState(false),
    [path, target] = useState(""),
    [url, address] = useState(""),
    [message, write] = useState(""),
    [trust, tools] = useState(false),
    [lastURL, setLastURL] = useState(""),
    [includeQA,shareQA]=useState(!!s.PendingQA),[days, keep] = useState(7);
  const api = (Choice, data = {}) =>
    call(
      ["save", "delete", "resume", "archive", "compare"].includes(Choice)
        ? "journal"
        : "repository",
      {
        Choice: Choice === "archive" ? "info" : Choice,
        Version: s.Version,
        Confirmed: true,
        Slot: slot,
        ...data,
      },
    );
  async function reload() {
    fail("");
    try {
      if (tab === 4) {
        bump((n) => n + 1);
        return;
      }
      if (tab === 3) {
        compare(null);
        journal(null);
        journal(await api("archive"));
      } else if (local && tab !== 1) repo(await api("info"));
    } catch (e) {
      fail(e.message);
    }
  }
  useEffect(() => {
    reload();
  }, [tab, s.Version, slot]);
  async function run(action, file = "", text = "") {
    const archive = ["save", "delete", "resume", "compare"].includes(action);
    const opening = action === "open" || action === "clone";
    const detail = archive
      ? action === "compare"
        ? j?.Conflict?"현재 디스크 파일과 보관한 후보를 비교합니다.":"보관된 원본과 후보를 화면에 표시합니다."
        : action === "save"
          ? "원본·후보·요구사항과 검사 근거"+(includeQA?" 및 문답·힌트":"")+"를 이 컴퓨터에 평문으로 보관합니다. 선택한 칸의 보관본을 교체합니다."
          : action === "resume"
            ? "기존 검사와 결정은 기록으로만 남고 블록을 다시 검토합니다."
            : "선택한 칸의 보관본을 삭제합니다."
      : [
          file,
          text,
          opening
            ? trust
              ? "신뢰한 폴더에 도구 실행 권한을 부여합니다."
              : "새 탭에서 열기"
            : r?.Branch,
          action === "commit"
            ? r.Changes.filter((x) => !" ?".includes(x[0])).join("\n")
            : "",
          action === "push"
            ? "현재 브랜치의 커밋을 원격에 게시합니다. " + r.Head
            : "",
        ]
          .filter(Boolean)
          .join("\n");
    if (labels[action] && !confirm(labels[action] + " 진행할까요?\n" + detail))
      return;
    wait(true);
    fail("");
    note("");
    try {
      const v = await api(action, {
        Path: file,
        Text: archive ? j?.Digest || "" : text,
        Lang: r?.Revision,
        Override: trust,
        IncludeQA:action==="save"&&includeQA,
        ID: days,
        Plan: action === "save" ? [rules] : [],
      });
      if (action === "compare") {
        compare(v);
        return;
      }
      if (opening) {
        setLastURL(v.URL);
        window.open(v.URL, "_blank", "noopener,noreferrer");
        note("새 탭을 열었습니다. 팝업이 차단되면 허용하세요.");
        await reload();
      } else if (action === "resume") {
        setRules(j.Rules || j.Audit?.Requirements?.join("\n") || "");
        close();
        await refresh();
      } else if (["star", "forget", "save", "delete"].includes(action)) {
        await reload();
        if(action==="save"||action==="delete"){window.dispatchEvent(new Event("kiki-journal")); if(action==="save"&&includeQA)await refresh()}
        note(
          labels[action] ? labels[action] + " 완료" : "목록을 갱신했습니다.",
        );
      } else {
        if (action === "commit") write("");
        note(labels[action] + " 완료");
        await refresh();
      }
    } catch (e) {
      fail(e.message);
    } finally {
      wait(false);
    }
  }
  function button(a, file = "", text = "", disabled = false) {
    return (
      <button
        className={
          a === "commit" || a === "resume" || a === "open" ? "primary" : "btn"
        }
        disabled={busy || disabled || (dirty && tab === 2)}
        onClick={() => run(a, file, text)}
      >
        {labels[a]}
      </button>
    );
  }
  const input = (name, value, set, example) => (
    <input
      aria-label={name}
      placeholder={example || name}
      value={value}
      onChange={(e) => set(e.target.value)}
    />
  );
  return (
    <section className="projects">
      <div className="projectTabs">
        {["로컬", "SSH", "Git", "검토 보관함", "파일 저장소"].map((name, i) => (
          <button
            key={i}
            disabled={busy}
            aria-pressed={tab === i}
            onClick={() => {
              select(i);
              note("");
            }}
          >
            {name}
          </button>
        ))}
        <span className="grow" />
        <button aria-label="목록 갱신" disabled={busy} onClick={reload}>
          <RefreshCw />
        </button>
      </div>
      {dirty && (
        <p className="yellow">직접 편집한 내용을 먼저 검토하거나 폐기하세요.</p>
      )}
      {tab === 4 ? (
        pending || s.Busy || s.Plan?.length > s.Step || s.Remote ? (
          <p>
            검토와 진행 중인 작업을 마친 뒤 로컬 또는 베타 작업공간에서 열어
            주세요.
          </p>
        ) : (
          <Storage
            {...{ s, call, dirty, refresh, close, review, local, tick }}
            git={() => select(2)}
            openFolder={async (dir) => {
              try {
                const root = await api("info");
                const sep = root.Path.includes("\\") ? "\\" : "/";
                await run(
                  "open",
                  root.Path.replace(/[\\/]$/, "") +
                    sep +
                    dir.split("/").join(sep),
                );
              } catch (e) {
                fail(e.message);
              }
            }}
          />
        )
      ) : tab !== 3 && !local ? (
        <p>
          로컬 -tools 세션에서 검토와 작업 계획을 마친 뒤 사용할 수 있습니다.
        </p>
      ) : tab === 1 ? (
        <Workspace call={call} />
      ) : null}
      {local && r && tab === 0 && (
        <>
          <div className="projectLine">
            <FolderOpen />
            <b className="grow">{r.Path}</b>
            <button className="btn" onClick={() => run("star", r.Path)}>
              {r.Recent.some((x) => x.Path === r.Path && x.Star)
                ? "즐겨찾기 해제"
                : "즐겨찾기"}
            </button>
          </div>
          <h4>작업공간 열기</h4>
          {input("로컬 경로", path, target, "파일 또는 폴더의 절대 경로")}
          <div className="projectLine">
            <label className="grow">
              <input
                type="checkbox"
                checked={trust}
                onChange={(e) => tools(e.target.checked)}
              />
              신뢰한 프로젝트에 도구 실행 허용
            </label>
            {button("open", path, "", !path)}
          </div>
          <h4>Git 저장소 복제</h4>
          {input(
            "복제 주소",
            url,
            address,
            "https://host/team/project.git 또는 git@host:team/project.git",
          )}
          <div className="projectLine">
            <small className="grow">
              위 경로에 새 폴더를 만듭니다. 인증은 로컬 Git 설정을 사용합니다.
            </small>
            {button("clone", path, url, !url || !path)}
          </div>
          {lastURL && (
            <a
              className="yellow"
              href={lastURL}
              target="_blank"
              rel="noreferrer"
            >
              방금 연 프로젝트로 이동 ↗
            </a>
          )}
          <h4>최근 프로젝트</h4>
          {!r.Recent.length && (
            <small>여기서 연 프로젝트와 즐겨찾기가 표시됩니다.</small>
          )}
          {r.Recent.map((x) => (
            <div key={x.Path} className="projectLine">
              <button
                aria-label="즐겨찾기 전환"
                onClick={() => run("star", x.Path)}
              >
                <Star
                  className={x.Star ? "yellow" : ""}
                  fill={x.Star ? "currentColor" : "none"}
                />
              </button>
              <button
                className="grow projectPath"
                onClick={() => run("open", x.Path)}
              >
                {x.Path}
              </button>
              <button onClick={() => run("forget", x.Path)}>목록 제외</button>
            </div>
          ))}
        </>
      )}
      {local &&
        tab === 2 &&
        r &&
        (!r.Root ? (
          <p>
            로컬 탭에서 Git 저장소의 최상위 폴더를 열거나 현재 폴더에서
            시작하세요.
            {button("init")}
          </p>
        ) : (
          <>
            <div className="projectLine">
              <GitBranch />
              <b className="yellow">{r.Branch || "분리된 HEAD"}</b>
              <small>{r.Head.slice(0, 10)}</small>
              <span className="grow" />
              <small>
                {r.Branches?.filter((b) => b !== r.Branch).join(" · ")}
              </small>
            </div>
            {r.Origin ? (
              <>
                <small>{r.Origin}</small>
                <div className="projectLine">
                  {button("fetch", "", r.Origin)}
                  {button("pull", "", r.Origin, dirty || r.Dirty)}
                  {button("push", "", r.Origin, !r.Head)}
                  <small>Pull은 빠른 병합만 허용합니다.</small>
                </div>
              </>
            ) : r.HasOrigin ? (
              <p>
                origin 주소를 로컬 Git에서 확인하세요. 자격 증명이 포함된 주소와
                별도 push 주소는 지원하지 않습니다.
              </p>
            ) : (
              <>
                <div className="projectLine">
                  {input(
                    "origin 주소",
                    url,
                    address,
                    "HTTPS 또는 Git SSH 주소",
                  )}
                  {button("origin", "", url, !url)}
                </div>
                <small>
                  인증은 Git 자격 증명 관리자 또는 SSH 키를 사용합니다. 토큰을
                  붙여넣지 마세요.
                </small>
              </>
            )}
            <h4>변경 파일 · {r.Changes?.length || 0}</h4>
            {r.Changes?.map((x) => (
              <div key={x} className="projectLine">
                <code className="green">{x.slice(0, 2)}</code>
                <span className="grow">{x.slice(3)}</span>
                {x[1] !== " " &&
                  button(
                    "stage",
                    x.slice(3),
                    "",
                    dirty || !s.Files.includes(x.slice(3)),
                  )}
                {!" ?".includes(x[0]) &&
                  button("unstage", x.slice(3), "", dirty)}
              </div>
            ))}
            <div className="projectLine">
              {input("커밋 메시지", message, write)}
              {button(
                "commit",
                "",
                message,
                dirty || !message.trim() || !r.Staged,
              )}
            </div>
            <h4>최근 커밋</h4>
            {r.Commits?.map((x) => <code key={x}>{x}</code>) || (
              <small>커밋이 없습니다.</small>
            )}
          </>
        ))}
      {tab === 3 && (
        <>
          <small>
            마지막으로 보관하거나 복원한 칸만 현재 검토와 동기화됩니다.
            <select
              aria-label="검토 보관 위치"
              disabled={busy || (!j && !error)}
              value={slot}
              onChange={(e) => {
                journal(null);
                compare(null);
                choose(+e.target.value);
              }}
            >
              {[0, 1, 2, 3, 4].map((n) => (
                <option key={n} value={n}>
                  보관함 {n + 1}
                </option>
              ))}
            </select>
          </small>
          {pending && (
            <div className="projectLine">
              <select
                aria-label="보관 기간"
                value={days}
                onChange={(e) => keep(+e.target.value)}
              >
                {[1, 7, 30].map((d) => (
                  <option value={d} key={d}>
                    {d}일
                  </option>
                ))}
              </select>
              {!s.Remote&&!s.Beta&&<label><input type="checkbox" checked={includeQA} disabled={!!s.PendingQA} onChange={e=>shareQA(e.target.checked)}/>문답 함께 보관</label>}
              {button("save", "", "", !j)}
            </div>
          )}
          {j?.Digest ? (
            <>
              <h4>
                {j.Pending
                  ? "검토 대기"
                  : j.Outcome === "approve"
                    ? "저장 완료"
                    : "폐기됨"}
              </h4>
              <small>{new Date(j.Expires).toLocaleString()}까지 보관</small>
              <p>{j.Prompt || "직접 편집"}</p>
              {j.From&&<small>{j.From} · 문답 {j.Turns||0}개 · 복구 후 재검토</small>}
              <p>{j.Rules || j.Audit?.Requirements?.join("\n")}</p>
              {j.Feedback && <p>재작성 요청 · {j.Feedback}</p>}
              {j.Candidate && <small>후보 {j.Candidate.slice(0, 8)}</small>}
              {j.Conflict && (
                <p role="alert">원본 변경 감지 · 복원을 중단했습니다. 보관 코드 비교에서 최신 파일과 후보를 확인하세요.</p>
              )}
              <div className="projectLine">
                {j.Pending &&
                  button("resume", "", "", dirty || pending || j.Conflict)}
                {j.Pending && button("compare")}
                {button("delete")}
              </div>
              {comparison?.map((d) => (
                <details key={d.Path} open>
                  <summary>{d.Path}</summary>
                  {d.Blocks.map((b) => (
                    <pre className="archiveDiff" key={b.ID}>
                      <small>{j.Conflict?"현재 파일":"원본"} {b.At + 1}행</small>
                      {b.Old?.map((line, i) => (
                        <span className="red" key={"d" + i}>
                          − {line}
                        </span>
                      ))}
                      {b.New?.map((line, i) => (
                        <span className="green" key={"a" + i}>
                          + {line}
                        </span>
                      ))}
                    </pre>
                  ))}
                </details>
              ))}
              <h4>이전 검사와 검토 기록</h4>
              <small>{j.Verification || "실행 검사 기록 없음"}</small>
              {j.Audit?.Checks?.map((x, i) => (
                <p key={i}>
                  {x.Status} · {x.Evidence}
                </p>
              ))}
              {j.History?.slice(-100)
                .reverse()
                .map((x, i) => (
                  <small key={i}>
                    v{x.Version} · {x.Action}
                  </small>
                ))}
            </>
          ) : j ? (
            <p>보관된 검토가 없습니다.</p>
          ) : (
            error && button("delete")
          )}
        </>
      )}
      {error && <p role="alert">{error}</p>}
      <div role="status" className="green">
        {busy ? "처리 중…" : msg}
      </div>
    </section>
  );
}
