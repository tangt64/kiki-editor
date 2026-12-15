import { identity } from "./access";
import React, { useState } from "react";
import {
  SlidersHorizontal,
  BrainCircuit,
  TerminalSquare,
  Network,
  RotateCcw,
} from "lucide-react";
import "./settings.css";
export const defaults = {
  size: 16,
  tab: 4,
  delay: 450,
  tabs: false,
  wrap: false,
  auto: false,
  theme: "graphite",
  git: true,
  shell: "default",
  mode: "debug",
  budget: 0,
};
const sections = [
  ["편집기", SlidersHorizontal],
  ["AI 및 검토", BrainCircuit],
  ["빌드·터미널", TerminalSquare],
  ["연결·Git", Network],
];
export function Preferences({ s, state, call, D, locked, show }) {
  const p = s.Preferences;
  const [scope, choose] = useState("user"),
    [section, select] = useState(0),
    [draft, update] = useState({ user: p.User, project: p.Project }),
    [waiting, setWaiting] = useState(false),
    [error, warn] = useState("");
  const values = draft[scope],
    project = scope === "project";
  const initial = {
    ...defaults,
    writer: p.Writer,
    reviewer: p.Reviewer,
    limit: p.Limit,
  };
  const inherited = { ...initial, ...(project ? draft.user : {}) };
  const change = (k, v) => {
    const next = { ...values };
    if (v === undefined || v === "") delete next[k];
    else next[k] = v;
    update({ ...draft, [scope]: next });
  };
  const dirty = Object.keys(draft).some(
    (k) =>
      JSON.stringify(draft[k]) !==
      JSON.stringify(k === "user" ? p.User : p.Project),
  );
  const source = (k) =>
    k in values
      ? project
        ? "프로젝트"
        : "사용자"
      : project && k in draft.user
        ? "사용자"
        : ["limit", "writer", "reviewer"].includes(k)
          ? "서버 기본값"
          : "기본값";
  function field(k, title, choices, extra = {}) {
    const value = values[k] ?? inherited[k];
    const common = {
      "aria-label": title,
      id: "pref-" + k,
      value,
      onChange: (e) => change(k, e.target.value),
    };
    return (
      <div className="prefRow">
        <div>
          <label htmlFor={common.id}>{title}</label>
          <small>
            {source(k)}
            {!project && k in draft.project
              ? " · 이 프로젝트에서 재정의됨"
              : ""}
          </small>
        </div>
        {Array.isArray(choices) ? (
          <select
            {...common}
            onChange={(e) =>
              change(
                k,
                k === "tab" || k === "delay" ? +e.target.value : e.target.value,
              )
            }
          >
            {choices.map(([val, name]) => (
              <option key={val} value={val}>
                {name}
              </option>
            ))}
          </select>
        ) : choices === "toggle" ? (
          <input
            type="checkbox"
            {...common}
            checked={value}
            onChange={(e) => change(k, e.target.checked)}
          />
        ) : (
          <input
            type={choices}
            {...common}
            {...extra}
            onChange={(e) =>
              change(
                k,
                choices === "number" && e.target.value !== ""
                  ? Number(e.target.value)
                  : e.target.value,
              )
            }
          />
        )}
        <button
          type="button"
          className="prefUndo"
          disabled={!(k in values)}
          aria-label={title + " 재설정"}
          title="상위 설정 사용"
          onClick={() => change(k, undefined)}
        >
          <RotateCcw size={13} />
        </button>
      </div>
    );
  }
  async function save(e) {
    e.preventDefault();
    setWaiting(true);
    warn("");
    try {
      const next = await call("settings", {
        Choice: scope,
        Confirmed: true,
        Settings: values,
        Version: s.Version,
      });
      state(next);
      D("");
    } catch (err) {
      warn(err.message);
    } finally {
      setWaiting(false);
    }
  }
  const shellOptions = [
    ["default", "자동 선택"],
    ...["powershell", "pwsh", "cmd", "bash", "sh"]
      .filter(
        (n) => s.Tools.Programs[n] || n === (values.shell ?? inherited.shell),
      )
      .map((n) => [n, n]),
  ];
  return (
    <form className="settingsForm" onSubmit={save}>
      <div className="scopeTabs">
        {["user", "project"].map((k) => (
          <button
            type="button"
            key={k}
            aria-pressed={scope === k}
            disabled={waiting || (dirty && scope !== k)}
            onClick={() => choose(k)}
          >
            {k === "user" ? "사용자 기본값" : "프로젝트 · " + s.Project}
          </button>
        ))}
      </div>
      <div className="prefLayout">
        <div className="prefMenu">
          {sections.map(([title, Icon], i) => (
            <button
              key={title}
              type="button"
              aria-pressed={section === i}
              onClick={() => select(i)}
            >
              <Icon size={16} />
              {title}
            </button>
          ))}
        </div>
        <div className="prefBody">
          <h3>{sections[section][0]}</h3>
          {section === 0 && (
            <>
              {field("theme", "테마", [
                ["graphite", "Graphite Yellow"],
                ["midnight", "Midnight"],
                ["contrast", "고대비"],
              ])}
              {field("size", "글자 크기 (px)", "number", { min: 12, max: 24 })}
              {field("tab", "들여쓰기", [
                [2, "2칸"],
                [4, "4칸"],
                [8, "8칸"],
              ])}
              {field("tabs", "탭 문자 사용", "toggle")}
              {field("wrap", "자동 줄바꿈", "toggle")}
              {field("auto", "검토 전 자동 포맷", "toggle")}
              <p>
                Ctrl+, 설정　·　Ctrl+Space 자동완성　·　F12 정의
                이동　·　Shift+Alt+F 포맷
              </p>
            </>
          )}
          {section === 1 && (
            <>
              <p>
                모델 서버 · {p.Endpoint || "KIKI_URL 미설정"}
                <br />
                주소와 인증 키는 서버 환경에서 관리합니다.
              </p>
              {field("writer", "생성 모델", "text", {
                placeholder: "KIKI_MODEL",
                maxLength: 128,
              })}
              {field("reviewer", "검토 모델", "text", {
                placeholder: "생성 모델 사용",
                maxLength: 128,
              })}
              {field("delay", "반복 검사 대기", [
                [450, "0.45초"],
                [1000, "1초"],
                [2500, "2.5초"],
              ])}
              {field("limit", "검토 호출 상한 (회)", "number", {
                min: 1,
                max: p.Limit,
              })}
              {field("budget", "예상 비용 상한 ($)", "number", {
                min: 0,
                max: 10000,
                step: 0.001,
              })}
              <p>
                세션 기준이며 가장 낮은 한도를 적용합니다. 비용은 0이면 제한하지
                않습니다. 요율과 보고된 토큰으로 추정해 다음 호출을 제한합니다.
                실제 청구액과 다를 수 있습니다.
              </p>
              <p>
                반복 검사와 격리 환경은 Assistant에서 전송 대상을 확인한 뒤
                작업별로 켭니다. 오류 수정은 단계당 최대 3회입니다.
              </p>
            </>
          )}
          {section === 2 && (
            <>
              {field("mode", "기본 빌드 모드", [
                ["debug", "Debug"],
                ["release", "Release"],
              ])}
              {field("shell", "새 터미널 셸", shellOptions)}
              <p>
                {s.Tools.Host} ·{" "}
                {s.Tools.Enabled
                  ? "개발 도구 활성화"
                  : "개발 도구 비활성 · 신뢰하는 프로젝트에서 -tools로 시작하세요."}
              </p>
              <div className="prefTools">
                {Object.keys(s.Tools.Programs)
                  .sort()
                  .map((n) => (
                    <span key={n} title={s.Tools.Programs[n]}>
                      {n}
                    </span>
                  ))}
              </div>
              <p>빌드와 터미널 실행은 별도 확인이 필요합니다.</p>
            </>
          )}
          {section === 3 && (
            <>
              {field("git", "Git 상태 표시", "toggle")}
              <p>SSH · {s.Remote || "로컬 작업공간"}</p>
              <button
                type="button"
                className="btn"
                disabled={dirty || locked || !s.Tools.Enabled || !!s.Remote}
                onClick={() => show("workspace")}
              >
                SSH 작업공간 관리
              </button>
              <p>
                SSH 연결은 로컬 도구 모드에서 관리합니다. 상단 폴더 버튼에서 Git
                서버를 등록할 수 있습니다.
              </p>
              <h4>터미널랩</h4>
              <p>
                {p.LabHost || "관리자 주소 미설정"}
                <br />
                {identity?.Lab
                  ? identity.Scope.Project +
                    " · " +
                    identity.Scope.Resource +
                    " 연결됨"
                  : "공유 로그인 화면에서 터미널랩 연결을 선택하세요."}
              </p>
              <p>
                관리자 환경 변수 KIKI_LAB_URL에 지정한 서버를 표시합니다. 이
                화면에서 인증 요청을 보내지 않습니다.
              </p>
            </>
          )}
        </div>
      </div>
      {(error || p.Problem || locked) && (
        <p role="alert">
          {error ||
            p.Problem ||
            "읽기 전용 · 진행 중인 작업과 검토를 마친 뒤 변경할 수 있습니다."}
        </p>
      )}
      <div className="prefFooter">
        <button
          type="button"
          disabled={locked || waiting}
          onClick={() => update({ ...draft, [scope]: {} })}
        >
          {project ? "프로젝트 초기화" : "사용자 초기화"}
        </button>
        <span className="grow" />
        <button type="button" onClick={() => D("")}>
          취소
        </button>
        <button
          className="primary"
          disabled={locked || waiting || !dirty}
          type="submit"
        >
          설정 저장
        </button>
      </div>
    </form>
  );
}
