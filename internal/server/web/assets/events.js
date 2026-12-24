// サーバーとつないだままにして、セッションの終了をその場で受け取る接続。
//
// サーバーが送るイベント（data は JSON）:
//   session { id }     つながるたびに最初に届く。つながった先のセッション ID
//   remaining { milliseconds } 残り時間。制限時間があるときだけ、session の直後と、その後も定期的に届く
//   ended   { status } セッションの終わり方。これが最後のイベントになる
import { tabId } from "./tab.js";

let source = null;

/** つなぐ。セッションが終わると、接続を閉じてから onEnded に終わり方を渡す。残り時間は届くたびに onRemaining に渡す。 */
export function connectEvents({ onEnded, onRemaining }) {
  source = new EventSource(`/api/events?tab=${encodeURIComponent(tabId)}`);
  source.addEventListener("remaining", (event) => {
    onRemaining(JSON.parse(event.data).milliseconds);
  });
  source.addEventListener("ended", (event) => {
    disconnectEvents();
    onEnded(JSON.parse(event.data).status);
  });
}

/** 接続を閉じる。以後はつなぎ直さない。 */
export function disconnectEvents() {
  source?.close();
  source = null;
}
