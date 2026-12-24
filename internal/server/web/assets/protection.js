// 入力の保護。再読み込みしても入力が残るようにし、入力したままタブを閉じる前に確認する。
import { hasInput, readDraft, restoreDraft } from "./questions.js";
import { sessionId } from "./tab.js";

// sessionStorage は同じポートで開いた別のセッションとも共有されるので、セッション ID を添えて保存する。
const KEY = "qry-draft";

let stop = () => {};

/** 再読み込みの前の入力を戻し、以後の入力を守る。 */
export function protectInput(form) {
  const draft = load();
  if (draft === null) {
    clear();
  } else {
    restoreDraft(form, draft);
  }

  const onInput = () => save(readDraft(form));
  const onBeforeUnload = (event) => {
    if (hasInput(form)) {
      // ブラウザ標準の確認が出る。
      event.preventDefault();
    }
  };
  form.addEventListener("input", onInput);
  addEventListener("beforeunload", onBeforeUnload);
  stop = () => {
    form.removeEventListener("input", onInput);
    removeEventListener("beforeunload", onBeforeUnload);
    clear();
  };
}

/** 保存した入力を消し、確認も出さないようにする。自分のタブの送信かキャンセルで終わったときに呼ぶ。 */
export function stopProtectingInput() {
  stop();
}

/** このセッションで保存した入力を返す。なければ null。 */
function load() {
  try {
    const saved = JSON.parse(sessionStorage.getItem(KEY));
    return saved?.sessionId === sessionId ? saved.draft : null;
  } catch {
    // 保存できない設定のブラウザか、qry が保存したものではない。
    return null;
  }
}

function save(draft) {
  try {
    sessionStorage.setItem(KEY, JSON.stringify({ sessionId, draft }));
  } catch {
    // 保存できない設定や容量の超過でも、回答は続けられる。
  }
}

function clear() {
  try {
    sessionStorage.removeItem(KEY);
  } catch {
    // 保存できない設定なら、消すものもない。
  }
}
