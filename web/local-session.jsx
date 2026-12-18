const seed = document.documentElement.dataset.recovery;
delete document.documentElement.dataset.recovery;
export const localRecovery =
  !!seed &&
  location.hostname === "127.0.0.1" &&
  !document.documentElement.hasAttribute("data-shared");
const slot = "kiki.local.v2." + seed;
const ttl = 8 * 60 * 60 * 1000;
const encoder = new TextEncoder();
let draftKey, activeToken;
async function wrapKey() {
  if (!draftKey) throw Error("Unavailable");
  return draftKey;
}
async function exchange(headers) {
  const res = await fetch("/local-resume", { method: "POST", headers });
  if (!res.ok) throw Error("Expired");
  const data = await res.json();
  const hash = await crypto.subtle.digest("SHA-256", encoder.encode(data.draft));
  draftKey = await crypto.subtle.importKey("raw", hash, "AES-GCM", false, ["encrypt", "decrypt"]);
  activeToken = data.token;
  return data;
}
export async function restoreLocal() {
  if (!localRecovery) return "";
  try {
    const ticket = localStorage.getItem(slot);
    if (!ticket || ticket.length > 256 || !(Number(ticket.split(".")[0]) > Date.now())) return "";
    if (activeToken) return activeToken;
    return (await exchange({ "X-Kiki-Resume": ticket })).token;
  } catch { return ""; }
}
export async function rememberLocal(token) {
  if (!localRecovery || !token || location.hash.slice(1) !== token) return;
  try {
    const data = await exchange({ "X-Kiki": token });
    localStorage.setItem(slot, data.ticket);
    history.replaceState(null, "", location.pathname + location.search);
  } catch {
    // Keep the original URL available when browser storage is disabled.
  }
}
export function forgetLocal() {
  try {
    localStorage.removeItem(slot);
    for (const name of ["files", "play", "revision", "studio"])
      localStorage.removeItem(slot + "." + name);
  } catch {}
}
export function watchLocal(retry) {
  const listener = (e) => {
    if (e.key === slot && e.newValue)
      location.replace(location.pathname + location.search);
  };
  window.addEventListener("storage", listener);
  window.addEventListener("hashchange", retry);
  return () => {
    window.removeEventListener("storage", listener);
    window.removeEventListener("hashchange", retry);
  };
}

// Drafts never contain execution logs, commands, or model/session credentials
// supplied by the application. Compare the last observed envelope across tabs.
const observed = new Map(),
  previous = new Map(),
  queues = new Map(),
  serials = new Map();
function encodeBytes(bytes) {
  let output = "";
  for (let i = 0; i < bytes.length; i += 16384)
    output += String.fromCharCode(...bytes.subarray(i, i + 16384));
  return btoa(output);
}
export async function readDraft(name) {
  if (!localRecovery) return;
  const id = slot + "." + name;
  try {
    await queues.get(id);
    const raw = localStorage.getItem(id);
    observed.set(id, raw);
    previous.delete(id);
    if (!raw) return;
    const bytes = Uint8Array.from(atob(raw), (c) => c.charCodeAt(0));
    const decoded = await crypto.subtle.decrypt(
      {
        name: "AES-GCM",
        iv: bytes.slice(0, 12),
        additionalData: encoder.encode(id),
      },
      await wrapKey(),
      bytes.slice(12),
    );
    const draft = JSON.parse(new TextDecoder().decode(decoded));
    if (draft.until > Date.now()) {
      previous.set(id, JSON.stringify(draft.data));
      return draft.data;
    }
  } catch {
    /* Another server or damaged storage cannot supply drafts. */
  }
}
export function writeDraft(name, data) {
  if (!localRecovery) return Promise.resolve("");
  const id = slot + "." + name,
    seq = (serials.get(id) || 0) + 1;
  serials.set(id, seq);
  const save = async () => {
    if (serials.get(id) !== seq) return "초안 보관 중";
    if (!localStorage.getItem(slot)) return "자동 복구 꺼짐";
    const payload = JSON.stringify(data);
    if (
      data &&
      previous.get(id) === payload &&
      localStorage.getItem(id) === observed.get(id)
    )
      return "초안 보관됨";
    const iv = crypto.getRandomValues(new Uint8Array(12));
    const bytes =
      data &&
      (await crypto.subtle.encrypt(
        { name: "AES-GCM", iv, additionalData: encoder.encode(id) },
        await wrapKey(),
        encoder.encode(JSON.stringify({ data, until: Date.now() + ttl })),
      ));
    let raw = null;
    if (bytes) {
      const packed = new Uint8Array(iv.length + bytes.byteLength);
      packed.set(iv);
      packed.set(new Uint8Array(bytes), iv.length);
      raw = encodeBytes(packed);
    }
    function commit() {
      if (serials.get(id) !== seq) return "초안 보관 중";
      if (!localStorage.getItem(slot)) return "자동 복구 꺼짐";
      if (localStorage.getItem(id) !== (observed.get(id) ?? null))
        return "다른 탭에서 수정 · 초안 보관 중지";
      if (raw) localStorage.setItem(id, raw);
      else localStorage.removeItem(id);
      observed.set(id, raw);
      previous.set(id, payload);
      return raw ? "초안 보관됨" : "";
    }
    return navigator.locks ? navigator.locks.request(id, commit) : commit();
  };
  const task = (queues.get(id) || Promise.resolve())
    .then(save)
    .catch(() => "초안 보관 실패 · 저장 공간 확인");
  queues.set(id, task);
  return task;
}
