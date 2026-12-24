package e2e

import (
	"net/http"
	"strings"
	"testing"
)

// ほかの Web サイトのスクリプトからは、CORS の許可がなければ
// application/json のリクエストを送れない。ブラウザの画面からは試せないので HTTP を直接呼ぶ。
func TestRequestsFromOtherSitesAreRejected(t *testing.T) {
	t.Parallel()
	for path, forged := range map[string]string{
		"api/submit": `{"answers":[{"id":"q1","text":"偽の回答"}]}`,
		"api/cancel": `{}`,
	} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			qry := startQuestions(t, "名前は？")
			endpoint := qry.url() + path

			for _, contentType := range []string{"", "text/plain", "application/x-www-form-urlencoded"} {
				res := request(t, http.MethodPost, endpoint, contentType, forged)
				if res.StatusCode != http.StatusUnsupportedMediaType {
					t.Errorf("Content-Type %q の応答 = %d, want 415", contentType, res.StatusCode)
				}
			}
			preflight := request(t, http.MethodOptions, endpoint, "", "")
			for name := range preflight.Header {
				if strings.HasPrefix(name, "Access-Control-") {
					t.Errorf("CORS を許可している: %s", name)
				}
			}

			page := openPage(t, qry.url())
			page.fill("名前は？", "本物の回答")
			page.click("button", "送信")
			if got := qry.wait(); !strings.Contains(got.Stdout, "本物の回答") {
				t.Errorf("偽のリクエストでセッションが終わった: %+v", got)
			}
		})
	}
}

func request(t *testing.T, method, url, contentType, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", "https://example.com")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if method == http.MethodOptions {
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)
		req.Header.Set("Access-Control-Request-Headers", "content-type")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res
}
