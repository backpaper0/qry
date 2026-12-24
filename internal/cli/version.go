package cli

import (
	"regexp"
	"runtime/debug"
)

// releaseVersion は正式なタグの版。タグのない commit に Go が付ける擬似バージョンや、
// プレリリース、commit していない変更を含むビルド（+dirty）は当てはまらない。
var releaseVersion = regexp.MustCompile(`^v([0-9]+\.[0-9]+\.[0-9]+)$`)

// versionText は --version で出す 1 行を返す。
//
// 版は Go がバイナリに埋め込むモジュールの版から読む。go build では git タグから、
// go install では指定した版から決まるので、ビルド時に版を渡す必要はない。
func versionText() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		if m := releaseVersion.FindStringSubmatch(info.Main.Version); m != nil {
			return "qry " + m[1]
		}
	}
	return "qry dev"
}
