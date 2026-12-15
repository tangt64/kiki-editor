import React, { useState, useEffect } from "react";
import { LogOut, LockKeyhole } from "lucide-react";
import "./access.css";

export const shared = document.documentElement.hasAttribute("data-shared");
export let key = shared ? "" : location.hash.slice(1);
export let identity = null;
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
  if (!identity) return null;
  return (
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
  );
}
export function Access({ children }) {
  const [session, set] = useState(null),
    [error, fail] = useState(""),
    [busy, wait] = useState(false);
  useEffect(() => {
    if (!session) return;
    clear = () => {
      set(null);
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
  if (!shared || session) return children;
  async function login(e) {
    e.preventDefault();
    const body = Object.fromEntries(new FormData(e.currentTarget));
    wait(true);
    fail("");
    try {
      const data = await request("/login", body);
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
        <h1>작업공간 로그인</h1>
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
        {error && <p role="alert">{error}</p>}
        <button disabled={busy} className="primary">
          {busy ? "확인 중…" : "로그인"}
        </button>
        <small>새로고침하면 다시 로그인해야 합니다.</small>
      </form>
    </div>
  );
}
