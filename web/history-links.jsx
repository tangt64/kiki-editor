import { StateField, StateEffect } from "@codemirror/state";
import { EditorView, Decoration, WidgetType } from "@codemirror/view";

const historyMarks = StateEffect.define();

class HistoryLink extends WidgetType {
  constructor(marker, open) {
    super();
    this.marker = marker;
    this.open = open;
  }
  toDOM() {
    const button = document.createElement("button");
    button.className = "codeHistoryLink";
    button.textContent = "✦ AI · 질문 " + this.marker.Questions;
    button.setAttribute("aria-label", this.marker.Line + "행 AI 코드 이력");
    button.onclick = () => this.open(this.marker.ID);
    return button;
  }
}
export const historyLinks = StateField.define({
  create: () => Decoration.none,
  update(value, tr) {
    if (tr.docChanged) return Decoration.none;
    return tr.effects.find((e) => e.is(historyMarks))?.value ?? value;
  },
  provide: (field) => EditorView.decorations.from(field),
});

export function showHistoryLinks(view, markers, open) {
  if (!view?.dom.isConnected || !view.state.field(historyLinks, false)) return;
  const doc = view.state.doc;
  const lines = new Set();
  const widgets = [];
  for (const marker of markers) {
    if (lines.has(marker.Line) || marker.Line < 1 || marker.Line > doc.lines)
      continue;
    lines.add(marker.Line);
    widgets.push(
      Decoration.widget({
        widget: new HistoryLink(marker, open),
        side: 1,
      }).range(doc.line(marker.Line).to),
    );
  }
  view.dispatch({ effects: historyMarks.of(Decoration.set(widgets, true)) });
}
