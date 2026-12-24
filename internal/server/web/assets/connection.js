// qry とつながっているかと、それを知らせる帯。
import { showBanner } from "./banner.js";

const LOST = "qry との接続が切れました。再接続しています…";
const MAYBE_EXITED = "qry が終了した可能性があります。ターミナルを確認してください。入力した内容は、この画面からコピーできます。";
const RECONNECTED = "qry とつながっています。もう一度操作してください。";
/** 切れてから、qry が終了した可能性を添えるまで。 */
const MAYBE_EXITED_AFTER = 30_000;

let lost = false;
let maybeExited = false;
let timer = null;
// 応答がなく、受け付けられたか分からない操作についての文。なければ null。
let unconfirmed = null;

export function isConnected() {
  return !lost;
}

export function markLost() {
  if (lost) {
    return;
  }
  lost = true;
  timer = setTimeout(() => {
    maybeExited = true;
    update();
  }, MAYBE_EXITED_AFTER);
  update();
}

export function markConnected() {
  stopWaiting();
  update();
}

/**
 * 操作が受け付けられたか分からないことを、帯に出す。null なら消す。
 * すぐにつながっても見落とさないよう、次の操作まで残す。
 */
export function setUnconfirmed(message) {
  unconfirmed = message;
  update();
}

/** セッションが終わったら呼ぶ。以後、帯は変えない。 */
export function stopWaiting() {
  clearTimeout(timer);
  lost = false;
  maybeExited = false;
}

function update() {
  const messages = [];
  if (unconfirmed !== null) {
    messages.push(unconfirmed);
  }
  if (lost) {
    messages.push(LOST);
  } else if (unconfirmed !== null) {
    messages.push(RECONNECTED);
  }
  if (maybeExited) {
    messages.push(MAYBE_EXITED);
  }
  showBanner(...messages);
}
