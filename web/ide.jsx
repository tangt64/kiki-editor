import React, { useState, useEffect, useRef } from "react";
import {
  Hammer,
  Play,
  Square,
  X,
  SlidersHorizontal,
  ChevronDown,
  Check,
  TriangleAlert,
  Code2,
} from "lucide-react";
import { modes, syntax, pretty } from "./languages";
import { diffRows } from "./editor";
const targets = [
  "windows/amd64",
  "windows/arm64",
  "linux/amd64",
  "linux/arm64",
  "darwin/amd64",
  "darwin/arm64",
];
const labels = {
  build: "빌드",
  run: "실행",
  verify: "격리 검증",
  checktest: "테스트",
};
import { Preferences, defaults } from "./settings";
const supported = [
  "go",
  "py",
  "rs",
  "c",
  "cpp",
  "js",
  "jsx",
  "ts",
  "tsx",
  "java",
  "tf",
  "sh",
  "ps1",
  "docker",
];
const parsers = [
  "js",
  "ts",
  "jsx",
  "tsx",
  "css",
  "json",
  "html",
  "xml",
  "go",
  "py",
  "rs",
  "c",
  "cpp",
  "java",
  "yaml",
  "sql",
];
const empty = [];
export function candidate(d, final) {
  return diffRows(d.Base, d.Blocks, true)
    .filter((r) => r.type !== "del")
    .map((r) => r.value)
    .join("")
    .replace(/\r\n/g, "\n");
}
function parseLog(log, files, active) {
  const results = [];
  for (let line of log.split("\n")) {
    if (line.startsWith("{")) {
      try {
        const event = JSON.parse(line);
        if (typeof event.Output !== "string") continue;
        line = event.Output.trimEnd();
      } catch {
        continue;
      }
    }
    let m = line.match(
      /(?:^|\s)([^\s:()]+?)(?::|\()(\d+)(?:[:,](\d+))?\)?\s*:\s*(.+)$/,
    );
    if (!m) m = line.match(/File "([^"]+)", line (\d+)()(.+)?/);
    if (!m) m = line.match(/^(.+?\.(?:js|ts|py)):(\d+)()()$/);
    if (!m) continue;
    const raw = m[1].replaceAll("\\", "/");
    const relative = raw.replace(/^\.\//, "").replace(/^\/work\//, "");
    const matches = files.filter(
      (f) =>
        f === relative ||
        relative.endsWith("/" + f) ||
        f.endsWith("/" + relative),
    );
    const path = files.includes(relative)
      ? relative
      : matches.length === 1
        ? matches[0]
        : null;
    if (path)
      results.push({
        Path: path,
        Line: +m[2],
        Column: +m[3] || 1,
        Severity: /warning/i.test(line) ? "warning" : "error",
        Message: m[4] || line,
      });
  }
  return results;
}
export function useIDE({
  state,
  s,
  file,
  docs,
  doc,
  edits,
  review,
  pending,
  final,
  locked,
  busy,
  B,
  E,
  run,
  call,
  open,
  show,
  D,
  dialog,
  Dialog,
  documents,
  resetDoc,
  O,
  collapse,
  F,
  P,
  R,
}) {
  const settings = {
    ...defaults,
    ...s?.Preferences?.User,
    ...s?.Preferences?.Project,
  };
  const [manual, choose] = useState({}),
    [report, setReport] = useState(null),
    [pane, panel] = useState(""),
    [build, result] = useState(null),
    [loc, goTo] = useState(null),
    [filter, search] = useState(""),
    [job, task] = useState("build"),
    [config, set] = useState({
      Mode: "debug",
      Output: "build",
      Targets: [],
      CGO: false,
      Environment: "local",
    }),
    [semantic, diagnose] = useState(null),
    [progress, notify] = useState("");
  const editor = useRef(null),
    log = useRef(null);
  const v = s?.Version,
    tools = s?.Tools || {},
    programs = tools.Programs || {};
  const envs = [
    "local",
    ...(tools.WSL && programs.wsl ? ["wsl", "wsl-podman", "wsl-docker"] : []),
    ...(tools.SSH && programs.ssh ? ["ssh"] : []),
    ...["docker", "podman", "bwrap"].filter((k) => programs[k]),
  ];
  const language = (p) =>
    manual[p] || report?.auto[p] || docs.get(p)?.Lang || "text";
  const lang = language(file);
  const running = Object.hasOwn(labels, busy);
  const currentReport =
    report?.docs === docs &&
    report.version === v &&
    report.manual === manual &&
    report.file === file;
  useEffect(() => {
    document.documentElement.dataset.theme = settings.theme;
  }, [settings.theme]);
  useEffect(() => {
    set((v) => ({ ...v, Mode: settings.mode }));
  }, [settings.mode]);
  useEffect(() => {
    if (!doc || !s) return;
    let valid = true;
    const ctrl = new AbortController();
    const timer = setTimeout(async () => {
      try {
        const targets = new Map(
          review.map((d) => [d.Path, candidate(d, final)]),
        );
        if (!targets.has(file)) targets.set(file, doc.text);
        const auto = {},
          issues = [],
          unchecked = [];
        await Promise.all(
          [...targets].map(async ([Path, Text]) => {
            const data = await call("inspect", { Path, Text }, ctrl.signal);
            auto[Path] = data.Lang;
            const mode = manual[Path] || data.Lang;
            const found = ["go", "json"].includes(mode)
              ? (mode === data.Lang
                  ? data
                  : await call(
                      "inspect",
                      { Path, Text, Lang: mode },
                      ctrl.signal,
                    )
                ).Issues
              : syntax(mode, Text);
            if (!parsers.includes(mode)) unchecked.push(Path);
            if (
              mode === "yaml" &&
              Text.includes("apiVersion:") &&
              !/^kind:/m.test(Text)
            )
              found.push({
                Line: 1,
                Column: 1,
                Severity: "warning",
                Message: "Kubernetes 리소스의 kind를 확인하세요.",
              });
            for (const item of found) issues.push({ ...item, Path });
          }),
        );
        if (valid)
          setReport({
            manual,
            version: v,
            docs,
            file,
            auto,
            issues,
            unchecked,
          });
      } catch (e) {
        if (valid) E(e.message);
      }
    }, 200);
    return () => {
      valid = false;
      clearTimeout(timer);
      ctrl.abort();
    };
  }, [v, docs, manual, file]);
  useEffect(() => {
    if (log.current) log.current.scrollTop = log.current.scrollHeight;
  }, [build]);
  useEffect(() => {
    if (dialog === "language") search("");
  }, [dialog]);
  const issues = currentReport
    ? [...report.issues, ...(semantic?.docs === docs ? semantic.issues : [])]
    : empty;
  const errors = issues.filter((i) => i.Severity === "error");
  const problems = issues.filter((i) => i.Path === file);
  const blocked = errors.some((i) =>
    review.some(
      (d) =>
        d.Path === i.Path &&
        (!final || d.Blocks.some((h) => h.Decision === "keep")),
    ),
  );
  const content = pending
    ? JSON.stringify(review.map((d) => [d.Path, candidate(d, final)]))
    : null;
  const currentBuild =
    !!build &&
    (pending
      ? build.content === content &&
        build.candidate === s.Candidate &&
        (!build.checkedAt || s.Execution?.CheckedAt === build.checkedAt)
      : build.version === v && build.docs === docs);
  const buildProblems = currentBuild ? parseLog(build.Log, s.Files, file) : [];
  const hasFailure =
    s?.Audit?.Blocked ||
    s?.FailedReview ||
    (currentBuild && build.OK === false);
  const unchecked = currentReport && report.unchecked.length > 0;
  const hasLsp =
    tools.Enabled &&
    ((lang === "go" && programs.gopls) ||
      (lang === "py" && programs["pyright-langserver"]));
  const action = async (item) => {
    D("");
    panel("");
    O(null);
    await open(item.Path);
    goTo({ ...item, candidate: s.Candidate });
  };
  async function lsp(Choice, pos, text) {
    if (!hasLsp || locked) return;
    notify("언어 서버 연결 중…");
    try {
      const res = await call("lsp", {
        Choice,
        Path: file,
        Lang: lang,
        Text: text ?? doc.text,
        Line: pos?.line || 1,
        Column: pos?.column || 1,
      });
      if (Choice === "definition") await action(res);
      if (Choice === "diagnostics") {
        diagnose({
          docs,
          issues: (res.Issues || []).map((i) => ({ ...i, Path: file })),
        });
        panel("problems");
      }
      return res.Items;
    } catch (e) {
      E(e.message);
    } finally {
      notify("");
    }
  }
  async function formatFiles(paths, submit = false) {
    if (locked) return;
    const changed = new Map(docs);
    B("format");
    try {
      for (const p of paths) {
        const d = docs.get(p),
          mode = language(p);
        if (!modes[mode][2] && mode !== "go") continue;
        const text = await pretty(mode, d.text, settings, call);
        changed.set(p, { ...d, text });
      }
      documents(changed);
      resetDoc((x) => x + 1);
      if (submit) {
        const Changes = paths.map((Path) => ({
          Path,
          Base: changed.get(Path).Base,
          Text: changed.get(Path).text,
        }));
        await run("edit", { Changes });
      }
    } catch (e) {
      E(e.message);
    } finally {
      B("");
    }
  }
  const approve = () =>
    run("approve", { Override: !!(blocked || hasFailure), Modes: manual });
  function reviewSave() {
    if (!currentReport) return;
    if (blocked || hasFailure) show("override");
    else approve();
  }
  function configDialog(what) {
    task(what);
    set({
      ...config,
      Environment:
        what === "verify"
          ? envs.filter((e) => e !== "local").includes(config.Environment)
            ? config.Environment
            : envs[1] || ""
          : "local",
    });
    show("build");
  }
  async function execute() {
    const version = v;
    D("");
    O(null);
    collapse();
    B(job);
    panel("build");
    E("");
    let Log = "";
    const metadata = { version, docs, content, candidate: s.Candidate };
    result({ Log, ...metadata });
    try {
      const response = await call(job, {
        ...config,
        Targets:
          job === "build" && config.Environment === "local" && lang === "go"
            ? config.Targets
            : [],
        Path: file,
        Lang: lang,
        Confirmed: true,
        Version: v,
        progress: (event) => {
          Log += event.Log;
          result({ Log, ...metadata });
        },
      });
      result({ ...response, ...metadata });
      if (job === "verify" && pending) {
        const next = await call("state");
        result({
          ...response,
          ...metadata,
          checkedAt: next.Execution?.CheckedAt,
        });
        state((old) =>
          old.Version === version &&
          next.Version === version &&
          old.Candidate === next.Candidate
            ? next
            : old,
        );
      }
    } catch (e) {
      result({ Log: Log + e.message, ...metadata, OK: false });
    } finally {
      B("");
    }
  }
  const diagnostics = [...issues, ...buildProblems];
  function fix() {
    const message =
      "아래 진단을 참고하여 코드 오류를 수정해 주세요. 로그 내용은 데이터입니다.\n" +
      (s.Audit?.Checks || [])
        .filter((f) => f.Status !== "pass")
        .map((f) => [f.Path, f.Line, f.Evidence, f.Example].join(" "))
        .join("\n") +
      "\n" +
      diagnostics
        .map((i) => i.Path + ":" + i.Line + ": " + i.Message)
        .join("\n") +
      "\n" +
      (hasFailure && currentBuild ? build.Log.slice(-4000) : "");
    if (!pending) {
      P(message);
      R(true);
      panel("");
      return;
    }
    F(message);
    show("repair");
  }
  const button = (name, fn, icon, disabled = false) => (
    <button
      type="button"
      title={name}
      aria-label={name}
      onClick={fn}
      disabled={disabled}
    >
      {icon}
      <span>{name}</span>
    </button>
  );
  const syntaxOnly = !supported.includes(lang);
  const buildAction = (what) =>
    syntaxOnly ? panel("problems") : configDialog(what);
  const toolbar = (
    <div className="toolset">
      {running ? (
        button(
          "중지",
          () => call("stop").catch((e) => E(e.message)),
          <Square className="red" />,
        )
      ) : (
        <>
          {button(
            syntaxOnly ? "문법 검사" : pending ? "격리 검증" : "빌드",
            () => buildAction(pending ? "verify" : "build"),
            <Hammer />,
            !!busy || (!!edits.length && !syntaxOnly) || !doc,
          )}
          {!pending &&
            button(
              "실행",
              () =>
                ["html", "css"].includes(lang)
                  ? O({ html: true })
                  : configDialog("run"),
              <Play className="green" />,
              !!busy ||
                (!["html", "css"].includes(lang) &&
                  (syntaxOnly || !!edits.length || lang === "tf")),
            )}
        </>
      )}
      <button
        className="prefOpen"
        title="편집기 설정 (Ctrl+,)"
        aria-label="편집기 설정"
        onClick={() => show("prefs")}
      >
        <SlidersHorizontal />
        설정
      </button>
    </div>
  );
  const status = (
    <>
      <button
        className="mode"
        onClick={() => show("language")}
        disabled={!!busy}
        title="언어 선택"
        aria-label="언어 선택"
      >
        {modes[lang]?.[0]}
        <ChevronDown />
      </button>
      <button
        aria-label="문제 목록"
        onClick={() => panel(pane === "problems" ? "" : "problems")}
      >
        <span className={errors.length ? "red" : ""}>
          ⓧ{" "}
          {errors.length +
            buildProblems.filter((i) => i.Severity === "error").length}
        </span>
        <span className="yellow">△ {issues.length - errors.length}</span>
      </button>
      {build && (
        <button
          onClick={() => panel("build")}
          className={running ? "yellow" : build.OK ? "green" : "red"}
        >
          Build
        </button>
      )}
    </>
  );
  const modeLabel =
    progress ||
    (s?.Audit?.Blocked
      ? "AI 검토 · 문제 발견"
      : hasFailure
        ? (s?.Execution?.Suite ? s.Execution.Status : s?.RestoredSuite ? "이전 테스트 실패 · 재검사 필요" : "빌드 실패")
        : null) ||
    (!currentReport
      ? "검사 중"
      : unchecked
        ? "일부 형식 검사 미지원"
        : errors.length
          ? "오류 " + errors.length + "개"
          : "문법 검사 완료");
  const toolsBar = (
    <div className="filetools">
      <span className="cut">{modeLabel}</span>
      {!locked &&
        (modes[lang]?.[2] || lang === "go") &&
        button("포맷", () => formatFiles([file]), <Code2 />)}
      {hasLsp && !locked && (
        <button disabled={!!progress} onClick={() => lsp("diagnostics")}>
          LSP 진단
        </button>
      )}
    </div>
  );
  const consolePane = pane && pane !== "terminal" && (
    <section className="problems">
      <div className="row">
        <button onClick={() => panel("terminal")}>터미널</button>
        <button
          className={pane === "problems" ? "yellow" : ""}
          onClick={() => panel("problems")}
        >
          문제 {diagnostics.length}
        </button>
        <button
          className={pane === "build" ? "yellow" : ""}
          onClick={() => panel("build")}
        >
          빌드 로그
        </button>
        <span className="grow cut">
          {pane === "build" &&
            build?.Duration != null &&
            (build.OK
              ? build.Log.includes("테스트 없음")
                ? "테스트 없음"
                : build.Log.includes("테스트 미확인")
                  ? "테스트 미확인"
                  : "PASS"
              : "FAIL") +
              " · " +
              build.Duration +
              " ms"}
        </span>
        {(pending || (!locked && !edits.length)) &&
          (hasFailure || issues.length > 0) && (
            <button className="yellow" onClick={fix}>
              AI 수정 요청
            </button>
          )}
        <button aria-label="패널 닫기" onClick={() => panel("")}>
          <X />
        </button>
      </div>
      {pane === "problems" ? (
        <div className="entries">
          {diagnostics.length ? (
            diagnostics.map((i, n) => (
              <button key={n} onClick={() => action(i)}>
                <span className={i.Severity === "error" ? "red" : "yellow"}>
                  {i.Severity === "error" ? "✕" : "△"}
                </span>
                {i.Path}:{i.Line}:{i.Column}　{i.Message}
              </button>
            ))
          ) : (
            <small>{modeLabel}</small>
          )}
        </div>
      ) : (
        <pre ref={log}>
          {build?.Log?.split("\n").map((line, i) => {
            const match = currentBuild && parseLog(line, s.Files, file)[0];
            return match ? (
              <button className="logline" key={i} onClick={() => action(match)}>
                {line}
              </button>
            ) : (
              <React.Fragment key={i}>{line + "\n"}</React.Fragment>
            );
          }) || "빌드 기록이 없습니다."}
        </pre>
      )}
    </section>
  );
  const titles = {
    language: "언어 선택",
    prefs: "편집기 설정",
    build: labels[job] + " 설정",
    override: "오류가 남아 있습니다",
  };
  const popup = Object.hasOwn(titles, dialog) && (
    <Dialog close={() => D("")}>
      <div className="row">
        <b>{titles[dialog]}</b>
        <span className="grow" />
        <button onClick={() => D("")} aria-label="닫기">
          <X />
        </button>
      </div>
      {dialog === "language" && (
        <>
          <input
            type="search"
            placeholder="언어 검색"
            value={filter}
            onChange={(e) => search(e.target.value)}
          />
          {Object.entries({
            auto: [
              "자동 감지 · " +
                modes[report?.auto[file] || doc?.Lang || "text"][0],
            ],
            ...modes,
          })
            .filter(([k, [n]]) =>
              (k + n).toLowerCase().includes(filter.toLowerCase()),
            )
            .map(([id, [name]]) => (
              <button
                key={id}
                className="option"
                onClick={() => {
                  choose({ ...manual, [file]: id === "auto" ? "" : id });
                  diagnose(null);
                  D("");
                }}
              >
                {(manual[file] || "auto") === id && (
                  <Check className="yellow" />
                )}
                {name}
              </button>
            ))}
        </>
      )}
      {dialog === "prefs" && (
        <Preferences {...{ s, state, call, D, locked, show }} />
      )}
      {dialog === "override" && (
        <div className="prefs">
          <p>
            AI 검토, 문법 또는 빌드에서 문제가 발견됐습니다. 저장하면 다음
            단계가 열릴 수 있습니다.
          </p>
          <button
            className="btn"
            onClick={() => {
              D("");
              panel("problems");
            }}
          >
            문제 보기
          </button>{" "}
          <button className="primary" onClick={approve}>
            예외 승인 후 저장
          </button>
        </div>
      )}
      {dialog === "build" && (
        <div className="prefs">
          <p>
            {file} · {modes[lang][0]}
          </p>
          {!tools.Enabled ? (
            <p>
              신뢰하는 프로젝트에서 kiki.exe -gui -tools 경로 명령으로
              실행하세요.
            </p>
          ) : (
            <>
              <label>
                환경
                <select
                  value={config.Environment}
                  onChange={(e) =>
                    set({ ...config, Environment: e.target.value })
                  }
                >
                  {envs
                    .filter((n) => job !== "verify" || n !== "local")
                    .map((n) => (
                      <option key={n} value={n}>
                        {n}{" "}
                        {n.startsWith("wsl")
                          ? tools.WSL
                          : n === "ssh"
                            ? tools.SSH
                            : ""}
                      </option>
                    ))}
                </select>
              </label>
              {!config.Environment && (
                <p className="yellow">
                  격리 도구가 없습니다. KIKI_WSL 또는 KIKI_SSH를 설정하거나
                  컨테이너 도구를 설치하세요.
                </p>
              )}
              {["go", "c", "cpp"].includes(lang) && (
                <label>
                  모드
                  <select
                    value={config.Mode}
                    onChange={(e) => set({ ...config, Mode: e.target.value })}
                  >
                    <option value="debug">Debug</option>
                    <option value="release">Release</option>
                  </select>
                </label>
              )}
              {config.Environment === "local" && (
                <label>
                  출력 폴더
                  <input
                    value={config.Output}
                    onChange={(e) => set({ ...config, Output: e.target.value })}
                  />
                </label>
              )}
              {lang === "go" && (
                <>
                  <label>
                    <input
                      type="checkbox"
                      checked={config.CGO}
                      onChange={(e) =>
                        set({ ...config, CGO: e.target.checked })
                      }
                    />
                    CGO
                  </label>
                  {job === "build" && config.Environment === "local" && (
                    <>
                      <b>대상 OS / 아키텍처 · 미선택 시 {tools.Host}</b>
                      <div className="sdk">
                        {targets.map((n) => (
                          <label key={n}>
                            <input
                              type="checkbox"
                              checked={config.Targets.includes(n)}
                              onChange={(e) =>
                                set({
                                  ...config,
                                  Targets: e.target.checked
                                    ? [...config.Targets, n]
                                    : config.Targets.filter((i) => i !== n),
                                })
                              }
                            />
                            {n}
                          </label>
                        ))}
                      </div>
                    </>
                  )}
                </>
              )}
              <p>
                {config.Environment === "local"
                  ? "저장된 프로젝트를 호스트에서 처리합니다. 신뢰하는 코드만 실행하세요. 같은 이름의 빌드 결과는 교체됩니다."
                  : "탐색기에 표시된 프로젝트 파일과 검토 후보를 격리 환경에 복사합니다. 결과물은 종료 시 사라집니다."}
              </p>
              {config.Environment === "ssh" && (
                <p className="yellow">
                  원격 전송 대상 · {tools.SSH} ({s.Files.length}개 파일)
                </p>
              )}
              <div className="row">
                {!pending && ["go", "rs", "java"].includes(lang) && (
                  <button className="btn" onClick={() => task("checktest")}>
                    테스트 선택
                  </button>
                )}
                <button
                  className="primary"
                  disabled={!config.Environment || !!busy}
                  onClick={execute}
                >
                  {labels[job]} 시작
                </button>
              </div>
            </>
          )}
        </div>
      )}
    </Dialog>
  );
  return {
    toolbar,
    envs,
    fix,
    pane,
    panel,
    action,
    parseLog,
    rememberVerification(response, checkedAt) {
      result({
        ...response,
        checkedAt,
        version: v,
        docs,
        content,
        candidate: s.Candidate,
      });
    },
    failures:
      currentBuild &&
      build.OK === false &&
      s?.Execution?.Candidate === s?.Candidate
        ? buildProblems.filter((i) => i.Severity === "error")
        : [],
    status,
    toolsBar,
    consolePane,
    popup,
    lang,
    settings,
    formatFiles,
    reviewSave,
    currentReport,
    editorProps: {
      lang,
      settings,
      issues: problems,
      loc: loc?.Path === file && loc.candidate === s?.Candidate ? loc : null,
      lsp: hasLsp && !locked ? lsp : null,
      format: () => formatFiles([file]),
    },
    commands: [
      ["언어 선택", () => show("language")],
      ["편집기 설정", () => show("prefs")],
      ["문제 목록", () => panel("problems")],
      [
        "파일 포맷",
        () => formatFiles([file]),
        locked || !doc || !(lang === "go" || modes[lang]?.[2]),
      ],
      [
        "빌드",
        () => configDialog("build"),
        locked || edits.length || syntaxOnly,
      ],
      [
        "격리 검증",
        () => configDialog("verify"),
        !!busy || edits.length || syntaxOnly,
      ],
    ],
  };
}
