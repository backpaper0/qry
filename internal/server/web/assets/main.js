// 画面の各部品をつなぐ。処理は部品ごとのファイルに書く。
import { setUpCancel } from "./cancel.js";
import { submitAnswers } from "./ending.js";
import { readInputs, selectOtherOnInput } from "./questions.js";
import { enableSubmitKey } from "./submit-key.js";
import { trackUnanswered } from "./unanswered.js";

const form = document.getElementById("questionnaire");

selectOtherOnInput(form);
const checkAnswered = trackUnanswered(form);
enableSubmitKey(form);
setUpCancel(form);

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (!checkAnswered()) {
    return;
  }
  await submitAnswers(readInputs(form));
});
