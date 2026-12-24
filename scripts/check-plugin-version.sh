#!/bin/sh
# プラグインの版がリリースのタグと一致することを確かめる。
# 使い方: scripts/check-plugin-version.sh vX.Y.Z
set -eu

tag=${1:?タグを指定してください}
manifest=$(dirname "$0")/../.claude-plugin/plugin.json
version=$(jq -er .version "$manifest")

if [ "$tag" != "v$version" ]; then
  echo "エラー: タグ $tag と .claude-plugin/plugin.json の version ($version) が一致しません。" >&2
  exit 1
fi
