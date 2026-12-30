package exec

import (
	"bytes"
	"path/filepath"
	"strings"
	"sync"
)

// ScriptErrorWriter は Blender の標準エラー出力から、渡したスクリプトの Python のエラー
// （Traceback の最後の「TypeError: ...」の行）を拾う。
// アドオンも Traceback を出すので、スクリプトのファイル名が出てくる Traceback だけを見る。
// 標準出力を混ぜると Traceback の途中に別の行が入るので、ErrorWriter だけにつなぐ。
type ScriptErrorWriter struct {
	mu     sync.Mutex
	script string // スクリプトのファイル名
	buf    []byte
	inside bool // Traceback の中
	mine   bool // 今の Traceback がスクリプトのもの
	msg    string
}

func NewScriptErrorWriter(scriptPath string) *ScriptErrorWriter {
	return &ScriptErrorWriter{script: filepath.Base(scriptPath)}
}

func (w *ScriptErrorWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.buf = append(w.buf, p...)
	for {
		idx := bytes.IndexByte(w.buf, '\n')
		if idx < 0 {
			break
		}
		w.parseLine(strings.TrimRight(string(w.buf[:idx]), "\r"))
		w.buf = w.buf[idx+1:]
	}
	return len(p), nil
}

func (w *ScriptErrorWriter) parseLine(line string) {
	switch {
	case strings.HasPrefix(line, "Traceback (most recent call last):"):
		w.inside, w.mine = true, false
	case !w.inside || line == "":
	case line[0] == ' ' || line[0] == '\t':
		if strings.Contains(line, w.script) {
			w.mine = true
		}
	default:
		// 字下げの無い最初の行がエラーの内容
		if w.mine {
			w.msg = line
		}
		w.inside = false
	}
}

// Error は拾ったエラーの内容を返す。無ければ空。
func (w *ScriptErrorWriter) Error() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.msg
}
