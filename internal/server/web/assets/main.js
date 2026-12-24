// 画面の各部品をつなぐ。処理は部品ごとのファイルに書く。
import { setUpCancel } from "./cancel.js";
import { isAnswering, sessionEnded, submitAnswers } from "./ending.js";
import { connectEvents } from "./events.js";
import { protectInput } from "./protection.js";
import { readInputs, selectOtherOnInput } from "./questions.js";
import { trackRemaining } from "./remaining.js";
import { enableSubmitKey } from "./submit-key.js";
import { trackUnanswered } from "./unanswered.js";

const form = document.getElementById("questionnaire");

selectOtherOnInput(form);
// 戻した入力が未回答の表示にも反映されるよう、trackUnanswered より先に呼ぶ。
protectInput(form);
const checkAnswered = trackUnanswered(form);
enableSubmitKey(form);
setUpCancel(form);
connectEvents({ onEnded: sessionEnded, onRemaining: trackRemaining() });

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  // 終わったタブでも、「その他」の欄で Enter を押すと submit が起きる。
  if (!isAnswering() || !checkAnswered()) {
    return;
  }
  await submitAnswers(readInputs(form));
});
