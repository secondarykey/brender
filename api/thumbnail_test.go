package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/jpeg"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/secondarykey/brender/model"
)

// サムネイルはウィンドウには base64 のデータ URI、ブラウザには URL で返す。取得も設定も同じ形。
func TestThumbnailRefByCaller(t *testing.T) {
	fx := newMoveFixture(t)
	// ブラウザからは作業ディレクトリの中の画像しか使えない（requireImageSource）
	src := filepath.Join(fx.oldWd.Path, fx.projectID, "src.png")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 32, 18))); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	window := context.Background()
	browser := WithBrowser(window)

	// 設定
	got, err := SetProjectThumbnail(window, fx.projectID, src)
	if err != nil {
		t.Fatalf("SetProjectThumbnail(window): %v", err)
	}
	if !strings.HasPrefix(got, "data:image/jpeg;base64,") {
		t.Errorf("SetProjectThumbnail(window) = %.40q, want a data URI", got)
	}
	got, err = SetProjectThumbnail(browser, fx.projectID, src)
	if err != nil {
		t.Fatalf("SetProjectThumbnail(browser): %v", err)
	}
	checkThumbnailURL(t, got, fx.projectID)

	// 取得
	got, err = GetProjectThumbnail(window, fx.projectID)
	if err != nil || !strings.HasPrefix(got, "data:image/jpeg;base64,") {
		t.Errorf("GetProjectThumbnail(window) = %.40q, %v; want a data URI", got, err)
	}
	got, err = GetProjectThumbnail(browser, fx.projectID)
	if err != nil {
		t.Fatalf("GetProjectThumbnail(browser): %v", err)
	}
	checkThumbnailURL(t, got, fx.projectID)

	// 無ければ空文字（エラーなし）
	p, err := model.CreateProject(context.Background(), "Empty", nil, fx.oldWd.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, ctx := range []context.Context{window, browser} {
		if got, err := GetProjectThumbnail(ctx, p.Project.ID); got != "" || err != nil {
			t.Errorf("GetProjectThumbnail(no thumbnail) = %q, %v; want empty", got, err)
		}
	}
}

func checkThumbnailURL(t *testing.T, got, projectID string) {
	t.Helper()
	u, err := url.Parse(got)
	if err != nil || u.Path != "/thumbnail" {
		t.Fatalf("got %q, want a /thumbnail URL", got)
	}
	q := u.Query()
	if q.Get("project_id") != projectID || q.Get("v") == "" {
		t.Errorf("query = %v, want project_id=%s and v", q, projectID)
	}
}

// ジョブが終わると、画面の複数の場所が同じサムネイルを同時に取りに来る。
// 作っている途中・置き換えている途中に取っても、書きかけの画像を返さない。
func TestThumbnailConcurrent(t *testing.T) {
	fx := newMoveFixture(t)
	ctx := context.Background()
	file, err := model.AddProjectFile(ctx, fx.projectID, "/tmp/scene.blend")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := model.CreateWorkspace(ctx, fx.projectID, file.ID, "Default")
	if err != nil {
		t.Fatal(err)
	}
	wsDir := filepath.Join(fx.oldWd.Path, fx.projectID, file.ID, ws.ID)
	outDir := filepath.Join(wsDir, "job")
	if err := os.MkdirAll(outDir, 0755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(outDir, "frame_0001.png")
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 32, 18))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	if err := model.CreateJob(ctx, &model.Job{
		ID: "job", ProjectID: fx.projectID, ProjectFileID: file.ID, WorkspaceID: ws.ID,
		OutputDir: outDir, Status: model.JobCompleted, JobType: model.JobTypeTest,
	}); err != nil {
		t.Fatal(err)
	}

	get := func() {
		got, err := GetWorkspaceThumbnail(ctx, fx.projectID, file.ID, ws.ID)
		if err != nil {
			t.Errorf("GetWorkspaceThumbnail: %v", err)
			return
		}
		data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(got, "data:image/jpeg;base64,"))
		if err != nil {
			t.Errorf("base64: %v", err)
			return
		}
		if _, err := jpeg.Decode(bytes.NewReader(data)); err != nil {
			t.Errorf("got a broken JPEG (%d bytes): %v", len(data), err)
		}
	}
	// write が終わるまで、ほかの2か所から取り続ける
	readWhile := func(write func()) {
		done := make(chan struct{})
		var wg sync.WaitGroup
		for range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					get()
					select {
					case <-done:
						return
					default:
					}
				}
			}()
		}
		write()
		close(done)
		wg.Wait()
	}

	for range 3 {
		if err := os.Remove(filepath.Join(wsDir, "thumbnail.jpg")); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		readWhile(get)     // 無いところから作る
		readWhile(func() { // 置き換える
			if _, err := SetWorkspaceThumbnail(ctx, fx.projectID, file.ID, ws.ID, src); err != nil {
				t.Errorf("SetWorkspaceThumbnail: %v", err)
			}
		})
	}

	if left, _ := filepath.Glob(filepath.Join(wsDir, "*.tmp")); len(left) > 0 {
		t.Errorf("temporary files left: %v", left)
	}
}
