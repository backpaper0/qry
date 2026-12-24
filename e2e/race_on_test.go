//go:build race

package e2e

// raceEnabled は、go test -race のときに qry 自身も -race でビルドするための印。
const raceEnabled = true
