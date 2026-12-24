// qry は、質問票をブラウザに表示し、ユーザーの回答を JSON で stdout に返す。
package main

import (
	"os"

	"github.com/backpaper0/qry/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
