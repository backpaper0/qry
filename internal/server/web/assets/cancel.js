// キャンセルボタンと、入力した内容があるときの確認。
import { cancelSession } from "./ending.js";
import { hasInput } from "./questions.js";

export function setUpCancel(form) {
  const dialog = document.getElementById("cancel-dialog");
  document.getElementById("cancel").addEventListener("click", () => {
    if (hasInput(form)) {
      dialog.showModal();
    } else {
      cancelSession();
    }
  });
  document.getElementById("cancel-back").addEventListener("click", () => dialog.close());
  document.getElementById("cancel-confirm").addEventListener("click", () => {
    dialog.close();
    cancelSession();
  });
}
