// 未回答の質問の表示と、そこへの移動。
import { focusField, questionSections, unansweredReason, unansweredSections } from "./questions.js";

/**
 * 下部のバーの番号と質問の強調を、入力に合わせて更新し続ける。
 *
 * 返す関数は送信の前に呼ぶ。未回答があれば強調して最初の未回答へ移動し、false を返す。
 */
export function trackUnanswered(form) {
  const bar = document.getElementById("unanswered");
  const label = bar.querySelector("span");
  const buttons = [...bar.querySelectorAll("button")];
  // 一度送信しようとするまでは強調しない。
  let highlighting = false;

  function update() {
    const unanswered = unansweredSections(form);
    label.textContent = unanswered.length > 0 ? "未回答" : "すべて回答しました";
    questionSections(form).forEach((section, i) => {
      const isUnanswered = unanswered.includes(section);
      if (buttons[i]) {
        buttons[i].hidden = !isUnanswered;
      }
      highlight(section, highlighting && isUnanswered);
    });
  }

  form.addEventListener("input", update);
  buttons.forEach((button, i) => {
    button.addEventListener("click", () => moveTo(questionSections(form)[i]));
  });
  // ブラウザが再読み込みの前の入力を戻していることがある。
  update();

  return () => {
    const [first] = unansweredSections(form);
    if (!first) {
      return true;
    }
    highlighting = true;
    update();
    moveTo(first);
    return false;
  };
}

function highlight(section, on) {
  section.classList.toggle("highlighted", on);
  section.querySelector(".question-reason").textContent = on ? unansweredReason(section) : "";
}

function moveTo(section) {
  section.scrollIntoView({ block: "start" });
  focusField(section);
}
