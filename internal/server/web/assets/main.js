// 画面の各部品をつなぐ。処理は部品ごとのファイルに書く。
import { setUpCancel } from "./cancel.js";
import { submitAnswers } from "./ending.js";
import { readInputs, selectOtherOnInput, unansweredSections } from "./questions.js";

const form = document.getElementById("questionnaire");

selectOtherOnInput(form);
setUpCancel(form);

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (unansweredSections(form).length > 0) {
    return;
  }
  await submitAnswers(readInputs(form));
});
