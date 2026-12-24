// 下部のバーの残り時間。
//
// ブラウザと qry の時計は、リモートでの利用やスリープでずれる。時刻は比べず、qry から届いた残り時間を
// 元に、届いてからの経過だけをブラウザで数える。残り時間は定期的に届くので、ずれてもそのたびに直る。

const SECOND = 1000;
const MINUTE = 60 * SECOND;
const WARNING = 5 * MINUTE;
/** スクリーンリーダーに読み上げさせる節目。短い順。 */
const MILESTONES = [MINUTE, 5 * MINUTE];

/** 残り時間を表示し続ける。返す関数に、qry から届いた残り時間（ミリ秒）を渡す。 */
export function trackRemaining() {
  const display = document.getElementById("remaining");
  const announcement = document.getElementById("remaining-announcement");
  let received = 0;
  let receivedAt = 0;
  // 前回の表示のときの残り時間。最初の表示では節目を過ぎたとみなさない。
  let previous = null;
  let timer;

  function update() {
    // 終わったタブでは、バーごと画面から外れている。
    if (!display.isConnected) {
      return;
    }
    const remaining = Math.max(received - (performance.now() - receivedAt), 0);
    const text = format(remaining);
    if (display.textContent !== text) {
      display.textContent = text;
    }
    display.classList.toggle("warning", remaining <= WARNING);

    const milestone = MILESTONES.find((m) => remaining <= m && previous > m);
    if (milestone) {
      // スリープなどで節目を大きく過ぎていたら、節目ではなく今の残り時間を伝える。
      announcement.textContent = remaining > milestone - 2 * SECOND ? `残り ${milestone / MINUTE} 分` : text;
      // 読み上げた後は消す。残しておくと、画面をたどったときに古い残り時間が読まれる。
      setTimeout(() => announcement.replaceChildren(), 10 * SECOND);
    }
    previous = remaining;

    if (remaining > 0) {
      // 秒の変わり目を少し過ぎた時点で、次の表示にする。
      timer = setTimeout(update, (remaining % SECOND) + 1);
    }
  }

  return (milliseconds) => {
    clearTimeout(timer);
    received = milliseconds;
    receivedAt = performance.now();
    update();
  };
}

function format(remaining) {
  return remaining < MINUTE
    ? `残り ${Math.ceil(remaining / SECOND)} 秒`
    : `残り ${Math.ceil(remaining / MINUTE)} 分`;
}
