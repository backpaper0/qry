// 画面の各部品をつなぐ。処理は部品ごとのファイルに書く。
import { submit } from "./api.js";
import { showSubmitted } from "./completion.js";
import { readInputs, selectOtherOnInput, unansweredSections } from "./questions.js";

const form = document.getElementById("questionnaire");

selectOtherOnInput(form);

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (unansweredSections(form).length > 0) {
    return;
  }
  if (await submit(readInputs(form))) {
    showSubmitted();
  }
});
