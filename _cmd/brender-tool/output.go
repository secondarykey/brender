package main

import (
	"os"
	"path/filepath"
	"strings"
)

// resolveOutput は -o の値を、今いるフォルダを基準にした絶対パスにする。
// Blender は相対パスを今いるフォルダから数えず、Windows では C:\ の下に出力するため、渡す前に直す。
//
//   - 空（指定なし）と、"//" で始まるもの（Blender では .blend からの相対パス）はそのまま返す
//   - 最後の区切りは残す（Blender は区切りが無いと、最後の名前をファイル名の頭にする）
func resolveOutput(o string) (string, error) {
	if o == "" || strings.HasPrefix(o, "//") || filepath.IsAbs(o) {
		return o, nil
	}

	abs, err := filepath.Abs(o)
	if err != nil {
		return "", err
	}

	// "." と ".." はフォルダでしかないので、区切りが無くても付ける
	base := filepath.Base(o)
	isDir := os.IsPathSeparator(o[len(o)-1]) || base == "." || base == ".."
	if isDir && !os.IsPathSeparator(abs[len(abs)-1]) {
		abs += string(filepath.Separator)
	}
	return abs, nil
}
