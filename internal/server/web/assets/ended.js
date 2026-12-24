// 自分のタブの操作以外でセッションが終わったタブ。質問票を残し、上部の帯で理由を示す。
import { showBanner } from "./banner.js";
import { hasInput, makeReadOnly } from "./questions.js";

const PREFIX = "このセッションは終了しました。";
const COPY_HINT = "入力した内容は、この画面からコピーできます。";

/** 終わり方ごとの理由。copyable は、入力があればコピーできることを添えるもの。 */
const REASONS = {
  submitted: { text: "別のタブで送信済みです。" },
  cancelled: { text: "別のタブでキャンセルされました。" },
  timed_out: { text: "制限時間を過ぎたため、回答は送信されていません。", copyable: true },
  interrupted: { text: "qry が中断されたため、回答は送信されていません。", copyable: true },
  // 接続が切れている間に終わり、同じポートで別の qry が動いている。
  replaced: { text: "終了の理由は確認できませんでした。" },
};

/** 終わったタブの表示にする。元には戻せない。 */
export function showEnded(status) {
  const form = document.getElementById("questionnaire");
  for (const dialog of document.querySelectorAll("dialog[open]")) {
    dialog.close();
  }
  makeReadOnly(form);
  form.querySelector(".bar").remove();
  form.classList.add("ended");

  const { text, copyable } = REASONS[status];
  showBanner(PREFIX + text, ...(copyable && hasInput(form) ? [COPY_HINT] : []));
}
