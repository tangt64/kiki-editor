import React, { useRef, useEffect, useState } from "react";
import {
  ShieldCheck,
  RefreshCw,
  LogOut,
  Users,
  HardDrive,
  Radio,
} from "lucide-react";
import "./admin.css";

const stamp = (v) =>
  new Date(v).toLocaleString("ko-KR", {
    month: "numeric",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
const mib = (n) => (n / 1048576).toFixed(2);
const labels = {
  pause: "발급 일시 중지",
  resume: "발급 재개",
  disconnect: "세션 종료",
  expire: "임시 계정 만료",
};

export default function Admin() {
  const token = useRef("");
  const [data, set] = useState(null),
    [busy, wait] = useState(false),
    [error, fail] = useState(""),
    [filter, choose] = useState("임시");
  function clear() {
    token.current = "";
    set(null);
    fail("");
  }
  useEffect(() => {
    if (!data) return;
    const id = setTimeout(
      clear,
      Math.max(0, Date.parse(data.Expires) - Date.parse(data.Now)),
    );
    addEventListener("pagehide", clear);
    return () => {
      clearTimeout(id);
      removeEventListener("pagehide", clear);
    };
  }, [data]);
  async function update(Action = "status", User = "") {
    if (busy) return;
    if (
      Action !== "status" &&
      !confirm(
        [
          User,
          labels[Action] + " 작업을 진행할까요?",
          Action === "expire" ? "임시 파일이 삭제되며 복구할 수 없습니다." : "",
        ]
          .filter(Boolean)
          .join("\n"),
      )
    )
      return;
    wait(true);
    fail("");
    try {
      const response = await fetch("/api", {
        method: "POST",
        cache: "no-store",
        headers: { "X-Kiki": "admin:" + token.current },
        body: JSON.stringify({ Action, User, Confirmed: Action !== "status" }),
      });
      if (response.status === 403 || response.status === 401) {
        clear();
        fail("관리자 키가 올바르지 않거나 만료되었습니다.");
        return;
      }
      if (!response.ok) throw Error();
      const result = await response.json();
      if (token.current) set(result);
    } catch {
      fail("요청을 처리하지 못했습니다. 상태를 다시 확인하세요.");
    } finally {
      wait(false);
    }
  }
  if (!data)
    return (
      <div className="accessPage">
        <form
          onSubmit={(e) => {
            e.preventDefault();
            token.current = e.currentTarget.elements.secret.value.trim();
            e.currentTarget.reset();
            update();
          }}
        >
          <div className="row yellow">
            <ShieldCheck /> KIKI Editor · 데모용
          </div>
          <h1>데모 관리자</h1>
          <small>
            서버에서 발급한 관리 키로 접속하세요. 키는 발급 후 15분 동안
            유효합니다.
          </small>
          <label>
            관리자 키
            <input
              type="password"
              name="secret"
              required
              autoComplete="off"
              autoFocus
              maxLength={64}
            />
          </label>
          {error && <p role="alert">{error}</p>}
          <button className="primary" disabled={busy}>
            관리자 접속
          </button>
          <a href="/">에디터 로그인으로 돌아가기</a>
        </form>
      </div>
    );
  const trials = data.Rows.filter((r) => r.Trial);
  const sessions = data.Rows.reduce((n, r) => n + r.Sessions, 0);
  const usage = trials.reduce((n, r) => n + Math.max(0, r.Bytes), 0);
  const rows = data.Rows.filter((r) => r.Trial === (filter === "임시"));
  const toggle = data.Paused ? "resume" : "pause";
  return (
    <div className="adminDesk">
      <div className="adminWrap">
        <div className="adminLine">
          <b className="yellow">KIKI Editor　/　데모용</b>
          <span className="grow" />
          <small>{stamp(data.Expires)} 키 만료</small>
          <button className="btn" disabled={busy} onClick={clear}>
            <LogOut />
            나가기
          </button>
        </div>
        <div className="adminLine">
          <h1>데모 관리</h1>
          <span className="grow" />
          <small>{stamp(data.Now)} 기준</small>
          <button className="btn" disabled={busy} onClick={() => update()}>
            <RefreshCw />
            새로고침
          </button>
        </div>
        {error && <p role="alert">{error}</p>}
        <div className="adminStats">
          <div>
            <small>
              <Users />
              임시 계정
            </small>
            <b>
              {trials.length} / {data.Capacity}
            </b>
          </div>
          <div>
            <small>
              <Radio />
              전체 접속 세션
            </small>
            <b>{sessions}</b>
          </div>
          <div>
            <small>
              <HardDrive />
              임시 저장 공간 사용량
            </small>
            <b>{mib(usage)} MiB</b>
          </div>
        </div>
        <div className="adminLine">
          <span className={data.Paused ? "yellow" : "green"}>
            ● 임시 발급 {data.Paused ? "중지" : "허용"}
          </span>
          <small>
            발급 후 1시간 · 서버 재시작 시 임시 계정과 발급 제어가 초기화됩니다.
          </small>
          <span className="grow" />
          <button
            className="btn"
            disabled={busy}
            onClick={() => update(toggle)}
          >
            {labels[toggle]}
          </button>
        </div>
        <div className="adminLine">
          {["임시", "초대"].map((f) => (
            <button
              key={f}
              className="btn"
              aria-pressed={f === filter}
              onClick={() => choose(f)}
            >
              {f} 계정
            </button>
          ))}
        </div>
        <div className="adminTable">
          <table>
            <thead>
              <tr>
                {[
                  "계정",
                  "상태",
                  "세션",
                  "만료 시각",
                  "사용량 / 한도",
                  "관리",
                ].map((v) => (
                  <th key={v}>{v}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.User}>
                  <td>{r.User}</td>
                  <td>{r.Status}</td>
                  <td>{r.Sessions}</td>
                  <td>{stamp(r.Until)}</td>
                  <td>
                    {r.Bytes < 0 ? "—" : mib(r.Bytes)} / {r.Limit / 1048576} MiB
                  </td>
                  <td>
                    <button
                      disabled={busy || !r.Sessions}
                      onClick={() => update("disconnect", r.User)}
                    >
                      세션 종료
                    </button>
                    {r.Trial && (
                      <button
                        className="red"
                        disabled={busy}
                        onClick={() => update("expire", r.User)}
                      >
                        임시 계정 만료
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {!rows.length && <p>표시할 계정이 없습니다.</p>}
        </div>
        {filter === "초대" && (
          <small>
            초대 계정의 발급과 권한 변경은 서버 CLI에서 관리합니다. 개인 파일
            사용량은 조회하지 않습니다.
          </small>
        )}
        <h2>최근 관리 작업</h2>
        {data.Events?.length ? (
          data.Events.map((e, i) => (
            <div className="adminLine" key={i}>
              <small>{stamp(e.At)}</small>
              {labels[e.Action]} {e.User}
            </div>
          ))
        ) : (
          <small>서버 시작 후 기록된 작업이 없습니다.</small>
        )}
      </div>
    </div>
  );
}
