// 自分のタブの操作でセッションを終える。送信とキャンセルに共通の処理はここに集める。
import { cancel, submit } from "./api.js";
import { showCancelled, showSubmitted } from "./completion.js";

/** 回答を送信し、受け付けられたら完了の画面に切り替える。 */
export function submitAnswers(inputs) {
  return end(() => submit(inputs), showSubmitted);
}

/** セッションをキャンセルし、受け付けられたら完了の画面に切り替える。 */
export function cancelSession() {
  return end(cancel, showCancelled);
}

async function end(request, showCompletion) {
  if (await request()) {
    showCompletion();
  }
}
