// サーバーとつないだままにして、セッションの終了と、接続が切れたことをその場で知る接続。
//
// WebSocket でつなぐ。サーバーが送るメッセージは { event, data } の JSON で、event は次のどれか。
//   session { id }          つながるたびに最初に届く。つながった先のセッション ID
//   ping    {}              つながっている間、数秒おきに届く
//   remaining { milliseconds } 残り時間。制限時間があるときだけ、session の直後と、その後も定期的に届く
//   ended   { status, tab } セッションの終わり方と、終わらせたタブの ID。これが最後のメッセージになる
//
// 途絶えた接続（スリープや ssh の切断の後）ではエラーも起きないので、何も届かなければ切れたとみなす。
import { sessionId, tabId } from "./tab.js";

/** 切れてから次につなぐまで。 */
const RETRY_DELAY = 3_000;
/** つなぎ始めてから session が届くまでの上限。 */
const CONNECT_LIMIT = 5_000;
/** 何も届かなければ切れたとみなすまで。ping の間隔（server/events.go の pingInterval）より十分長くする。 */
const SILENCE_LIMIT = 10_000;

let handlers = null;
// 今の接続か、つなぐ途中の処理をやめるためのもの。
let controller = null;
// 途絶えたとみなすまでか、次につなぐまでの、どちらか 1 つ。
let timer = null;

/**
 * つなぐ。切れたら、disconnectEvents を呼ぶまで打ち切りなくつなぎ直す。
 *   onConnected()        同じセッションにつながっている。つながった後も数秒おきに呼ぶ
 *   onLost()             切れた。つなぎ直しに失敗するたびにも呼ぶ
 *   onRemaining(ミリ秒)  残り時間が届いた。つなぎ直した直後にも呼ぶ
 *   onReplaced()         別のセッションにつながった。以後はつなぎ直さない
 *   onEnded({status, tab}) セッションが終わった。以後はつなぎ直さない
 */
export function connectEvents(callbacks) {
  handlers = callbacks;
  openSocket(startConnecting());
}

async function reconnect() {
  const signal = startConnecting();
  // WebSocket は、失敗が続くとブラウザが次の接続を遅らせる。長く切れた後もすぐに復帰できるよう、
  // HTTP で届くことを確かめてからつなぐ。
  if (await isReachable(signal)) {
    openSocket(signal);
  } else if (!signal.aborted) {
    lose();
  }
}

/** 接続を閉じる。以後はつなぎ直さない。 */
export function disconnectEvents() {
  clearTimeout(timer);
  controller?.abort();
  controller = null;
}

/** 前の接続を捨てる。返す signal は、これからの接続を捨てるときに中止される。 */
function startConnecting() {
  disconnectEvents();
  controller = new AbortController();
  loseAfter(CONNECT_LIMIT);
  return controller.signal;
}

async function isReachable(signal) {
  try {
    const response = await fetch("/", { method: "HEAD", signal });
    return response.ok && !signal.aborted;
  } catch {
    return false;
  }
}

function openSocket(signal) {
  const protocol = location.protocol === "https:" ? "wss:" : "ws:";
  const socket = new WebSocket(`${protocol}//${location.host}/api/events?tab=${encodeURIComponent(tabId)}`);
  signal.addEventListener("abort", () => socket.close());
  // つながらないときも close が起きる。
  socket.addEventListener("close", lose, { signal });
  socket.addEventListener("message", (message) => {
    const { event, data } = JSON.parse(message.data);
    receive[event](data);
  }, { signal });
}

const receive = {
  session({ id }) {
    if (id !== sessionId) {
      disconnectEvents();
      handlers.onReplaced();
      return;
    }
    loseAfter(SILENCE_LIMIT);
    handlers.onConnected();
  },
  ping() {
    loseAfter(SILENCE_LIMIT);
    handlers.onConnected();
  },
  remaining({ milliseconds }) {
    handlers.onRemaining(milliseconds);
  },
  ended(end) {
    disconnectEvents();
    handlers.onEnded(end);
  },
};

function loseAfter(limit) {
  clearTimeout(timer);
  timer = setTimeout(lose, limit);
}

function lose() {
  disconnectEvents();
  timer = setTimeout(reconnect, RETRY_DELAY);
  handlers.onLost();
}
