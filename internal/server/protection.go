package server

import (
	"mime"
	"net/http"
)

// contentSecurityPolicy は、質問票に HTML が紛れ込んでもスクリプトを動かさないための備え。
// 画面のファイルに書いたものだけを読み込み、インラインのスクリプトとスタイルは使えない。
// 画像だけは、Markdown に書かれた外部のものを読み込む。
const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; " +
	"img-src https: http:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

func withHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		// 同じポートで別のセッションや別の版の qry が動くことがある。
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// requireJSON は、ほかの Web サイトからの送信を防ぐ。application/json のリクエストは
// ブラウザが事前に CORS の許可を確かめるが、qry は許可を返さない。
func requireJSON(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			http.Error(w, "Content-Type は application/json にしてください", http.StatusUnsupportedMediaType)
			return
		}
		next(w, r)
	})
}
