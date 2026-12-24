// 入力欄とボタンの、使えるかどうかの切り替え。

const form = document.getElementById("questionnaire");
const submitButton = form.querySelector('button[type="submit"]');
const cancelButton = document.getElementById("cancel");
const submitLabel = submitButton.textContent;

let locked = false;
// 無効にするとフォーカスが外れるので、戻すために覚えておく。
let focused = null;

/** 応答を待つ間、入力欄とボタンをすべて無効にする。submitting なら「送信中…」と出す。 */
export function lockControls({ submitting }) {
  locked = true;
  focused = document.activeElement;
  for (const control of form.elements) {
    control.disabled = true;
  }
  if (submitting) {
    submitButton.textContent = "送信中…";
  }
}

/** lockControls の前に戻す。 */
export function unlockControls() {
  if (!locked) {
    return;
  }
  locked = false;
  for (const control of form.elements) {
    control.disabled = false;
  }
  submitButton.textContent = submitLabel;
  if (document.activeElement === document.body) {
    focused?.focus({ preventScroll: true });
  }
}

/** つながっている間だけ、送信とキャンセルのボタンを使えるようにする。入力欄は変えない。 */
export function enableEndingButtons(connected) {
  submitButton.disabled = locked || !connected;
  cancelButton.disabled = locked || !connected;
  if (!connected) {
    document.getElementById("cancel-dialog").close();
  }
}
