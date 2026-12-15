import React, { useState, useEffect } from "react";
import { LogOut, LockKeyhole } from "lucide-react";
import "./access.css";

export const shared = document.documentElement.hasAttribute("data-shared");
export let key = shared ? "" : location.hash.slice(1);
export let identity = null;
let oneTime = shared
  ? new URLSearchParams(location.hash.slice(1)).get("lab")
  : null;
if (oneTime) history.replaceState(null, "", location.pathname);
let update = () => {};
export const can = (action) => !shared || !!identity?.Permissions[action];
let clear = () => {};
export function expire(token) {
  if (shared && key && token === key) {
    key = "";
    identity = null;
    clear();
  }
}
async function request(path, payload) {
  const token = key;
  const res = await fetch(path, {
    method: "POST",
    headers: { "X-Kiki": token || "login" },
    body: JSON.stringify(payload),
  });
  if (res.status === 401) expire(token);
  if (!res.ok)
    throw Error(
      res.status === 429
        ? "잠시 후 다시 시도하세요."
        : "계정과 프로젝트의 접근 권한을 확인하세요.",
    );
  return res.json();
}
export function SessionButton() {
  const [html, show] = useState(null),
    [issue, note] = useState("");
  if (!identity) return null;
  async function activate() {
    if (
      !confirm(
        "할당된 작업공간을 확인했나요? 허용된 편집 및 실행 기능을 활성화합니다.",
      )
    )
      return;
    try {
      const data = await request("/lab/activate");
      identity = { ...data, Key: key };
      update(identity);
    } catch {
      note("연결을 확인하세요.");
    }
  }
  async function preview() {
    try {
      const data = await request("/api", {
        Action: "labPreview",
        Confirmed: true,
      });
      show(data.HTML);
    } catch {
      note("서비스에 연결할 수 없습니다.");
    }
  }
  return (
    <>
      {identity.Lab && (
        <>
          <button
            className="yellow"
            onClick={() => show("")}
            aria-label="터미널랩 자원"
          >
            랩 · {identity.Active ? "연결됨" : "읽기"}
          </button>
          {html !== null && (
            <dialog open className="labDialog">
              <div className="row">
                <b>터미널랩 작업공간</b>
                <span className="grow" />
                <button onClick={() => show(null)}>닫기</button>
              </div>
              <p>
                {identity.Scope.User} · {identity.Scope.Project}
              </p>
              <p>
                VM {identity.Scope.Resource} · {identity.Scope.Workspace}
              </p>
              <code>{identity.Root}</code>
              <small>{new Date(identity.Expires).toLocaleString()}까지</small>
              <p>{identity.Active ? "연결됨" : "읽기 전용으로 열었습니다."}</p>
              {!identity.Active ? (
                <button
                  className="primary"
                  onClick={async () => {
                    await activate();
                    show(null);
                  }}
                >
                  허용된 기능 활성화
                </button>
              ) : (
                identity.Preview && (
                  <button className="btn" onClick={preview}>
                    서비스 미리보기
                  </button>
                )
              )}
              {html && (
                <iframe
                  title="서비스 응답"
                  sandbox=""
                  referrerPolicy="no-referrer"
                  srcDoc={
                    `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; form-action 'none'; base-uri 'none'">` +
                    html
                  }
                />
              )}
              {issue && <p role="alert">{issue}</p>}
            </dialog>
          )}
        </>
      )}
      <button
        title={identity.Scope.User + " · " + identity.Scope.Project}
        aria-label="로그아웃"
        onClick={async () => {
          if (!confirm("보관하지 않은 검토와 편집 내용을 닫고 로그아웃할까요?"))
            return;
          const token = key;
          try {
            await request("/logout");
            expire(token);
          } catch {
            if (key) alert("로그아웃을 확인할 수 없습니다. 연결을 확인하세요.");
          }
        }}
      >
        <LogOut />
        <span className="userName cut">{identity.Scope.User}</span>
      </button>
    </>
  );
}
export function Access({ children }) {
  const [portal, mode] = useState(!!oneTime),
    [session, set] = useState(null),
    [error, fail] = useState(""),
    [busy, wait] = useState(false);
  useEffect(() => {
    if (!session) return;
    update = set;
    clear = () => {
      set(null);
      mode(false);
      fail("세션이 종료되었습니다.");
    };
    const timer = setInterval(() => request("/identity").catch(() => {}), 5000);
    const expiry = setTimeout(
      () => expire(session.Key),
      Math.max(0, Date.parse(session.Expires) - Date.now()),
    );
    const leave = () => {
      if (key)
        fetch("/logout", {
          method: "POST",
          headers: { "X-Kiki": key },
          keepalive: true,
        }).catch(() => {});
    };
    addEventListener("pagehide", leave);
    return () => {
      clearInterval(timer);
      clearTimeout(expiry);
      removeEventListener("pagehide", leave);
    };
  }, [session]);
  if (!shared) return children;
  if (session)
    return (
      <React.Fragment key={String(session.Active)}>{children}</React.Fragment>
    );
  async function login(e) {
    e.preventDefault();
    const body = Object.fromEntries(new FormData(e.currentTarget));
    wait(true);
    fail("");
    try {
      const data = await request(portal ? "/lab/exchange" : "/login", body);
      oneTime = null;
      key = data.Key;
      identity = data;
      set(data);
    } catch (err) {
      fail(err.message);
    } finally {
      wait(false);
    }
  }
  return (
    <div className="accessPage">
      <form onSubmit={login}>
        <div className="row yellow">
          <LockKeyhole /> KIKI Editor
        </div>
        <h1>{portal ? "터미널랩 연결" : "작업공간 로그인"}</h1>
        {portal ? (
          <>
            <small>
              포털에서 발급받은 일회성 코드로 할당 자원을 확인하세요.
            </small>
            <label>
              일회성 코드
              <input
                name="Code"
                defaultValue={oneTime || ""}
                type="password"
                autoComplete="off"
                required
              />
            </label>
          </>
        ) : (
          <>
            <small>관리자가 지정한 계정과 프로젝트로 접속하세요.</small>
            <label>
              계정
              <input name="User" autoFocus autoComplete="username" required />
            </label>
            <label>
              비밀번호
              <input
                name="Password"
                type="password"
                autoComplete="current-password"
                required
              />
            </label>
            <label>
              프로젝트
              <input name="Project" required />
            </label>
          </>
        )}
        {error && <p role="alert">{error}</p>}
        <button disabled={busy} className="primary">
          {busy ? "확인 중…" : portal ? "읽기 전용으로 연결" : "로그인"}
        </button>
        <button
          className="btn"
          type="button"
          disabled={busy}
          onClick={() => {
            mode(!portal);
            fail("");
          }}
        >
          {portal ? "계정 로그인" : "터미널랩 연결"}
        </button>
        <small>새로고침하면 다시 로그인해야 합니다.</small>
      </form>
    </div>
  );
}
