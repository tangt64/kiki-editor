// Install in the portal. editorOrigin must come from trusted deployment settings.
// issueCode checks the current user's resource assignment on the portal server.
export function editorButton(editorOrigin, issueCode) {
  const url = new URL(editorOrigin);
  if (
    url.origin !== editorOrigin ||
    !(
      url.protocol === "https:" ||
      (url.protocol === "http:" && url.hostname === "127.0.0.1")
    )
  )
    throw Error("에디터 주소 확인");
  const button = document.createElement("button");
  button.type = "button";
  button.textContent = "KIKI Editor로 열기";
  button.addEventListener("click", async () => {
    const tab = window.open("about:blank", "_blank");
    if (!tab) {
      button.textContent = "팝업 허용 후 다시 열기";
      return;
    }
    tab.opener = null;
    button.disabled = true;
    try {
      const code = await issueCode();
      if (typeof code !== "string" || !code || code.length > 2048)
        throw Error("code");
      const target = new URL(editorOrigin);
      target.hash = new URLSearchParams({ lab: code }).toString();
      tab.location.replace(target.href);
      button.textContent = "KIKI Editor로 열기";
    } catch {
      tab.close();
      button.textContent = "연결 실패 · 다시 시도";
    } finally {
      button.disabled = false;
    }
  });
  return button;
}
