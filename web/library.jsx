import React, { useState, useRef, useEffect } from "react";
import {
  X,
  Library,
  Gamepad2,
  PanelsTopLeft,
  Workflow,
  Save,
} from "lucide-react";
import { tools, initial } from "./studio-model";
import { panels, initialDesign, validate } from "./maker-model";

function checked(data) {
  const { mode, maker, layout, vector, flow, program } = data;
  const result = { mode, layout, vector, flow, program: !!program };
  if (data.schema !== 1 || !Object.hasOwn(tools, mode) || !result[mode])
    throw Error("지원하지 않는 설계입니다.");
  for (const [name, canvas] of Object.entries({ layout, vector, flow })) {
    if (!canvas) continue;
    if (
      !Array.isArray(canvas.items) ||
      canvas.items.length > 60 ||
      canvas.items.some(
        (x) =>
          !Object.hasOwn(tools[name], x.type) ||
          typeof x.text !== "string" ||
          (x.type === "pen" &&
            (!Array.isArray(x.points) ||
              x.points.some(
                (p) =>
                  !Array.isArray(p) ||
                  p.length !== 2 ||
                  !p.every(Number.isFinite),
              ))),
      )
    )
      throw Error("캔버스 데이터를 확인하세요.");
  }
  if (maker) {
    if (!Object.hasOwn(panels, maker.tab))
      throw Error("프로그램 유형을 확인하세요.");
    result.maker = { tab: maker.tab };
    for (const key of Object.keys(panels))
      if (maker[key]) result.maker[key] = validate(key, maker[key]);
    if (!result.maker[maker.tab]) throw Error("설계 내용이 없습니다.");
  }
  return result;
}
const samples = [
  [
    "layout",
    "작은 초대장",
    "제목을 바꾸고 배경색을 골라 보세요.",
    PanelsTopLeft,
  ],
  [
    "blocks",
    "별 다섯 개",
    "반복 횟수를 바꾸고 한 단계씩 실행해 보세요.",
    Workflow,
  ],
  [
    "game",
    "별빛 탐험",
    "게임 시작 후 오른쪽으로 한 칸 움직여 보세요.",
    Gamepad2,
  ],
];
function sample(key) {
  const layout = initial("layout");
  layout.items[1].text = "별을 보러 갈래요?";
  layout.items[2].text = "오늘 저녁 8시 · 작은 언덕 위";
  const result = { mode: "layout", layout };
  if (key !== "layout") {
    const design = initialDesign(key);
    if (key === "game") {
      design.items[0].x = 1;
      design.items[0].y = 0;
    }
    result.maker = { tab: key, [key]: design };
    result.program = true;
  }
  return result;
}
export function LibraryButton({
  call,
  book,
  program,
  restore,
  available,
  disabled,
}) {
  const [open, show] = useState(false);
  return (
    <>
      <button
        className="studioOpen"
        onClick={() => show(true)}
        disabled={disabled}
        aria-label="설계 보관함"
      >
        <Library />
        보관함 · 체험
      </button>
      {open && (
        <Shelf
          {...{ call, book, program, restore, available }}
          close={() => show(false)}
        />
      )}
    </>
  );
}
function Shelf({ call, book, program, restore, available, close }) {
  const dialog = useRef();
  const [name, rename] = useState(""),
    [entries, list] = useState([]),
    [error, fail] = useState(""),
    [busy, wait] = useState(false);
  async function request(action, options = {}) {
    wait(true);
    fail("");
    try {
      const response = await call(action, options);
      if (action === "designOpen") restore(checked(JSON.parse(response.Text)));
      else {
        list(response || []);
        if (action === "designSave") rename("");
      }
    } catch (e) {
      fail(e.message);
    } finally {
      wait(false);
    }
  }
  useEffect(() => {
    dialog.current.showModal();
    if (available) request("designList");
  }, []);
  function save() {
    const { mode, layout, vector, flow, maker } = book;
    const data = { schema: 1, mode, layout, vector, flow, maker, program };
    try {
      checked(data);
      request("designSave", { Path: name.trim(), Text: JSON.stringify(data) });
    } catch (e) {
      fail(e.message);
    }
  }
  const replace = () =>
    confirm(
      "현재 Studio 설계와 실행 취소 이력을 교체할까요? 필요한 설계는 먼저 보관하세요. 원본 파일은 유지됩니다.",
    );
  return (
    <dialog
      className="designShelf"
      ref={dialog}
      aria-label="Studio 설계 보관함"
      onCancel={(e) => {
        e.stopPropagation();
        close();
      }}
    >
      <div className="row">
        <strong>Studio · 설계 보관함</strong>
        <span className="grow" />
        <button aria-label="보관함 닫기" onClick={close}>
          <X />
        </button>
      </div>
      <h3>예제로 시작하기</h3>
      <div className="sampleCards">
        {samples.map(([key, title, tip, Icon]) => (
          <button
            key={key}
            aria-label={title}
            disabled={busy}
            onClick={() => {
              if (replace()) restore(sample(key));
            }}
          >
            <Icon />
            <b>{title}</b>
            <span>{tip}</span>
          </button>
        ))}
      </div>
      {available && (
        <>
          <h3>이 프로젝트의 설계 · {entries.length} / 12</h3>
          <p>
            모든 모드의 현재 설계를 서버에 보관합니다. 코드 파일은 변경되지
            않습니다.
          </p>
          <div className="saveDesign">
            <input
              placeholder="설계 이름"
              aria-label="보관할 설계 이름"
              maxLength={60}
              value={name}
              onChange={(e) => rename(e.target.value)}
            />
            <button
              className="primary"
              disabled={busy || !name.trim()}
              onClick={save}
            >
              <Save />새 버전 저장
            </button>
          </div>
          {error && (
            <p role="alert" className="red">
              {error}
            </p>
          )}
          {!entries.length && !busy && !error && <p>보관한 설계가 없습니다.</p>}
          {entries.map((entry) => (
            <div key={entry.ID} className="savedDesign">
              <div>
                <b>{entry.Name}</b>
                <span>{new Date(entry.Saved).toLocaleString("ko-KR")}</span>
              </div>
              <button
                className="btn"
                disabled={busy}
                onClick={() => {
                  if (replace()) request("designOpen", { Choice: entry.ID });
                }}
              >
                열기
              </button>
              <button
                className="btn"
                disabled={busy}
                onClick={() => {
                  if (confirm(entry.Name + " 버전을 영구 삭제할까요?"))
                    request("designDelete", {
                      Choice: entry.ID,
                      Confirmed: true,
                    });
                }}
              >
                삭제
              </button>
            </div>
          ))}
        </>
      )}
    </dialog>
  );
}
