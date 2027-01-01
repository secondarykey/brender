package api

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/secondarykey/brender/model"
)

// TestMain は、環境変数があればテストバイナリを疑似 Blender として動かす
// （Blender の引数は go test のフラグとして読めないので、読まれる前に分ける）。
func TestMain(m *testing.M) {
	if mode := os.Getenv("BRENDER_FAKE_RENDER"); mode != "" {
		os.Exit(fakeRender(mode, os.Args[1:]))
	}
	os.Exit(m.Run())
}

// fakeRender は Blender と同じく、スクリプトが落ちても --python-exit-code が -P より前に無ければ 0 で終わる。
func fakeRender(mode string, args []string) int {
	p := slices.Index(args, "-P")
	switch mode {
	case "script_error":
		fmt.Fprintf(os.Stderr, "Traceback (most recent call last):\n  File \"%s\", line 3, in <module>\nTypeError: enum \"2\" not found\n", args[p+1])
		if i := slices.Index(args, "--python-exit-code"); i >= 0 && i < p {
			return 1
		}
	case "crash":
		return 3
	}
	return 0
}

func TestScriptErrorFailsJob(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("Executable: %v", err)
	}
	for _, jobType := range []string{model.JobTypeSamplesComparison, model.JobTypeRender} {
		for _, tc := range []struct{ mode, status, msg string }{
			{"ok", model.JobCompleted, ""},
			{"script_error", model.JobError, `スクリプトのエラー: TypeError: enum "2" not found`},
			{"crash", model.JobError, "exit status 3"},
		} {
			t.Run(jobType+"/"+tc.mode, func(t *testing.T) {
				fx := newScheduleFixture(t, 1)
				t.Setenv("BRENDER_FAKE_RENDER", tc.mode)
				id := fx.add(t, fx.freePrj, model.QueueRunning)
				job := &model.Job{
					ID: id, ProjectID: fx.freePrj, WorkspaceID: id, JobType: jobType, SamplesList: "2,4",
					BlenderPath: self, BlenderFile: "a.blend", Scene: "Scene", Engine: "BLENDER_WORKBENCH",
					OutputDir: t.TempDir(), StartFrame: 1, EndFrame: 1,
				}
				q := &model.Queue{ID: id}
				if jobType == model.JobTypeSamplesComparison {
					executeSamplesComparison(q, job)
				} else {
					executeQueue(q, job)
				}
				got, err := model.GetJob(id)
				if err != nil {
					t.Fatalf("GetJob: %v", err)
				}
				if got.Status != tc.status || got.ErrorMsg != tc.msg {
					t.Errorf("status = %q, error = %q, want %q, %q", got.Status, got.ErrorMsg, tc.status, tc.msg)
				}
			})
		}
	}
}

// エンジンで使えないサンプル数は、どの入口からでもキューに入れずに断る。
func TestEnqueueRefusesUnusableSamples(t *testing.T) {
	fx := newScheduleFixture(t, 1)
	job := func(ws, engine, list string, samples int) *model.Job {
		return &model.Job{ProjectID: fx.freePrj, WorkspaceID: ws, Engine: engine, SamplesList: list, Samples: samples, JobType: model.JobTypeSamplesComparison}
	}
	for _, j := range []*model.Job{
		job("a", "BLENDER_WORKBENCH", "2,4,8", 0),
		job("b", "BLENDER_WORKBENCH", "", 64),
	} {
		if _, err := enqueueJob(context.Background(), j); err == nil || !strings.Contains(err.Error(), "Workbench で使えないサンプル数") {
			t.Errorf("%s/%d: err = %v, want refused", j.SamplesList, j.Samples, err)
		}
	}
	if n, _ := model.CountQueues(); n != 0 {
		t.Fatalf("queues = %d, want 0", n)
	}
	for _, j := range []*model.Job{
		job("c", "BLENDER_WORKBENCH", "5,8,11,16,32", 0),
		job("d", "BLENDER_WORKBENCH", "", 0),
		job("e", "CYCLES", "2,4,512", 0),
	} {
		if _, err := enqueueJob(context.Background(), j); err != nil {
			t.Errorf("%s %s: %v", j.Engine, j.SamplesList, err)
		}
	}
}
