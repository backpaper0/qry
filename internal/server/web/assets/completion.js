// 完了後の、メッセージだけの画面。

export function showSubmitted() {
  show("送信しました。このタブを閉じて、ターミナルに戻ってください。");
}

export function showCancelled() {
  show("キャンセルしました。このタブを閉じて、ターミナルに戻ってください。");
}

function show(message) {
  const p = document.createElement("p");
  p.className = "completion";
  p.setAttribute("role", "status");
  p.textContent = message;
  document.querySelector("main").replaceChildren(p);
  scrollTo(0, 0);
}
