// サーバーとつないだままにして、セッションの終了と、接続が切れたことをその場で知る接続。
//
// サーバーが送るイベント（data は JSON）:
//   session { id }          つながるたびに最初に届く。つながった先のセッション ID
//   ping    {}              つながっている間、数秒おきに届く
//   remaining { milliseconds } 残り時間。制限時間があるときだけ、session の直後と、その後も定期的に届く
//   ended   { status, tab } セッションの終わり方と、終わらせたタブの ID。これが最後のイベントになる
//
// EventSource の自動の再接続には任せない。中継が HTTP のエラーを返すとやめてしまい、
// エラーなしに途絶えた接続（スリープや ssh の切断の後）には気づけないため。
import { sessionId, tabId } from "./tab.js";

/** 切れてから次につなぐまで。 */
const RETRY_DELAY = 3_000;
/** つなぎ始めてから session が届くまでの上限。 */
const CONNECT_LIMIT = 5_000;
/** 何も届かなければ切れたとみなすまで。ping の間隔（server/events.go の pingInterval）より十分長くする。 */
const SILENCE_LIMIT = 10_000;

let handlers = null;
let source = null;
// 途絶えたとみなすまでか、次につなぐまでの、どちらか 1 つ。
let timer = null;

/**
 * つなぐ。切れたら、disconnectEvents を呼ぶまで打ち切りなくつなぎ直す。
 *   onConnected()        同じセッションにつながった
 *   onLost()             切れた。つなぎ直しに失敗するたびにも呼ぶ
 *   onRemaining(ミリ秒)  残り時間が届いた。つなぎ直した直後にも呼ぶ
 *   onReplaced()         別のセッションにつながった。以後はつなぎ直さない
 *   onEnded({status, tab}) セッションが終わった。以後はつなぎ直さない
 */
export function connectEvents(callbacks) {
  handlers = callbacks;
  connect();
}

/** 今の接続を捨てて、すぐにつなぎ直す。 */
export function reconnectEvents() {
  connect();
}

/** 接続を閉じる。以後はつなぎ直さない。 */
export function disconnectEvents() {
  clearTimeout(timer);
  source?.close();
  source = null;
}

function connect() {
  disconnectEvents();
  source = new EventSource(`/api/events?tab=${encodeURIComponent(tabId)}`);
  loseAfter(CONNECT_LIMIT);
  source.addEventListener("error", lose);
  source.addEventListener("session", (event) => {
    if (JSON.parse(event.data).id !== sessionId) {
      disconnectEvents();
      handlers.onReplaced();
      return;
    }
    loseAfter(SILENCE_LIMIT);
    handlers.onConnected();
  });
  source.addEventListener("ping", () => loseAfter(SILENCE_LIMIT));
  source.addEventListener("remaining", (event) => {
    handlers.onRemaining(JSON.parse(event.data).milliseconds);
  });
  source.addEventListener("ended", (event) => {
    disconnectEvents();
    handlers.onEnded(JSON.parse(event.data));
  });
}

function loseAfter(limit) {
  clearTimeout(timer);
  timer = setTimeout(lose, limit);
}

function lose() {
  disconnectEvents();
  timer = setTimeout(connect, RETRY_DELAY);
  handlers.onLost();
}
