package e2e

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// helpText は、qry --help の出力を返す。
func helpText(t *testing.T) string {
	t.Helper()
	got := run(t, command{Args: []string{"--help"}})
	if got.ExitCode != 0 || got.Stderr != "" {
		t.Fatalf("qry --help = %+v, want 終了コード 0、stderr なし", got)
	}
	return got.Stdout
}

func TestHelpExplainsUsage(t *testing.T) {
	t.Parallel()
	help := helpText(t)

	if got := run(t, command{Args: []string{"-h"}}); got != (result{Stdout: help}) {
		t.Errorf("qry -h = %+v, want --help と同じ", got)
	}
	// 目安は 80 行。少しの増減で落ちないように余裕を持たせる。
	if lines := strings.Count(help, "\n"); lines > 90 {
		t.Errorf("ヘルプが %d 行ある。80 行程度に収める", lines)
	}
	for _, want := range []string{
		`qry [オプション] "質問1" "質問2"`, "qry [オプション] -f <path>",
		"title", "description", "questions", "id", "type", "question", "options", "other", "label", "recommended",
		"送信", "実行時エラー", "入力エラー", "キャンセル", "タイムアウト", "中断", "130", "143",
		`{"status": "cancelled"}`, `{"status": "timed_out"}`,
		"-f, --file <path>", "--timeout <時間>", "--port <番号>", "QRY_PORT", "--host <アドレス>", "QRY_HOST", "--no-open", "-h, --help", "--version",
		"ポート転送のためにユーザーが設定するもので、呼び出し元は通常指定しない",
		"バックグラウンド",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("ヘルプに %q がない", want)
		}
	}
}

// ヘルプの例をシェルにそのまま渡し、例のとおりに答えると、ヘルプの出力例と同じ結果になる。
func TestHelpExampleWorksAsWritten(t *testing.T) {
	t.Parallel()
	help := helpText(t)
	script := section(t, help, "qry -f - <<'EOF'\n", "\nEOF\n")
	example := section(t, help, "{\n  \"status\": \"submitted\"", "\n}\n")

	path := filepath.Dir(qryBinary) + ":" + recordingOpenerDir
	qry := startCmd(t, exec.Command("/bin/sh", "-c", "exec "+script), command{Path: path})
	page := openPage(t, qry.url())
	page.click("radio", "PostgreSQL")
	page.click("checkbox", "全文検索")
	page.within("group", "必要な機能は？").fill("その他の内容", "CSV 出力")
	page.fill("ほかに制約はありますか？", "特になし")
	page.click("button", "送信")
	got := qry.wait()

	if got.ExitCode != 0 {
		t.Errorf("終了コード = %d, want 0", got.ExitCode)
	}
	if got, want := decodeJSON(t, got.Stdout), decodeJSON(t, example); !reflect.DeepEqual(got, want) {
		t.Errorf("結果 = %v\nヘルプの出力例 = %v", got, want)
	}
}

// section は、text のうち start から end までを、両方を含めて返す。
func section(t *testing.T, text, start, end string) string {
	t.Helper()
	from := strings.Index(text, start)
	if from < 0 {
		t.Fatalf("%q がない:\n%s", start, text)
	}
	length := strings.Index(text[from:], end)
	if length < 0 {
		t.Fatalf("%q の後に %q がない:\n%s", start, end, text)
	}
	return text[from : from+length+len(end)]
}

func decodeJSON(t *testing.T, text string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatalf("JSON として読めない: %v\n%s", err, text)
	}
	return v
}
