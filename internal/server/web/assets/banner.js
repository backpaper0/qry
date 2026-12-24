// 画面の上部に固定する帯。

/** 帯に文を出す。文ごとに 1 段落とし、すでに出ているものは置き換える。 */
export function showBanner(...messages) {
  document.getElementById("banner").replaceChildren(...messages.map((message) => {
    const p = document.createElement("p");
    p.textContent = message;
    return p;
  }));
}
