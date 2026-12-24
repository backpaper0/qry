// このタブが表示している画面の識別。完了の画面に切り替わった後も使えるよう、最初に読み取る。

const { dataset } = document.getElementById("questionnaire");

/** 表示している質問票のセッション ID。 */
export const sessionId = dataset.sessionId;

/** 画面を読み込むたびに変わる ID。サーバーが、読み込み中のタブを見分けるのに使う。 */
export const tabId = dataset.tabId;
