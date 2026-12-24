// qry のサーバーとのやり取り。

/** 回答を送信する。受け付けられたら true を返す。 */
export async function submit(inputs) {
  const response = await fetch("/api/submit", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ answers: inputs }),
  });
  return response.ok;
}
