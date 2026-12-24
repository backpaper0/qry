// セッションの終わりと、このタブの状態。自分のタブの操作（送信とキャンセル）で終える処理もここに集める。
import { cancel, submit } from "./api.js";
import { showCancelled, showSubmitted } from "./completion.js";
import { showEnded } from "./ended.js";
import { disconnectEvents } from "./events.js";
import { stopProtectingInput } from "./protection.js";

/**
 * このタブの状態。
 *   answering   回答中
 *   requesting  送信かキャンセルの応答を待っている
 *   completed   自分のタブの送信かキャンセルで終わった
 *   ended       それ以外の理由で終わった
 */
let state = "answering";
// サーバーから届いた終わり方。届くまでは null。
let endedStatus = null;

/** 送信やキャンセルができる状態か。 */
export function isAnswering() {
  return state === "answering";
}

/** 回答を送信し、受け付けられたら完了の画面に切り替える。 */
export function submitAnswers(inputs) {
  return end(() => submit(inputs), showSubmitted);
}

/** セッションをキャンセルし、受け付けられたら完了の画面に切り替える。 */
export function cancelSession() {
  return end(cancel, showCancelled);
}

/** セッションが終わったと知らされたときに呼ぶ。 */
export function sessionEnded(status) {
  endedStatus = status;
  // 自分の送信やキャンセルで終わったときも、応答より先に届くことがある。応答を見てから決める。
  if (state === "answering") {
    state = "ended";
    showEnded(status);
  }
}

async function end(request, showCompletion) {
  if (!isAnswering()) {
    return;
  }
  state = "requesting";
  let accepted = false;
  try {
    accepted = await request();
  } finally {
    if (accepted) {
      state = "completed";
      disconnectEvents();
      stopProtectingInput();
      showCompletion();
    } else {
      state = "answering";
      if (endedStatus !== null) {
        sessionEnded(endedStatus);
      }
    }
  }
}
