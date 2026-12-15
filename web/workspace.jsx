import React, { useState, useEffect } from "react";
export function Workspace({ call }) {
  const [list, update] = useState({ Items: {}, Links: {} }),
    [name, setName] = useState(""),
    [host, setHost] = useState(""),
    [root, setRoot] = useState(""),
    [write, setWrite] = useState(false),
    [fav, star] = useState(false),
    [tools, trust] = useState(false),
    [port, setPort] = useState(""),
    [message, note] = useState(""),
    [busy, wait] = useState(false);
  const refresh = () =>
    call("profiles")
      .then(update)
      .catch((e) => note(e.message));
  useEffect(() => {
    refresh();
    const timer = setInterval(refresh, 6000);
    return () => clearInterval(timer);
  }, []);
  async function run(
    a,
    n = name,
    item = { Alias: host, Root: root, Writable: write },
  ) {
    if (
      a === "disconnect" &&
      !confirm("저장하지 않은 변경이 사라질 수 있습니다. 연결을 종료할까요?")
    )
      return;
    wait(true);
    note("");
    try {
      const r = await call(a, {
        Choice: n,
        Text: item.Alias,
        Path: item.Root,
        Override: item.Writable,
        Confirmed: true,
        ID: fav ? 1 : 0,
        Line: Number(port) || 0,
        Lang: tools ? "tools" : "",
      });
      if (a === "browse") note(r);
      await refresh();
    } catch (e) {
      note(e.message);
    } finally {
      wait(false);
    }
  }
  return (
    <div className="audit workspace">
      <fieldset disabled={busy}>
        <legend>SSH 프로필 · 같은 이름으로 저장하면 갱신됩니다</legend>
        <input
          aria-label="프로필 이름"
          placeholder="dev"
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <input
          aria-label="SSH 별칭"
          placeholder="SSH 별칭"
          value={host}
          onChange={(e) => setHost(e.target.value)}
        />
        <input
          aria-label="원격 경로"
          placeholder="/home/dev/project"
          value={root}
          onChange={(e) => setRoot(e.target.value)}
        />
        <label>
          <input
            type="checkbox"
            checked={fav}
            onChange={(e) => star(e.target.checked)}
          />{" "}
          즐겨찾기
        </label>
        <label>
          <input
            type="checkbox"
            checked={write}
            onChange={(e) => setWrite(e.target.checked)}
          />{" "}
          원격 쓰기 허용
        </label>
        <button className="btn" onClick={() => run("register")}>
          프로필 저장
        </button>
        <label>
          <input
            type="checkbox"
            checked={tools}
            onChange={(e) => trust(e.target.checked)}
          />{" "}
          신뢰하는 서버의 빌드·셸·LSP 활성화
        </label>
        <input
          type="number"
          min="1"
          max="65535"
          placeholder="서비스 포트 (선택)"
          aria-label="서비스 포트"
          value={port}
          onChange={(e) => setPort(e.target.value)}
        />
        {Object.entries(list.Items)
          .sort((a, b) => Number(b[1].Favorite) - Number(a[1].Favorite))
          .map(([n, item]) => {
            const link = list.Links[n];
            return (
              <div key={n} className="finding">
                <b>
                  {item.Favorite ? "★ " : ""}
                  {n} · {item.Writable ? "쓰기 허용" : "읽기 전용"}
                </b>
                <br />
                {item.Alias} {item.Root}
                <div className="row">
                  <button
                    className="btn"
                    onClick={() => run("browse", n, item)}
                  >
                    SFTP 목록
                  </button>
                  {link ? (
                    <>
                      <a href={link.URL} target="_blank" rel="noreferrer">
                        {link.URL ? "작업공간 열기" : "연결 중"}
                      </a>
                      {link.Port > 0 && (
                        <a
                          href={"http://127.0.0.1:" + link.Port}
                          target="_blank"
                          rel="noreferrer"
                        >
                          미리보기
                        </a>
                      )}
                      <button
                        className="btn"
                        onClick={() => run("disconnect", n, item)}
                      >
                        연결 종료
                      </button>
                    </>
                  ) : (
                    <button
                      className="btn"
                      onClick={() => run("connect", n, item)}
                    >
                      연결
                    </button>
                  )}
                </div>
              </div>
            );
          })}
      </fieldset>
      {busy && "연결 작업 중…"}
      {message && <pre>{message}</pre>}
    </div>
  );
}
