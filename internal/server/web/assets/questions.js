// 質問ごとの入力の読み取り。種類による違いはここに集める。

/** 質問の要素を、質問票の順に返す。 */
export function questionSections(form) {
  return [...form.querySelectorAll("[data-question-id]")];
}

/** まだ答えていない質問の要素を返す。空白と改行だけの入力は答えとみなさない。 */
export function unansweredSections(form) {
  return questionSections(form).filter((section) => textField(section).value.trim() === "");
}

/** 送信 API に渡す形で、すべての質問の入力を返す。 */
export function readInputs(form) {
  return questionSections(form).map((section) => ({
    id: section.dataset.questionId,
    text: textField(section).value,
  }));
}

function textField(section) {
  return section.querySelector("textarea");
}
