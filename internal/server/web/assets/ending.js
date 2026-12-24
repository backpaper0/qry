// セッションの終わりと、このタブの状態。自分のタブの操作（送信とキャンセル）で終える処理もここに集める。
import { cancel, submit } from "./api.js";
import { showCancelled, showSubmitted } from "./completion.js";
import { isConnected, markConnected, markLost, resetConnection, setUnconfirmed } from "./connection.js";
import { enableEndingButtons, lockControls, unlockControls } from "./controls.js";
import { showEnded } from "./ended.js";
import { connectEvents, disconnectEvents } from "./events.js";
import { stopProtectingInput } from "./protection.js";
import { tabId } from "./tab.js";

/**
 * このタブの状態。つながっているかどうかは、これとは別に connection.js が持つ。
 *   answering   回答中
 *   requesting  送信かキャンセルの応答を待っている
 *   completed   自分のタブの送信かキャンセルで終わった
 *   ended       それ以外の理由で終わった
 */
let state = "answering";

/** 送信やキャンセルができる状態か。接続が切れている間はできない。 */
export function isAnswering() {
  return state === "answering" && isConnected();
}

/** セッションの終了と接続の状態を、画面に反映し続ける。残り時間は届くたびに onRemaining に渡す。 */
export function watchSession({ onRemaining }) {
  connectEvents({
    onRemaining,
    onConnected() {
      markConnected();
      enableEndingButtons(true);
    },
    onLost: connectionLost,
    onReplaced: () => showEndedElsewhere("replaced"),
    onEnded({ status, tab }) {
      // 自分の操作で終わったときも、応答より先に届いたり、応答だけが失われたりする。
      if (tab === tabId) {
        showCompleted(status);
      } else {
        showEndedElsewhere(status);
      }
    },
  });
}

/** 回答を送信し、受け付けられたら完了の画面に切り替える。 */
export function submitAnswers(inputs) {
  return requestEnd("submitted", () => submit(inputs), "送信できたか確認できませんでした。");
}

/** セッションをキャンセルし、受け付けられたら完了の画面に切り替える。 */
export function cancelSession() {
  return requestEnd("cancelled", cancel, "キャンセルできたか確認できませんでした。");
}

/** セッションを終えるよう qry に求め、その結果を画面に反映する。 */
async function requestEnd(status, request, unconfirmedMessage) {
  if (!isAnswering()) {
    return;
  }
  state = "requesting";
  setUnconfirmed(null);
  lockControls({ submitting: status === "submitted" });

  const result = await request();
  // 応答を待つ間に、終わったと知らされていることがある。
  if (state !== "requesting") {
    return;
  }
  if (result === "accepted") {
    showCompleted(status);
    return;
  }
  if (result === "replaced") {
    showEndedElsewhere("replaced");
    return;
  }
  state = "answering";
  unlockControls();
  enableEndingButtons(isConnected());
  // ended なら、終わり方が /api/events で届くのを待つ。
  if (result === "unconfirmed") {
    // 自動では再送しない。同じセッションにつながっていると分かれば、もう一度操作できる。
    // 終わり方が届く途中かもしれないので、/api/events の今の接続は捨てずに次の ping を待つ。
    connectionLost();
    setUnconfirmed(unconfirmedMessage);
  }
}

function connectionLost() {
  markLost();
  enableEndingButtons(false);
}

/** 自分のタブの操作で終わった表示にする。要求は送らない。 */
function showCompleted(status) {
  leaveAnswering("completed");
  stopProtectingInput();
  if (status === "submitted") {
    showSubmitted();
  } else {
    showCancelled();
  }
}

/** 自分のタブの操作以外で終わった表示にする。要求は送らない。 */
function showEndedElsewhere(status) {
  leaveAnswering("ended");
  showEnded(status);
}

/** 終わった状態にし、qry との接続をやめる。帯も消えるので、理由はこの後に出す。 */
function leaveAnswering(finalState) {
  state = finalState;
  disconnectEvents();
  resetConnection();
  unlockControls();
}
