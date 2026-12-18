import React, { useState, useEffect, useRef } from "react";
import {
  Folder,
  FileCode2,
  FolderPlus,
  Upload,
  Download,
  Trash2,
  GitBranch,
  FilePlus2,
  ChevronRight,
  Boxes,
} from "lucide-react";
import "./storage.css";
function size(n) {
  return n < 1024
    ? n + " B"
    : n < 1048576
      ? (n / 1024).toFixed(1) + " KiB"
      : (n / 1048576).toFixed(1) + " MiB";
}
export function Storage({
  s,
  call,
  dirty,
  refresh,
  close,
  review,
  git,
  openFolder,
  local,
  tick,
}) {
  const [dir, go] = useState("."),
    [data, set] = useState(null),
    [error, fail] = useState(""),
    [kind, action] = useState(""),
    [name, rename] = useState(""),
    [draft, stage] = useState(null),
    [busy, wait] = useState(false),
    [message, note] = useState("");
  const picker = useRef(),
    committedTicket = useRef(null),
    seq = useRef(0);
  const path = (n) => (dir === "." ? n : dir + "/" + n);
  const api = (Choice, Path, extra = {}) =>
    call("storage", { Choice, Path, Version: s.Version, ...extra });
  useEffect(() => {
    const id = ++seq.current;
    set(null);
    stage(null);
    action("");
    fail("");
    api("list", dir)
      .then((x) => {
        if (id === seq.current) set(x);
      })
      .catch((e) => {
        if (id === seq.current) fail(e.message);
      });
    return () => {
      seq.current++;
    };
  }, [dir, tick, s.Version]);
  useEffect(() => {
    if (!draft) return;
    return () => {
      // Successful creation consumes the ticket and advances the server version.
      if (committedTicket.current === draft.Ticket) return;
      api("cancel", "", { Lang: draft.Ticket }).catch(() => {});
    };
  }, [draft]);
  const blocked = dirty || busy || !data || data.Single;
  const parts = dir === "." ? [] : dir.split("/");
  async function perform(fn) {
    if (busy) return;
    wait(true);
    fail("");
    note("");
    try {
      await fn();
    } catch (e) {
      fail(e.message);
    } finally {
      wait(false);
    }
  }
  function enter(next) {
    go(next);
    note("");
    fail("");
    stage(null);
    action("");
  }
  function begin(key) {
    action(key);
    rename("");
    fail("");
    note("");
    stage(null);
  }
  async function submit(e) {
    e.preventDefault();
    const n = name.trim();
    if (!n || /[\\/]/.test(n) || n === ".." || n === ".") {
      fail("경로 대신 이름 하나를 입력하세요.");
      return;
    }
    await perform(async () => {
      if (kind === "mkdir") {
        if (!confirm(path(n) + " 폴더를 만들까요?")) return;
        await api("mkdir", path(n), { Confirmed: true });
        action("");
        await refresh();
        note(n + " 폴더를 만들었습니다.");
      } else {
        stage(await api(kind, path(n)));
        action("");
      }
    });
  }
  async function upload(e) {
    if (blocked) return;
    const f = e.target.files[0];
    e.target.value = "";
    if (!f) return;
    begin("");
    await perform(async () => {
      if (f.size > 131072)
        throw Error("최대 128 KiB의 UTF-8 텍스트 파일을 선택하세요.");
      let text;
      try {
        text = new TextDecoder("utf-8", {
          fatal: true,
          ignoreBOM: true,
        }).decode(await f.arrayBuffer());
      } catch {
        throw Error("UTF-8 텍스트 파일을 선택하세요.");
      }
      if (text.includes("\0"))
        throw Error("바이너리 파일은 지원하지 않습니다.");
      const Path = path(f.name);
      if (data.Rows.some((x) => x.Name === f.name && !x.Folder)) {
        const { Base } = await call("read", { Path });
        if (Base === text) throw Error("저장된 파일과 내용이 같습니다.");
        await review({ Path, Base, Text: text });
        return;
      }
      stage(await api("upload", Path, { Text: text }));
    });
  }
  function download(row) {
    perform(async () => {
      const { Base } = await call("read", { Path: path(row.Name) });
      const url = URL.createObjectURL(
        new Blob([Base], { type: "application/octet-stream" }),
      );
      const link = document.createElement("a");
      link.href = url;
      link.download = row.Name;
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 5000);
    });
  }
  function remove(row) {
    perform(async () => {
      if (
        !confirm(path(row.Name) + " 폴더를 삭제할까요? 빈 폴더만 삭제됩니다.")
      )
        return;
      await api("rmdir", path(row.Name), { Confirmed: true });
      await refresh();
      note("빈 폴더를 삭제했습니다.");
    });
  }
  function commit() {
    perform(async () => {
      const result = await api("create", "", {
        Lang: draft.Ticket,
        Confirmed: true,
      });
      committedTicket.current = draft.Ticket;
      stage(null);
      await refresh(result.Path);
      close();
    });
  }
  return (
    <div className="fileShelf">
      <div className="spaceSummary">
        <div>
          <small>
            {data?.Limit ? "내 저장소 사용량" : "편집 가능한 파일 용량"}
          </small>
          <strong>
            {data ? size(data.Used) : "…"}{" "}
            {data?.Limit > 0 && <small>/ {size(data.Limit)}</small>}
          </strong>
          {data?.Limit > 0 && (
            <progress
              aria-label="저장소 사용 비율"
              max={data.Limit}
              value={data.Used}
            />
          )}
        </div>
        <div>
          <small>전체 파일</small>
          <strong>{data?.Files ?? "–"}</strong>
        </div>
        {local ? (
          <button className="btn" onClick={git} disabled={busy || !!draft}>
            <GitBranch />
            Git 연결
          </button>
        ) : (
          <small>
            {s.Beta
              ? "개인 작업공간 · Git 실행 차단"
              : "Git 연결은 로컬 -tools에서 사용"}
          </small>
        )}
      </div>
      {data?.Single && (
        <p>
          단일 파일 모드입니다. 폴더로 열면 새 프로젝트와 파일을 관리할 수
          있습니다.
        </p>
      )}
      {!draft && (
        <>
          <div className="fileActions">
            <button
              className="primary"
              disabled={blocked}
              onClick={() => begin("project")}
            >
              <Boxes />새 프로젝트
            </button>
            <button
              className="btn"
              disabled={blocked}
              onClick={() => begin("mkdir")}
            >
              <FolderPlus />새 폴더
            </button>
            <button
              className="btn"
              disabled={blocked}
              onClick={() => begin("blank")}
            >
              <FilePlus2 />새 파일
            </button>
            <button
              className="btn"
              disabled={blocked}
              onClick={() => picker.current.click()}
            >
              <Upload />
              업로드
            </button>
            <input
              disabled={blocked}
              aria-label="업로드할 파일"
              hidden
              type="file"
              ref={picker}
              onChange={upload}
            />
          </div>
          {kind && (
            <form onSubmit={submit} className="projectLine">
              <input
                aria-label="저장소 이름"
                autoFocus
                maxLength={100}
                placeholder={
                  {
                    mkdir: "폴더 이름",
                    project: "프로젝트 이름",
                    blank: "파일 이름과 확장자",
                  }[kind]
                }
                value={name}
                onChange={(e) => rename(e.target.value)}
              />
              <button className="primary" disabled={blocked || !name.trim()}>
                {kind === "mkdir" ? "폴더 만들기" : "생성 내용 확인"}
              </button>
              <button className="btn" type="button" onClick={() => begin("")}>
                취소
              </button>
            </form>
          )}
          <nav aria-label="현재 폴더">
            <button disabled={busy} onClick={() => enter(".")}>
              작업공간
            </button>
            {parts.map((x, i) => (
              <React.Fragment key={i}>
                <ChevronRight />
                <button
                  disabled={busy}
                  onClick={() => enter(parts.slice(0, i + 1).join("/"))}
                >
                  {x}
                </button>
              </React.Fragment>
            ))}
          </nav>
          {local && dir !== "." && (
            <button
              className="btn"
              disabled={busy || dirty}
              onClick={() => openFolder(dir)}
            >
              이 폴더를 별도 프로젝트로 열기
            </button>
          )}
          <div className="storageRows">
            {data?.Rows.map((row) => (
              <div key={row.Name} className="storageRow">
                <button
                  className="storageName"
                  disabled={busy || (!row.Folder && dirty)}
                  onClick={() =>
                    row.Folder
                      ? enter(path(row.Name))
                      : perform(async () => {
                          await refresh(path(row.Name));
                          close();
                        })
                  }
                >
                  {row.Folder ? <Folder className="yellow" /> : <FileCode2 />}
                  <span>{row.Name}</span>
                </button>
                <small>{row.Folder ? "폴더" : size(row.Size)}</small>
                {row.Folder ? (
                  <button
                    disabled={blocked}
                    title="빈 폴더 삭제"
                    aria-label={row.Name + " 빈 폴더 삭제"}
                    onClick={() => remove(row)}
                  >
                    <Trash2 />
                  </button>
                ) : (
                  <button
                    disabled={busy}
                    title="저장본 다운로드"
                    aria-label={row.Name + " 다운로드"}
                    onClick={() => download(row)}
                  >
                    <Download />
                  </button>
                )}
              </div>
            ))}
            {data && !data.Rows.length && <p>표시할 파일이 없습니다.</p>}
          </div>
          <small>
            UTF-8 텍스트 · 파일당 128 KiB까지 · 같은 이름의 파일은 변경 검토로
            열립니다.
          </small>
        </>
      )}
      {draft && (
        <div className="storageDraft">
          <b>
            {draft.Path}
            {draft.Kind === "project" ? "/index.html" : ""}
          </b>
          <pre>{draft.Text || "빈 파일"}</pre>
          <div className="projectLine">
            <small className="grow">
              {size(new TextEncoder().encode(draft.Text).length)} · 아직
              저장되지 않았습니다.
            </small>
            <button className="btn" disabled={busy} onClick={() => stage(null)}>
              취소
            </button>
            <button className="primary" disabled={blocked} onClick={commit}>
              승인 후 생성
            </button>
          </div>
        </div>
      )}
      {error && (
        <p className="red" role="alert">
          {error}
        </p>
      )}
      {message && (
        <small className="green" role="status">
          {message}
        </small>
      )}
    </div>
  );
}
