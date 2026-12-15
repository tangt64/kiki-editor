import { go } from "@codemirror/lang-go";
import { javascript } from "@codemirror/lang-javascript";
import { html } from "@codemirror/lang-html";
import { css } from "@codemirror/lang-css";
import { json } from "@codemirror/lang-json";
import { python } from "@codemirror/lang-python";
import { java } from "@codemirror/lang-java";
import { cpp } from "@codemirror/lang-cpp";
import { rust } from "@codemirror/lang-rust";
import { markdown } from "@codemirror/lang-markdown";
import { sql } from "@codemirror/lang-sql";
import { yaml } from "@codemirror/lang-yaml";
import { xml } from "@codemirror/lang-xml";
import { shell } from "@codemirror/legacy-modes/mode/shell";
import { dockerFile } from "@codemirror/legacy-modes/mode/dockerfile";
import { powerShell } from "@codemirror/legacy-modes/mode/powershell";
import { properties } from "@codemirror/legacy-modes/mode/properties";
import { toml } from "@codemirror/legacy-modes/mode/toml";
import {
  StreamLanguage,
  HighlightStyle,
  syntaxHighlighting,
} from "@codemirror/language";
import { tags as t } from "@lezer/highlight";
import * as prettier from "prettier/standalone";
import * as babel from "prettier/plugins/babel";
import * as estree from "prettier/plugins/estree";
import * as ts from "prettier/plugins/typescript";
import * as markup from "prettier/plugins/html";
import * as style from "prettier/plugins/postcss";
import * as yml from "prettier/plugins/yaml";
import * as md from "prettier/plugins/markdown";

const stream = (mode) => StreamLanguage.define(mode);
const config = stream({
  token(s) {
    if (s.eatSpace()) return null;
    if (s.match(/^(#|\/\/).*/)) return "comment";
    if (s.match(/^"([^"\\]|\\.)*"/)) return "string";
    if (
      s.match(
        /^(resource|module|locals|variable|terraform|output|provider|data|require|replace|go|true|false|include|export|endif|ifdef)\b/,
      )
    )
      return "keyword";
    if (s.match(/^[\w.-]+(?=\s*[:=])/)) return "propertyName";
    if (s.match(/^\d+/)) return "number";
    s.next();
    return null;
  },
});
export const modes = {
  text: ["일반 텍스트"],
  go: ["Go", go()],
  gomod: ["Go Module", config],
  js: ["JavaScript", javascript(), "babel"],
  jsx: ["JSX", javascript({ jsx: true }), "babel"],
  ts: ["TypeScript", javascript({ typescript: true }), "typescript"],
  tsx: ["TSX", javascript({ typescript: true, jsx: true }), "typescript"],
  json: ["JSON", json(), "json"],
  html: ["HTML", html(), "html"],
  css: ["CSS", css(), "css"],
  py: ["Python", python()],
  yaml: ["YAML · Kubernetes", yaml(), "yaml"],
  toml: ["TOML", stream(toml)],
  ini: ["INI", stream(properties)],
  xml: ["XML", xml()],
  tf: ["Terraform · HCL", config],
  docker: ["Dockerfile", stream(dockerFile)],
  make: ["Makefile", config],
  sh: ["Bash", stream(shell)],
  ps1: ["PowerShell", stream(powerShell)],
  sql: ["SQL", sql()],
  md: ["Markdown", markdown(), "markdown"],
  java: ["Java", java()],
  rs: ["Rust", rust()],
  c: ["C", cpp()],
  cpp: ["C++", cpp()],
};
export const graphite = syntaxHighlighting(
  HighlightStyle.define([
    { tag: [t.keyword, t.modifier, t.controlKeyword], color: "#c6a6fd" },
    {
      tag: [t.function(t.variableName), t.function(t.propertyName), t.tagName],
      color: "#87c6fd",
    },
    { tag: [t.string, t.special(t.string), t.regexp], color: "#98d6a4" },
    { tag: [t.number, t.bool, t.null], color: "#f2ac78" },
    {
      tag: [t.typeName, t.className, t.attributeName, t.namespace],
      color: "#72d5d8",
    },
    {
      tag: [t.comment, t.lineComment, t.blockComment],
      color: "#858d9b",
      fontStyle: "italic",
    },
    { tag: t.invalid, color: "#ff818a" },
    { tag: t.heading, color: "#87c6fd", fontWeight: "bold" },
  ]),
);
export function syntax(lang, text) {
  const support = modes[lang]?.[1];
  if (!support?.language || lang === "md") return [];
  const tree = support.language.parser.parse(text);
  const errors = [];
  tree.iterate({
    enter(node) {
      if (!node.type.isError || errors.length >= 30) return;
      const before = text.slice(0, node.from).split("\n");
      errors.push({
        Line: before.length,
        Column: before.at(-1).length + 1,
        Message:
          "문법 확인 · " +
          (text.slice(node.from, node.from + 20).split("\n")[0] ||
            "닫는 기호 또는 구문 누락"),
        Severity: "error",
      });
    },
  });
  return errors;
}
export async function pretty(lang, text, settings, call) {
  if (lang === "go") return (await call("format", { Text: text })).Text;
  const parser = modes[lang]?.[2];
  if (!parser) throw Error("이 언어는 자동 포맷을 지원하지 않습니다.");
  return prettier.format(text, {
    parser,
    tabWidth: settings.tab,
    useTabs: settings.tabs,
    plugins: [babel, estree, ts, markup, style, yml, md],
  });
}
