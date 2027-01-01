package exec_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/secondarykey/brender/exec"
)

// スクリプトのエラーを失敗にする指定は、-P より前に無いと効かない。
func TestExitOnScriptErrorArguments(t *testing.T) {
	for name, tc := range map[string]struct {
		python, run string
		on          bool
		want        bool
	}{
		"スクリプトだけ":   {python: "s.py", on: true, want: true},
		"レンダリング":    {run: "s.py", on: true, want: true},
		"指定なし（ツール）": {python: "s.py"},
		"スクリプトなし":   {on: true},
	} {
		t.Run(name, func(t *testing.T) {
			b, err := exec.NewBlender("blender")
			if err != nil {
				t.Fatal(err)
			}
			b.File = "a.blend"
			b.Python, b.RunScript, b.ExitOnScriptError = tc.python, tc.run, tc.on
			args := b.ExportCreateArguments()
			i := slices.Index(args, "--python-exit-code")
			if (i >= 0) != tc.want {
				t.Fatalf("args = %v, want flag = %v", args, tc.want)
			}
			if tc.want && (args[i+1] != "1" || slices.Index(args, "-P") < i) {
				t.Errorf("args = %v, want the flag before -P", args)
			}
		})
	}
}

func TestScriptErrorWriter(t *testing.T) {
	const mine = "Traceback (most recent call last):\r\n" +
		"  File \"C:\\Temp\\samples_1.py\", line 3, in <module>\r\n" +
		"    scene.display.render_aa = str(s)\r\n" +
		"    ^^^^^^^^^^^^^^^^^^^^^^^\r\n" +
		"TypeError: enum \"2\" not found\r\n"
	const addon = "Traceback (most recent call last):\n" +
		"  File \"C:\\addons\\bones.py\", line 9, in unregister\n" +
		"AttributeError: no attribute\n"
	for name, tc := range map[string]struct{ in, want string }{
		"スクリプトのエラー":     {mine, `TypeError: enum "2" not found`},
		"アドオンのエラーは拾わない": {addon, ""},
		"あとのアドオンで消えない":  {addon + mine + addon, `TypeError: enum "2" not found`},
		"エラーなし":         {"Warning: x\nBlender quit\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := exec.NewScriptErrorWriter(`C:\Temp\samples_1.py`)
			if os.PathSeparator == '/' {
				w = exec.NewScriptErrorWriter("/tmp/samples_1.py")
			}
			// 行の途中で切れて届いても読める
			for i := 0; i < len(tc.in); i += 7 {
				w.Write([]byte(tc.in[i:min(i+7, len(tc.in))]))
			}
			if got := w.Error(); got != tc.want {
				t.Errorf("Error() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCheckSamples(t *testing.T) {
	if err := exec.CheckSamples("BLENDER_WORKBENCH", 5, 8, 11, 16, 32); err != nil {
		t.Errorf("usable samples were refused: %v", err)
	}
	if err := exec.CheckSamples("CYCLES", 2, 4, 512); err != nil {
		t.Errorf("CYCLES: %v", err)
	}
	err := exec.CheckSamples("BLENDER_WORKBENCH", 2, 8, 64)
	if err == nil || !strings.Contains(err.Error(), "2, 64（") {
		t.Errorf("err = %v, want the unusable values 2, 64", err)
	}
}

// 開いているシーンではなく、指定したシーンをレンダリングする。
func TestSamplesComparisonScriptRendersScene(t *testing.T) {
	p, err := exec.GetSamplesComparisonPythonFile(&exec.SamplesComparisonRun{Scene: "Second", SamplesList: "8", IsWorkbench: true})
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), "render.render(write_still=True, scene=scene.name)") {
		t.Errorf("the scene is not passed to render:\n%s", src)
	}
}
