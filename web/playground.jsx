import React, { useEffect, useRef, useState } from "react";
import { FlaskConical, X, Play, Copy, Square } from "lucide-react";
import { Editor } from "./editor";
import { staticPage } from "./preview";
import { ConnectionError, LocalSessionButton } from "./access";
import { readDraft, writeDraft, localRecovery } from "./local-session";
import { Coach } from "./coach";
import "./playground.css";

const names = {
  py: "Python",
  js: "JavaScript",
  go: "Go",
  c: "C",
  cpp: "C++",
  html: "HTML",
  css: "CSS",
  svg: "SVG",
};
const samples = {
  py: 'for i in range(1, 6):\n    print("★" * i)\n',
  js: 'for (let i = 1; i <= 5; i++) {\n  console.log("★".repeat(i))\n}\n',
  go: 'package main\n\nimport ("fmt"; "strings")\n\nfunc main() {\n  for i := 1; i <= 5; i++ {\n    fmt.Println(strings.Repeat("★", i))\n  }\n}\n',
  c: '#include <stdio.h>\nint main(void) {\n  for(int i=1;i<=5;i++) puts("★★★★★"+3*(5-i));\n}\n',
  cpp: '#include <iostream>\nint main() {\n  for(int i=1;i<=5;i++) std::cout << std::string(i, 42) << "\\n";\n}\n',
  html: "<style>\nbody { background: #131519; color: #ffd34e; text-align: center; font: 24px system-ui; }\n</style>\n<h1>★ KIKI</h1>\n<p>오늘은 무엇을 만들까요?</p>",
  css: "body { background: #131519; color: #ffd34e; }",
  svg: '<svg viewBox="0 0 300 180" xmlns="http://www.w3.org/2000/svg">\n  <circle cx="150" cy="90" r="72" fill="#ffd34e"/>\n</svg>',
};
const sample = (lang) => ({ lang, text: samples[lang] });
const visual = (lang) => ["html", "css", "svg"].includes(lang);
export function sendToBook(book, value) {
  if (book.slots?.[1]?.dirty && !confirm("실험 B의 내용을 교체할까요?"))
    return false;
  book.slots = [book.slots?.[0] || sample("py"), { ...value, dirty: true }];
  book.index = 1;
  return true;
}
export function Standalone({ call }) {
  const [state, set] = useState(),
    book = useRef({});
  function connect() {
    call("state")
      .then(set)
      .catch((e) => set({ error: e.message }));
  }
  useEffect(connect, []);
  return state?.error ? (
    <ConnectionError error={state.error} retry={connect} />
  ) : state ? (
    <Playground state={state} call={call} book={book.current} />
  ) : (
    "Playground 준비 중"
  );
}
function Result({ item }) {
  const { result: r, lang, text } = item;
  if (visual(lang))
    return (
      <iframe
        sandbox=""
        title="정적 미리보기"
        srcDoc={staticPage(text, lang)}
      />
    );
  if (!r)
    return <div className="pgEmpty">실행하면 이곳에 출력이 표시됩니다.</div>;
  return (
    <>
      <div
        className="pgStatus"
        style={{
          color: r.running
            ? "var(--gold)"
            : r.OK
              ? "var(--green)"
              : "var(--red)",
        }}
      >
        {r.running ? "실행 중" : r.OK ? "성공" : "실패"} · {r.scope} · {r.env}{" "}
        {r.Duration != null && r.Duration + " ms"}{" "}
        {r.original !== text && " · 수정 전 결과"}
      </div>
      <pre>{r.Log || (!r.running && "출력 없음")}</pre>
    </>
  );
}
export function Playground(props) {
  const [loaded, ready] = useState(!localRecovery || !!props.book.slots);
  useEffect(() => {
    if (loaded) return;
    let active = true;
    readDraft("play").then((data) => {
      if (!active) return;
      if (data?.slots) Object.assign(props.book, data);
      ready(true);
    });
    return () => {
      active = false;
    };
  }, []);
  return loaded ? <Scratch {...props} /> : null;
}
function Scratch({ state, call, book, close, source, review, blocked }) {
  const box = useRef(),
    selection = useRef(),
    controller = useRef();
  const tools = state.Tools,
    p = tools.Programs || {},
    envs = state.PreviewRun ? ["preview"] : [
      ...(tools.WSL && p.wsl ? ["wsl", "wsl-podman", "wsl-docker"] : []),
      ...["bwrap", "podman", "docker"].filter((x) => p[x]),
    ];
  const [env, setEnv] = useState(book.env || envs[0]),
    [slots, set] = useState(book.slots || [sample("py"), sample("js")]),
    [i, choose] = useState(book.index || 0),
    [running, busy] = useState(false),
    [revision, bump] = useState(0),
    [compare, toggle] = useState(false);
  const [status, notify] = useState(
    localRecovery ? "브라우저 자동 복구" : "임시 코드 · 새로고침 시 초기화",
  );
  const item = slots[i],
    { text, lang } = item,
    isView = visual(lang),
    allowed = !blocked && (tools.Enabled || state.PreviewRun) && env;
  useEffect(() => {
    Object.assign(book, { slots, index: i, env });
    if (localRecovery && slots.some((s) => s.dirty)) {
      notify("초안 보관 중");
      writeDraft("play", {
        index: i,
        slots: slots.map(({ text, lang, dirty }) => ({ text, lang, dirty })),
      }).then(notify);
    }
  }, [slots, i, env]);
  useEffect(() => {
    if (close) box.current.showModal();
  }, []);
  function patch(fields) {
    set((old) => old.map((v, n) => (n === i ? { ...v, ...fields } : v)));
  }
  function replace(value, target = i) {
    if (
      slots[target].dirty &&
      !confirm("실험 " + "AB"[target] + "의 코드를 교체할까요?")
    )
      return;
    set(slots.map((v, n) => (n === target ? { ...value, dirty: true } : v)));
    choose(target);
    bump(revision + 1);
  }
  async function run(part) {
    const code = part ? selection.current?.() : text;
    if (!code?.trim()) return alert("독립 실행 가능한 코드를 선택하세요.");
    const scope = part ? "선택 영역" : "전체 코드";
    if (
      !allowed ||
      running ||
      !confirm(
        names[lang] +
          " " +
          scope +
          "만 " +
          env +
          " 격리 환경에서 실행할까요?\n프로젝트 파일은 포함되지 않습니다.",
      )
    )
      return;
    const base = { scope, original: text, env };
    let Log = "";
    busy(true);
    controller.current = new AbortController();
    patch({ result: { ...base, running: true, Log } });
    try {
      const result = await call(
        "play",
        {
          Lang: lang,
          Text: code,
          Version: state.Version,
          Confirmed: true,
          Environment: env,
          progress: (e) => {
            Log += e.Log;
            patch({ result: { ...base, running: true, Log } });
          },
        },
        controller.current.signal,
      );
      patch({ result: { ...base, ...result } });
    } catch (e) {
      patch({
        result: {
          ...base,
          Log: Log + "\n" + (e.name === "AbortError" ? "중지됨" : e.message),
        },
      });
    } finally {
      busy(false);
    }
  }
  const Shell = close ? "dialog" : "div";
  return (
    <Shell
      ref={box}
      className="pg"
      onCancel={(e) => {
        if (e.target !== e.currentTarget) return;
        e.preventDefault();
        if (!running) close?.();
      }}
    >
      <div className="pgBar">
        <FlaskConical color="var(--gold)" />
        <strong>Playground</strong>
        {!close && <LocalSessionButton />}
        <Coach
          state={state}
          call={call}
          selection={selection}
          lang={lang}
          disabled={running}
          label="다른 실험에 제안 복사"
          apply={({ from, to }, answer) =>
            replace(
              { lang, text: text.slice(0, from) + answer + text.slice(to) },
              1 - i,
            )
          }
        />
        <small role="status">{status}</small>
        {localRecovery && (
          <button
            className="btn"
            disabled={running}
            onClick={() => {
              if (confirm("A/B 코드를 초기화하고 보관한 초안을 지울까요?")) {
                set([sample("py"), sample("js")]);
                choose(0);
                bump(revision + 1);
                writeDraft("play", null).then(() => notify("초안 삭제됨"));
              }
            }}
          >
            실험 초기화
          </button>
        )}
        <span className="grow" />
        {source && (
          <button
            className="btn"
            disabled={running || !names[source.lang]}
            onClick={() => replace({ lang: source.lang, text: source.text })}
          >
            선택 또는 파일 가져오기
          </button>
        )}
        {close && (
          <button disabled={running} aria-label="실험 닫기" onClick={close}>
            <X />
          </button>
        )}
      </div>
      <div className="pgBar">
        {slots.map((v, n) => (
          <button
            className="btn"
            aria-pressed={i === n}
            disabled={running}
            key={n}
            onClick={() => choose(n)}
          >
            실험 {"AB"[n]}
          </button>
        ))}
        <button
          className="btn"
          disabled={running}
          onClick={() => replace({ text, lang }, 1 - i)}
        >
          <Copy />
          {"AB"[1 - i]}로 복제
        </button>
        <span className="grow" />
        <select
          aria-label="실험 언어"
          value={lang}
          disabled={running}
          onChange={(e) => replace(sample(e.target.value))}
        >
          {Object.entries(names).map(([k, n]) => (
            <option key={k} value={k}>
              {n}
            </option>
          ))}
        </select>
        <button
          className="btn"
          aria-pressed={compare}
          onClick={() => toggle(!compare)}
        >
          결과 비교
        </button>
      </div>
      <div className="pgGrid">
        <div className="pgPane">
          <div className="pgLabel">
            main.{lang} <span className="grow" /> {text.length} 자
          </div>
          <Editor
            selectionRef={selection}
            path={"main." + lang}
            key={i + "-" + revision}
            lang={lang === "svg" ? "html" : lang}
            value={text}
            update={(text) => patch({ text, dirty: true })}
          />
        </div>
        {(compare ? slots : [item]).map((v, n) => (
          <div className="pgPane" key={compare ? n : i}>
            <div className="pgLabel">
              {"AB"[compare ? n : i]} · {names[v.lang]}{" "}
              {visual(v.lang) ? "정적 미리보기" : "출력"}
            </div>
            <Result item={v} />
          </div>
        ))}
      </div>
      <div className="pgBar">
        {isView ? (
          <small>스크립트 및 외부 리소스 차단</small>
        ) : running ? (
          <button className="btn" onClick={() => controller.current.abort()}>
            <Square />
            중지
          </button>
        ) : allowed ? (
          <>
            <select
              aria-label="격리 환경"
              value={env}
              onChange={(e) => setEnv(e.target.value)}
            >
              {envs.map((x) => (
                <option key={x} value={x}>{x === "preview" ? "개인 격리 환경 · 45초" : x}</option>
              ))}
            </select>
            <button className="primary" onClick={() => run(false)}>
              <Play />
              전체 실행
            </button>
            <button className="btn" onClick={() => run(true)}>
              선택 실행
            </button>
          </>
        ) : (
          <small>{state.Beta ? "체험 계정의 실행 권한을 확인하세요." : "실행에는 로컬 -tools 세션과 격리 환경이 필요합니다."}</small>
        )}
        <span className="grow" />
        {source && (
          <button
            className="btn"
            disabled={running || !review || source.lang !== lang}
            title="미저장 변경이 없는 같은 언어의 파일만 교체 검토할 수 있습니다"
            onClick={() => review(text)}
          >
            {source.file} 교체 검토
          </button>
        )}
      </div>
    </Shell>
  );
}
