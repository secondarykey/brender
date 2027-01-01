package api

import (
	"context"

	"github.com/secondarykey/brender/exec"
	"github.com/secondarykey/brender/model"
	"golang.org/x/xerrors"
)

// copyJobSettings はジョブの名前とレンダリングの設定だけを写した、新しいジョブを返す。
// 実行ごとに変わるもの（ID・出力先・時刻・結果・ノート）は写さない。
// Job にレンダリングの設定の項目を足したら、ここにも足す（再実行とリカバリの両方が使う）。
func copyJobSettings(j *model.Job) *model.Job {
	return &model.Job{
		Name:          j.Name,
		ProjectID:     j.ProjectID,
		WorkspaceID:   j.WorkspaceID,
		ProjectFileID: j.ProjectFileID,
		BlenderPath:   j.BlenderPath,
		BlenderFile:   j.BlenderFile,
		Scene:         j.Scene,
		Engine:        j.Engine,
		StartFrame:    j.StartFrame,
		EndFrame:      j.EndFrame,
		FrameStep:     j.FrameStep,
		Thread:        j.Thread,
		Samples:       j.Samples,
		ResolutionX:   j.ResolutionX,
		ResolutionY:   j.ResolutionY,
		Camera:        j.Camera,
		OutputExt:     j.OutputExt,
		BlenderFormat: j.BlenderFormat,
		FPS:           j.FPS,
		JobType:       j.JobType,
		SamplesList:   j.SamplesList,
	}
}

// resolveJobScene はジョブのシーンが .blend に今もあるかを確かめる。テストでは差し替えて Blender を起動しない。
var resolveJobScene = func(blenderPath, blenderFile, scene string) error {
	_, err := exec.ResolveScene(blenderPath, blenderFile, scene)
	return err
}

// RerunJob は終わったジョブを、そのジョブを実行したときの設定でもう一度キューに入れる。
// ワークスペースやファイルの今の設定は使わない（設定を変えたあとでも、同じ設定で実行できるように）。
// .blend は今のファイルを読む。もとのジョブと出力には触らない。
func RerunJob(ctx context.Context, id string) (*model.Queue, error) {
	old, err := model.GetJob(id)
	if err != nil {
		return nil, xerrors.Errorf("RerunJob GetJob: %w", err)
	}
	w, wsErr := model.SelectWorkspace(old.ProjectID, old.WorkspaceID)
	if old.ProjectFileID == "" && wsErr == nil {
		old.ProjectFileID = w.ProjectFileID // ファイルの記録が無い古いジョブ
	}
	// runner 以上の権限が必要
	if err := requireFileRole(ctx, old.ProjectFileID, rolesRunnerUp...); err != nil {
		return nil, err
	}
	if wsErr != nil {
		return nil, xerrors.New("ワークスペースが削除されているため、再実行できません")
	}
	if old.Status == "" {
		return nil, xerrors.New("このジョブはまだ終わっていません")
	}
	// 登録を外した Blender は動かさない
	if err := requireRegisteredBlender(old.BlenderPath); err != nil {
		return nil, err
	}

	job := copyJobSettings(old)
	// ファイルの場所は、登録し直されていることがあるので今のものを使う
	job.BlenderFile, err = resolveBlenderFile(old.ProjectFileID, old.ProjectID)
	if err != nil {
		return nil, err
	}
	// 無いシーンを渡すと Blender は別のシーンをレンダリングしてしまうので、投入の前に確かめる
	if err := resolveJobScene(job.BlenderPath, job.BlenderFile, job.Scene); err != nil {
		return nil, xerrors.Errorf("レンダリング前検証エラー: %w", err)
	}
	return enqueueJob(ctx, job)
}

// requireRegisteredBlender は path が登録中の Blender の実行ファイルかを確かめる。
func requireRegisteredBlender(path string) error {
	list, err := model.ListBlenders()
	if err != nil {
		return xerrors.Errorf("ListBlenders: %w", err)
	}
	for _, b := range list {
		if b.Path == path {
			return nil
		}
	}
	return xerrors.Errorf("このジョブで使った Blender は登録されていません: %s", path)
}
