import React, {
  useEffect,
  useLayoutEffect,
  useState,
  useMemo,
  useRef,
} from "react";
import { X, Monitor, Tablet, Smartphone } from "lucide-react";
import { modes } from "./languages";
import { diffRows } from "./editor";
import "./studio.css";

const policy =
  "<meta http-equiv=\"Content-Security-Policy\" content=\"default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'\">";
const sample =
  '<main class="container"><article class="card"><h1>KIKI Editor</h1><p>본문과 <a>링크</a> 예시입니다.</p><input placeholder="입력 필드"><button class="btn">버튼</button></article></main>';
function local(file, href) {
  if (
    !href ||
    href.startsWith("//") ||
    href.includes(":") ||
    href.includes("\\")
  )
    return;
  const path = href.startsWith("/") ? [] : file.split("/").slice(0, -1);
  for (const part of href.split(/[?#]/)[0].split("/")) {
    if (part === "..") {
      if (!path.length) return;
      path.pop();
    } else if (part && part !== ".") path.push(part);
  }
  return path.join("/");
}
// Parse in an inert template. Only static markup is copied into the preview.
function parse(text, file, lang) {
  const t = document.createElement("template"),
    ranges = [],
    links = [],
    shell = [];
  if (lang === "css") t.innerHTML = sample;
  else {
    let last = 0,
      marked = "";
    modes.html[1].language.parser.parse(text).iterate({
      enter(n) {
        if (n.name !== "OpenTag" && n.name !== "SelfClosingTag") return;
        const name = n.node.getChild("TagName");
        if (!name || name.to < last) return;
        const element = text.slice(name.from, name.to).toLowerCase();
        if (element === "body" || element === "html") {
          const attrTemplate = document.createElement("template");
          attrTemplate.innerHTML =
            "<div" + text.slice(name.to, n.to) + "</div>";
          const attrs = [
            ...(attrTemplate.content.firstElementChild?.attributes || []),
          ].filter((a) =>
            ["id", "class", "style", "dir", "lang"].includes(a.name),
          );
          shell.push([element, attrs]);
        }
        const id = ranges.push([n.from, n.node.parent.to, n.node]) - 1;
        marked += text.slice(last, name.to) + ' data-kiki-offset="' + id + '"';
        last = name.to;
      },
    });
    t.innerHTML = marked + text.slice(last);
  }
  const root = t.content;
  root
    .querySelectorAll(
      "script,iframe,frame,frameset,object,embed,base,meta,template,portal,noscript,animate,animateMotion,animateTransform,set,foreignObject",
    )
    .forEach((n) => n.remove());
  for (const node of root.querySelectorAll("*")) {
    if (node.localName === "link") {
      const path = local(file, node.getAttribute("href"));
      if (
        path?.toLowerCase().endsWith(".css") &&
        node.getAttribute("rel")?.toLowerCase() === "stylesheet"
      )
        links.push({ path, media: node.getAttribute("media") });
      node.remove();
      continue;
    }
    for (const attr of [...node.attributes]) {
      const key = attr.localName.toLowerCase();
      if (
        key.startsWith("on") ||
        [
          "action",
          "formaction",
          "srcset",
          "autofocus",
          "target",
          "contenteditable",
          "ping",
        ].includes(key) ||
        (key === "href" && !attr.value.startsWith("#")) ||
        (key === "src" && !/^data:image\//i.test(attr.value))
      )
        node.removeAttributeNode(attr);
    }
  }
  return {
    markup: t.innerHTML,
    links: links.slice(0, 12),
    skipped: Math.max(0, links.length - 12),
    ranges,
    shell,
  };
}
const style = (css, media = "") =>
  "<style>" +
  (media ? "@media " + media + "{" + css + "}" : css).replaceAll("<", "\\3c ") +
  "</style>";
export function staticPage(text, lang) {
  const page = parse(text, "demo." + lang, lang);
  return policy + (lang === "css" ? style(text) : "") + page.markup;
}
function projected(d) {
  return diffRows(d.Base, d.Blocks, true)
    .filter((r) => r.type !== "del")
    .map((r) => r.value)
    .join("");
}
function QuickStyle({ selected, editRef, text }) {
  const [property, select] = useState("color"),
    [color, pick] = useState("#ffd34e"),
    [px, size] = useState(16);
  const tag = selected.getChild("TagName");
  const read = (n) => text.slice(n.from, n.to);
  const attr = selected
    .getChildren("Attribute")
    .find(
      (a) => read(a.getChild("AttributeName") || a).toLowerCase() === "style",
    );
  const value = attr?.getChild("AttributeValue");
  const safe = !attr || (value && /^(['"]).*\1$/s.test(read(value)));
  function apply() {
    if (!safe) return;
    const rule =
      property + ": " + (property.endsWith("color") ? color : px + "px");
    let changes = { from: tag.to, insert: ' style="' + rule + ';"' };
    if (value) {
      const raw = read(value).slice(1, -1);
      const style =
        raw.trimEnd() +
        (raw.trim() && !raw.trimEnd().endsWith(";") ? "; " : " ") +
        rule +
        ";";
      changes = { from: value.from + 1, to: value.to - 1, insert: style };
    }
    editRef.current?.(text, changes);
  }
  return (
    <div className="quickStyle">
      <b>&lt;{read(tag)}&gt;</b>
      <select
        aria-label="스타일 속성"
        value={property}
        onChange={(e) => select(e.target.value)}
      >
        <option value="color">글자색</option>
        <option value="background-color">배경색</option>
        <option value="font-size">글자 크기</option>
        <option value="padding">안쪽 여백</option>
        <option value="border-radius">모서리</option>
      </select>
      {property.endsWith("color") ? (
        <input
          aria-label="스타일 색상"
          type="color"
          value={color}
          onChange={(e) => pick(e.target.value)}
        />
      ) : (
        <input
          aria-label="스타일 픽셀"
          type="number"
          value={px}
          min="0"
          max="500"
          onChange={(e) => size(Math.max(0, Math.min(500, +e.target.value)))}
        />
      )}
      <button className="btn" disabled={!safe} onClick={apply}>
        스타일 적용
      </button>
      {!safe && <small>먼저 style 값을 따옴표로 감싸세요.</small>}
    </div>
  );
}
export function Preview({
  file,
  doc,
  lang,
  docs,
  files,
  review,
  call,
  close,
  jump,
  cursor,
  editRef,
  locked,
}) {
  const [width, size] = useState(0),
    [before, original] = useState(false),
    [remote, load] = useState({}),
    [view, resize] = useState([0, 0]);
  const area = useRef(),
    frame = useRef(),
    marked = useRef();
  const content = (p) => {
    let d = docs.get(p),
      change = review.find((r) => r.Path === p);
    return before
      ? (change?.Base ?? d?.Base ?? remote[p])
      : change
        ? projected(change)
        : (d?.text ?? remote[p]);
  };
  const text = content(file) ?? doc.text;
  const page = useMemo(() => parse(text, file, lang), [text, file, lang]);
  const paths = [...new Set(page.links.map((x) => x.path))];
  const wanted = paths
    .filter((p) => files.includes(p) && !docs.has(p))
    .slice(0, 12);
  const request = JSON.stringify(wanted);
  useEffect(() => {
    let alive = true;
    Promise.all(
      JSON.parse(request).map(async (Path) => {
        try {
          return [Path, (await call("read", { Path })).Base];
        } catch {
          return [Path, null];
        }
      }),
    ).then((result) => {
      if (alive) load(Object.fromEntries(result));
    });
    return () => {
      alive = false;
    };
  }, [request, call]);
  useLayoutEffect(() => {
    const observer = new ResizeObserver(([e]) =>
      resize([e.contentRect.width, e.contentRect.height]),
    );
    observer.observe(area.current);
    return () => observer.disconnect();
  }, []);
  const html =
    policy +
    (lang === "css"
      ? style(text)
      : page.links
          .map(({ path, media }) => style(content(path) ?? "", media))
          .join("")) +
    page.markup;
  const scale = width ? Math.min(1, view[0] / width) : 1;
  const canPick = !before && lang !== "css" && !review.length;
  function highlight() {
    const d = frame.current?.contentDocument;
    marked.current?.removeAttribute("data-kiki-picked");
    if (!canPick || !d || cursor == null) return;
    const index = page.ranges.findLastIndex(
      ([a, b]) => cursor >= a && cursor < b,
    );
    if (index < 0) return;
    const target = d.querySelector('[data-kiki-offset="' + index + '"]');
    if (target) {
      target.setAttribute("data-kiki-picked", "");
      marked.current = target;
      target.scrollIntoView({ block: "nearest" });
    }
  }
  useEffect(highlight, [cursor, canPick]);
  function ready(e) {
    const d = e.currentTarget.contentDocument;
    if (!d) return;
    for (const [tagName, attrs] of page.shell) {
      const el = tagName === "body" ? d.body : d.documentElement;
      if (el) for (const a of attrs) el.setAttribute(a.name, a.value);
    }
    const tag = d.createElement("style");
    tag.textContent =
      "[data-kiki-picked]{outline:2px solid #e5a600!important;outline-offset:-2px!important}";
    d.head.append(tag);
    d.onclick = (e) => {
      e.preventDefault();
      const offset =
        e.target.closest?.("[data-kiki-offset]")?.dataset.kikiOffset;
      const from = page.ranges[offset]?.[0];
      if (canPick && from != null) jump(from);
    };
    highlight();
  }
  const selected =
    canPick && cursor != null
      ? page.ranges.findLast(
          ([start, end]) => cursor >= start && cursor < end,
        )?.[2]
      : null;
  const missing = paths.filter((p) => content(p) == null);
  return (
    <div className="live">
      <div className="bar liveBar">
        <b>
          {lang === "css" ? "CSS 예제" : lang === "html" ? "HTML" : "SVG"}{" "}
          미리보기
        </b>
        <span className="grow" />
        {[
          [0, "맞춤", null],
          [1280, "데스크톱", Monitor],
          [768, "태블릿", Tablet],
          [390, "모바일", Smartphone],
        ].map(([w, label, I]) => (
          <button
            key={w}
            aria-label={label}
            title={label}
            aria-pressed={w === width}
            onClick={() => size(w)}
          >
            {I ? <I /> : label}
          </button>
        ))}
        <button aria-pressed={before} onClick={() => original(!before)}>
          {before ? "변경 보기" : "원본 보기"}
        </button>
        <button aria-label="미리보기 닫기" onClick={close}>
          <X />
        </button>
      </div>
      <div className="device" ref={area}>
        <iframe
          ref={frame}
          key={String(canPick)}
          title="미리보기"
          sandbox="allow-same-origin"
          referrerPolicy="no-referrer"
          srcDoc={html}
          onLoad={ready}
          style={{
            width: width || "100%",
            height: scale ? view[1] / scale : "100%",
            transform: "scale(" + scale + ")",
          }}
        />
      </div>
      {selected && !locked && lang === "html" && (
        <QuickStyle {...{ selected, editRef, text }} />
      )}
      <small className="liveInfo">
        {before ? "원본" : review.length ? "선택한 변경" : "편집본"} ·{" "}
        {width || Math.round(view[0])}px · {Math.round(scale * 100)}%{" "}
        {canPick && " · 요소 클릭으로 코드 이동"}{" "}
        {page.skipped > 0 && " · CSS 한도 초과 " + page.skipped + "개"}
        {missing.length > 0 && " · CSS 미연결 " + missing.join(", ")}
      </small>
    </div>
  );
}
