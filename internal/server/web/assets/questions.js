// 質問ごとの入力の読み取り。種類による違いはここに集める。

// 「その他」のラジオボタンかチェックボックス。
const OTHER_SELECTOR = 'input[value="other"]:is([type="radio"], [type="checkbox"])';

/** 「その他」の内容を入力し始めたら「その他」を選ぶ。 */
export function selectOtherOnInput(form) {
  // 同じ input イベントを聞くほかの部品から、選んだ後の状態が見えるよう、capture で先に動かす。
  form.addEventListener("input", (event) => {
    const field = event.target;
    if (field.matches('input[type="text"]') && field.value !== "") {
      field.closest("[data-question-id]").querySelector(OTHER_SELECTOR).checked = true;
    }
  }, { capture: true });
}

/** 質問の要素を、質問票の順に返す。 */
export function questionSections(form) {
  return [...form.querySelectorAll("[data-question-id]")];
}

/** まだ答えていない質問の要素を返す。空白と改行だけの入力は答えとみなさない。 */
export function unansweredSections(form) {
  return questionSections(form).filter((section) => !isAnswered(section));
}

/**
 * ユーザーが何か入力したか。選択だけの場合も含む。
 * 失うと困るかどうかを見るので、回答になっていない空白や、選んでいない「その他」の内容も入力とみなす。
 */
export function hasInput(form) {
  return questionSections(form).some((section) =>
    section.querySelector("input:checked") !== null ||
    [...section.querySelectorAll('textarea, input[type="text"]')].some((field) => field.value !== ""));
}

/**
 * 入力の途中の状態を、restoreDraft で戻せる形で返す。
 * readInputs と違い、選んでいない「その他」の内容も含む。
 */
export function readDraft(form) {
  return inputFields(form).map((field) => isCheckable(field) ? field.checked : field.value);
}

/** 同じ質問票で readDraft が返した状態に戻す。input イベントは起きない。 */
export function restoreDraft(form, draft) {
  inputFields(form).forEach((field, i) => {
    if (isCheckable(field)) {
      field.checked = draft[i];
    } else {
      field.value = draft[i];
    }
  });
}

/** すべての質問の入力欄を、画面の順に返す。 */
function inputFields(form) {
  return questionSections(form).flatMap((section) => [...section.querySelectorAll("textarea, input")]);
}

/** 文章の欄ではなく、ラジオボタンかチェックボックスか。「その他」のものも含む。 */
function isCheckable(field) {
  return field.matches('[type="radio"], [type="checkbox"]');
}

/** すべての入力欄を変更できなくする。文章は選択とコピーができるように、無効にはしない。 */
export function makeReadOnly(form) {
  for (const field of inputFields(form)) {
    if (isCheckable(field)) {
      // readonly の効かない種類なので、無効にする。
      field.disabled = true;
    } else {
      field.readOnly = true;
    }
  }
}

/** 未回答の質問に、何をすればよいかを返す。 */
export function unansweredReason(section) {
  if (isText(section)) {
    return "回答を入力してください";
  }
  return isOtherSelected(section) ? "「その他」の内容を入力してください" : "選択してください";
}

/** 答えの続きを入力する欄にフォーカスする。画面はスクロールしない。 */
export function focusField(section) {
  let field = section.querySelector("textarea, input");
  if (isOtherSelected(section)) {
    field = otherField(section);
  }
  field.focus({ preventScroll: true });
}

/** 送信 API に渡す形で、すべての質問の入力を返す。 */
export function readInputs(form) {
  return questionSections(form).map((section) => {
    const id = section.dataset.questionId;
    if (isText(section)) {
      return { id, text: textField(section).value };
    }
    const other = isOtherSelected(section) ? otherField(section).value : null;
    return { id, selected: selectedOptions(section), other };
  });
}

function isAnswered(section) {
  if (isText(section)) {
    return textField(section).value.trim() !== "";
  }
  // 選択肢も選んでいても、「その他」の内容が空なら答えの途中とみなす。
  if (isOtherSelected(section)) {
    return otherField(section).value.trim() !== "";
  }
  return selectedOptions(section).length > 0;
}

function isText(section) {
  return section.dataset.questionType === "text";
}

function textField(section) {
  return section.querySelector("textarea");
}

/** 選んだ選択肢の位置（0 始まり）を返す。「その他」は含まない。 */
function selectedOptions(section) {
  return [...section.querySelectorAll('input:checked:not([value="other"])')].map((input) => Number(input.value));
}

/** 「その他」を選んでいるか。「その他」のない質問では false。 */
function isOtherSelected(section) {
  return section.querySelector(OTHER_SELECTOR)?.checked ?? false;
}

function otherField(section) {
  return section.querySelector('input[type="text"]');
}
