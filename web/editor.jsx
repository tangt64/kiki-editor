import React, { useLayoutEffect, useRef } from "react";
import { basicSetup } from "codemirror";
import { EditorView, Decoration, keymap } from "@codemirror/view";
import { EditorState } from "@codemirror/state";
import { indentWithTab } from "@codemirror/commands";
import { modes, graphite } from "./languages";
import { Prec } from "@codemirror/state";
import { indentUnit } from "@codemirror/language";
import { setDiagnostics, lintGutter } from "@codemirror/lint";
import { autocompletion, startCompletion } from "@codemirror/autocomplete";
export const ext = (path) => path.split(".").pop().toLowerCase();
const theme = EditorView.theme({
  "&": { backgroundColor: "var(--base)", color: "var(--ink)" },
  ".cm-gutters": {
    backgroundColor: "var(--base)",
    color: "#9ca3af",
    border: "none",
  },
  ".cm-activeLine,.cm-activeLineGutter": { backgroundColor: "#ffffff04" },
  ".cm-line.add:before,.cm-line.del:before,.cm-line.plain:before": {
    display: "inline-block",
    width: "25px",
  },
  ".cm-line.add:before": { content: '"+"', color: "#86dbb3" },
  ".cm-line.del:before": { content: '"−"', color: "#ff999b" },
  ".cm-line.plain:before": { content: '" "' },
});
export const lines = (t) => t.match(/[^\n]*\n|[^\n]+$/g) || [];
export function diffRows(base, blocks, final) {
  const src = lines(base),
    rows = [];
  let pos = 0;
  function unchanged(end) {
    while (pos < end) rows.push({ value: src[pos++], type: "plain" });
  }
  for (const h of blocks) {
    unchanged(h.At);
    if (final && h.Decision === "exclude") continue;
    for (const value of h.Old || [])
      rows.push({ value, type: "del", id: h.ID });
    for (const value of h.New || [])
      rows.push({ value, type: "add", id: h.ID });
    pos += h.Old?.length || 0;
  }
  unchanged(src.length);
  return rows;
}
export function Editor({
  path,
  value,
  update,
  rows,
  focus,
  locked,
  follow,
  lang = "text",
  settings = {},
  issues,
  loc,
  lsp,
  format,
}) {
  const mount = useRef(),
    change = useRef();
  change.current = update;
  const editor = useRef(),
    methods = useRef();
  methods.current = { lsp, format };
  function offset(v, position) {
    let line = position.Line;
    if (rows) {
      let count = 0;
      const i = rows.findIndex((r) => r.type !== "del" && ++count === line);
      if (i >= 0) line = i + 1;
    }
    const row = v.state.doc.line(
      Math.max(1, Math.min(v.state.doc.lines, line)),
    );
    return Math.min(row.to, row.from + Math.max(0, position.Column - 1));
  }
  function position(v) {
    const pos = v.state.selection.main.head,
      row = v.state.doc.lineAt(pos);
    return { line: row.number, column: pos - row.from + 1 };
  }
  useLayoutEffect(() => {
    const text = rows
      ? rows
          .map(
            (r) =>
              r.value.replace(/\r?\n$/, "") +
              (!follow && r.type !== "plain" && !r.value.endsWith("\n")
                ? " ⏎없음"
                : ""),
          )
          .join("\n")
      : value;
    const state = EditorState.create({
      doc: text,
      extensions: [
        basicSetup,
        keymap.of([indentWithTab]),
        graphite,
        EditorState.tabSize.of(settings.tab || 4),
        indentUnit.of(settings.tabs ? "\t" : " ".repeat(settings.tab || 4)),
        settings.wrap ? EditorView.lineWrapping : [],
        EditorView.theme(
          {
            "&": { colorScheme: "dark" },
            ".cm-scroller": {
              fontSize: (settings.size || 16) + "px !important",
            },
          },
          { dark: true },
        ),
        lintGutter(),
        Prec.highest(
          keymap.of([
            {
              key: "F12",
              run(v) {
                if (!methods.current.lsp) return false;
                methods.current.lsp("definition", position(v));
                return true;
              },
            },
            {
              key: "Alt-Shift-f",
              run() {
                if (locked || !methods.current.format) return false;
                methods.current.format();
                return true;
              },
            },
            { key: "Ctrl-Space", run: startCompletion },
          ]),
        ),
        lsp
          ? autocompletion({
              override: [
                async (ctx) => {
                  if (!ctx.explicit || !ctx.view || !methods.current.lsp)
                    return null;
                  const word = ctx.matchBefore(/[\w$]*/);
                  const items = await methods.current.lsp(
                    "completion",
                    position(ctx.view),
                    ctx.state.doc.toString(),
                  );
                  if (!items?.length || ctx.aborted) return null;
                  return {
                    from: word?.from ?? ctx.pos,
                    options: items.map((item) => ({
                      label: item.Label,
                      detail: item.Detail,
                      apply: item.InsertText || item.Label,
                    })),
                  };
                },
              ],
            })
          : [],
        theme,
        modes[lang]?.[1] || [],
        EditorState.readOnly.of(locked),
        EditorView.editable.of(!locked),
        EditorView.contentAttributes.of({
          "aria-label": "소스 코드",
          spellcheck: "false",
        }),
        EditorView.updateListener.of((u) => {
          if (u.docChanged) change.current(u.state.doc.toString());
        }),
        rows
          ? EditorView.decorations.compute(["doc"], (s) =>
              Decoration.set(
                rows.map((r, i) =>
                  Decoration.line({
                    class:
                      r.type +
                      (r.id != null && r.id === focus ? " chosen" : ""),
                  }).range(s.doc.line(i + 1).from),
                ),
              ),
            )
          : [],
      ],
    });
    const v = new EditorView({ state, parent: mount.current });

    editor.current = v;
    const idx = rows?.findIndex((r) => r.id === focus);
    if (idx >= 0 || follow)
      v.dispatch({
        effects: EditorView.scrollIntoView(
          follow ? state.doc.length : state.doc.line(idx + 1).from,
          { y: follow ? "end" : "center" },
        ),
      });
    return () => v.destroy();
  }, [
    path,
    rows,
    focus,
    locked,
    follow,
    lang,
    settings.size,
    settings.tab,
    settings.tabs,
    settings.wrap,
    !!lsp,
  ]);
  useLayoutEffect(() => {
    const v = editor.current;
    if (!v || !issues) return;
    const list = issues.map((item) => {
      const from = offset(v, item);
      return {
        from,
        to: Math.min(v.state.doc.length, from + 1),
        severity: item.Severity,
        message: item.Message,
      };
    });
    v.dispatch(setDiagnostics(v.state, list));
  }, [issues, lang, rows, focus, locked, settings]);
  useLayoutEffect(() => {
    const v = editor.current;
    if (!loc || !v) return;
    const anchor = offset(v, loc);
    v.dispatch({
      selection: { anchor },
      effects: EditorView.scrollIntoView(anchor, { y: "center" }),
    });
    v.focus();
  }, [loc]);
  return <div className="editor" ref={mount} />;
}
