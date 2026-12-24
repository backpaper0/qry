// qry のサーバーとのやり取り。

/** 回答を送信する。受け付けられたら true を返す。 */
export function submit(inputs) {
  return post("/api/submit", { answers: inputs });
}

/** セッションをキャンセルする。受け付けられたら true を返す。 */
export function cancel() {
  return post("/api/cancel", {});
}

async function post(path, body) {
  const response = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  return response.ok;
}
