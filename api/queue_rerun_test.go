package api

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/secondarykey/brender/model"
	"golang.org/x/xerrors"
)

// createDoneJob は終わったジョブを作る（j に設定を入れて渡す）。
func createDoneJob(t *testing.T, j *model.Job) *model.Job {
	t.Helper()
	id, err := model.NewQueueID()
	if err != nil {
		t.Fatalf("NewQueueID: %v", err)
	}
	j.ID = id
	j.Status = model.JobCompleted
	if err := model.CreateJob(context.Background(), j); err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	return j
}

type rerunFixture struct {
	*scheduleFixture
	blender *model.BlenderInstall
	file    *model.ProjectFile
	job     *model.Job
}

// newRerunFixture は「ワークスペースを今は別の設定に変えてある、終わったジョブ」を用意する。
func newRerunFixture(t *testing.T) *rerunFixture {
	t.Helper()
	fx := &rerunFixture{scheduleFixture: newScheduleFixture(t, 1)}
	ctx := context.Background()

	var err error
	if fx.blender, err = model.AddBlenderInstall(ctx, "blender-5.1", "5.1", "5.1"); err != nil {
		t.Fatalf("AddBlenderInstall: %v", err)
	}
	p, err := model.CreateProject(ctx, "R", []string{filepath.Join(fx.free.Path, "now.blend")}, fx.free.ID)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	fx.file = p.Files[0]
	ws, err := model.CreateWorkspace(ctx, p.Project.ID, fx.file.ID, "Default")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	fx.job = createDoneJob(t, &model.Job{
		Name: "R Default(3-7)", Note: "メモ", ErrorMsg: "x", DiskSize: 10, OutputDir: "old-dir",
		ProjectID: p.Project.ID, ProjectFileID: fx.file.ID, WorkspaceID: ws.ID,
		BlenderPath: fx.blender.Path, BlenderFile: "before.blend",
		Scene: "Shot", Engine: "CYCLES", Camera: "Cam", StartFrame: 3, EndFrame: 7, FrameStep: 2, Thread: 4,
		Samples: 64, ResolutionX: 320, ResolutionY: 180, OutputExt: "exr", BlenderFormat: "OPEN_EXR", FPS: 30,
		JobType: model.JobTypeSamplesComparison, SamplesList: "8,16",
	})

	prev := resolveJobScene
	resolveJobScene = func(_, _, _ string) error { return nil }
	t.Cleanup(func() { resolveJobScene = prev })
	return fx
}

// 再実行は、ジョブに残っている設定のまま新しいジョブを作り、もとのジョブには触らない。
func TestRerunJob(t *testing.T) {
	fx := newRerunFixture(t)
	q, err := RerunJob(SystemContext(), fx.job.ID)
	if err != nil {
		t.Fatalf("RerunJob: %v", err)
	}
	if got := fx.startedIDs(t, 1); len(got) != 1 || got[0] != q.ID {
		t.Errorf("started = %v, want [%s]", got, q.ID)
	}

	got, err := model.GetJob(q.ID)
	if err != nil {
		t.Fatalf("GetJob: %v", err)
	}
	if got.ID == fx.job.ID || got.OutputDir == fx.job.OutputDir || filepath.Base(got.OutputDir) != got.ID {
		t.Errorf("id/output dir is not new: %s %s", got.ID, got.OutputDir)
	}
	if got.Status != "" || got.Note != "" || got.ErrorMsg != "" || got.DiskSize != 0 || got.EnqueuedAt == nil {
		t.Errorf("result of the old job was copied: %+v", got)
	}
	// .blend の場所は今のもの。ほかの設定はもとのジョブと同じ
	if got.BlenderFile != fx.file.Path {
		t.Errorf("BlenderFile = %q, want %q", got.BlenderFile, fx.file.Path)
	}
	want, have := *copyJobSettings(fx.job), *copyJobSettings(got)
	want.BlenderFile, have.BlenderFile = "", ""
	if want != have {
		t.Errorf("settings differ:\n got %+v\nwant %+v", have, want)
	}
	if old, err := model.GetJob(fx.job.ID); err != nil || old.Status != model.JobCompleted || old.OutputDir != "old-dir" {
		t.Errorf("old job was changed: %+v, %v", old, err)
	}

	// 同じワークスペースのジョブがキューにある間は断る
	if _, err := RerunJob(SystemContext(), fx.job.ID); err == nil {
		t.Error("second RerunJob must be refused while the first is queued")
	}
}

// 前提がなくなったジョブは、キューに入れずに断る。
func TestRerunJobRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		break_ func(t *testing.T, fx *rerunFixture)
		want   string
	}{
		"ワークスペースが無い": {func(t *testing.T, fx *rerunFixture) {
			if err := model.DeleteWorkspace(fx.job.ProjectID, fx.job.WorkspaceID); err != nil {
				t.Fatal(err)
			}
		}, "ワークスペースが削除"},
		"Blender の登録が無い": {func(t *testing.T, fx *rerunFixture) {
			if err := model.RemoveBlenderInstall(fx.blender.ID); err != nil {
				t.Fatal(err)
			}
		}, "登録されていません"},
		"シーンが無い": {func(t *testing.T, fx *rerunFixture) {
			resolveJobScene = func(_, _, _ string) error { return xerrors.New("no scene") }
		}, "no scene"},
	} {
		t.Run(name, func(t *testing.T) {
			fx := newRerunFixture(t)
			tc.break_(t, fx)
			if _, err := RerunJob(SystemContext(), fx.job.ID); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
			if n, _ := model.CountQueues(); n != 0 {
				t.Errorf("queues = %d, want 0", n)
			}
		})
	}
}
