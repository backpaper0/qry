// qry のサーバーとのやり取り。
import { sessionId, tabId } from "./tab.js";

/** 応答を待つ上限。途絶えた接続ではエラーも起きないので、打ち切らないと待ち続ける。 */
const RESPONSE_LIMIT = 10_000;

/** 応答の意味。どれでもない応答や、応答がないときは unconfirmed になる。 */
const RESULTS = {
  204: "accepted",
  409: "ended",
  410: "replaced",
};

/**
 * 回答を送信する。返すのは次のどれか。
 *   accepted     受け付けられた
 *   ended        セッションがすでに終わっていた
 *   replaced     つながった先が、この画面と別のセッションだった
 *   unconfirmed  受け付けられたか分からない
 */
export function submit(inputs) {
  return post("/api/submit", { answers: inputs });
}

/** セッションをキャンセルする。返すものは submit と同じ。 */
export function cancel() {
  return post("/api/cancel", {});
}

async function post(path, body) {
  try {
    const response = await fetch(`${path}?${new URLSearchParams({ session: sessionId, tab: tabId })}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
      signal: AbortSignal.timeout(RESPONSE_LIMIT),
    });
    return RESULTS[response.status] ?? "unconfirmed";
  } catch {
    return "unconfirmed";
  }
}
