// Ctrl/⌘ + Enter での送信。

/** 画面のどこからでも Ctrl/⌘ + Enter で送信できるようにし、OS に合わせた案内を出す。 */
export function enableSubmitKey(form) {
  const isApple = /^(Mac|iPhone|iPad)/.test(navigator.platform);
  document.getElementById("submit-key").textContent = isApple ? "⌘ + Enter" : "Ctrl + Enter";

  document.addEventListener("keydown", (event) => {
    if (event.key !== "Enter" || !(event.ctrlKey || event.metaKey) || isComposing(event)) {
      return;
    }
    // フォーカスのあるボタンが押されたり、二重に送信されたりしないようにする。
    event.preventDefault();
    // 確認のダイアログを開いている間は何もしない。
    if (!event.repeat && document.querySelector("dialog[open]") === null) {
      form.requestSubmit();
    }
  });
}

/** Safari は変換を確定するキーで isComposing を false にするので、keyCode も見る。 */
function isComposing(event) {
  return event.isComposing || event.keyCode === 229;
}
