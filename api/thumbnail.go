package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	stdDraw "image/draw"
	"image/jpeg"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/anthonynsimon/bild/blur"
	"github.com/secondarykey/brender/model"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/xerrors"
)

// thumbnailPath はサムネイル種別ごとの thumbnail.jpg のパスを返す（必要なら生成する）。
// workspaceID != "" → ワークスペース、fileID != "" → ファイル、どちらも "" → プロジェクト。
// 生成できない場合は ok=false。取得・設定・HTTP 配信で共用する。
func thumbnailPath(projectID, fileID, workspaceID string) (string, bool) {
	// 権限はファイル単位で見るので、ID の組が正しいことをここで確かめる（checkResourceIDs）
	if checkResourceIDs(projectID, fileID, workspaceID) != nil {
		return "", false
	}
	baseDir, err := GetProjectBaseDir(projectID)
	if err != nil {
		return "", false
	}

	switch {
	case workspaceID != "":
		p := filepath.Join(baseDir, projectID, fileID, workspaceID, "thumbnail.jpg")
		return p, ensureThumbnail(p, func() (*model.Job, error) {
			return model.GetLatestJobForThumbnail(workspaceID)
		})

	case fileID != "":
		p := filepath.Join(baseDir, projectID, fileID, "thumbnail.jpg")
		return p, ensureThumbnail(p, func() (*model.Job, error) {
			return model.GetLatestTestJobByFile(fileID)
		})

	default:
		p := filepath.Join(baseDir, projectID, "thumbnail.jpg")
		if _, err := os.Stat(p); err == nil {
			return p, true
		}
		return "", false
	}
}

// thumbnailLocks は thumbnail.jpg のパスごとの *sync.Mutex。作る・置き換える・読む処理を1つずつにする。
var thumbnailLocks sync.Map

func lockThumbnail(path string) (unlock func()) {
	v, _ := thumbnailLocks.LoadOrStore(path, &sync.Mutex{})
	mu := v.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// ensureThumbnail は path のサムネイルが無ければ、latestJob のジョブの出力から作る。用意できたかを返す。
// ジョブが終わると、画面の複数の場所（ワークスペースの一覧とパネルなど）が同じサムネイルを同時に取りに来る。
// 作るのは最初の1つだけで、ほかは出来上がりを待って使う。
func ensureThumbnail(path string, latestJob func() (*model.Job, error)) bool {
	if _, err := os.Stat(path); err == nil {
		return true
	}
	defer lockThumbnail(path)()
	// 待っている間に出来ていれば、それを使う
	if _, err := os.Stat(path); err == nil {
		return true
	}
	job, err := latestJob()
	if err != nil || job == nil {
		return false
	}
	img, _ := findFirstImage(job.OutputDir)
	return img != "" && convertToJPEG(img, path) == nil
}

// saveThumbnail は画像 src を変換して path のサムネイルにする（あれば置き換える）。
func saveThumbnail(src, path string) error {
	defer lockThumbnail(path)()
	return convertToJPEG(src, path)
}

// thumbnailRef は path のサムネイルを画面へ渡す形にする。ウィンドウには base64 のデータ URI、
// ブラウザには URL（GET /thumbnail）。URL ならブラウザのキャッシュ（304）が効く。
// 返す形はここだけで決める（取得・設定のどの関数もここを通す）。
func thumbnailRef(ctx context.Context, path, projectID, fileID, workspaceID string) (string, error) {
	if !FromBrowser(ctx) {
		// Windows では、置き換えている瞬間に開くと失敗する
		defer lockThumbnail(path)()
		return imageToBase64(path)
	}
	q := url.Values{}
	q.Set("project_id", projectID)
	if fileID != "" {
		q.Set("file_id", fileID)
	}
	if workspaceID != "" {
		q.Set("workspace_id", workspaceID)
	}
	// 作り直したら URL を変えてキャッシュを使わせない。秒では、同じ秒に2回設定したときに古い画像が出る
	if info, err := os.Stat(path); err == nil {
		q.Set("v", fmt.Sprintf("%d", info.ModTime().UnixNano()))
	}
	return "/thumbnail?" + q.Encode(), nil
}

// getThumbnail はサムネイルを画面へ渡す形で返す（必要なら作る）。作れなければ空文字（エラーなし）。
func getThumbnail(ctx context.Context, projectID, fileID, workspaceID string) (string, error) {
	p, ok := thumbnailPath(projectID, fileID, workspaceID)
	if !ok {
		return "", nil
	}
	return thumbnailRef(ctx, p, projectID, fileID, workspaceID)
}

// GetFileThumbnail はファイルのサムネイルを返す（{baseDir}/{projectID}/{fileID}/thumbnail.jpg）。
// 無ければそのファイルの最新の完了した Test ジョブの出力から作って保存する。作れなければ空文字（エラーなし）。
func GetFileThumbnail(ctx context.Context, projectID, fileID string) (string, error) {
	if err := requireFileAccess(ctx, fileID); err != nil {
		return "", err
	}
	return getThumbnail(ctx, projectID, fileID, "")
}

// GetProjectThumbnail はプロジェクトのサムネイルを返す（{baseDir}/{projectID}/thumbnail.jpg）。無ければ空文字。
func GetProjectThumbnail(ctx context.Context, projectID string) (string, error) {
	if err := requireProjectAccess(ctx, projectID); err != nil {
		return "", err
	}
	return getThumbnail(ctx, projectID, "", "")
}

// GetWorkspaceThumbnail はワークスペースのサムネイルを返す（{baseDir}/{projectID}/{fileID}/{workspaceID}/thumbnail.jpg）。
// 無ければそのワークスペースの完了済みジョブの出力から作って保存する。作れなければ空文字（エラーなし）。
func GetWorkspaceThumbnail(ctx context.Context, projectID, fileID, workspaceID string) (string, error) {
	if err := requireFileAccess(ctx, fileID); err != nil {
		return "", err
	}
	return getThumbnail(ctx, projectID, fileID, workspaceID)
}

// ServeThumbnailPath は HTTP 配信用にサムネイルの実パスを返す（アクセス権限チェック込み）。
// プロジェクト配下（fileID あり）はファイルアクセス、それ以外はプロジェクトアクセスで判定する。
func ServeThumbnailPath(ctx context.Context, projectID, fileID, workspaceID string) (string, error) {
	if fileID != "" {
		if err := requireFileAccess(ctx, fileID); err != nil {
			return "", err
		}
	} else {
		if err := requireProjectAccess(ctx, projectID); err != nil {
			return "", err
		}
	}
	p, ok := thumbnailPath(projectID, fileID, workspaceID)
	if !ok {
		return "", nil
	}
	return p, nil
}

// defaultWorkspaceName はファイル登録時に作るワークスペースの名前。
const defaultWorkspaceName = "Default"

// CreateDefaultWorkspace はファイル登録時に、ワークスペース「Default」（既定の設定）を作り、
// そこで Test 出力（中間フレーム1枚・サンプル8）を投入する。
// ファイルのサムネイルは、このファイルの Test ジョブの出力から作る（thumbnailPath）。
func CreateDefaultWorkspace(ctx context.Context, projectID string, file *model.ProjectFile) error {
	ws, err := model.CreateWorkspace(ctx, projectID, file.ID, defaultWorkspaceName)
	if err != nil {
		return err
	}
	// 開始 0・終了 -1 はシーンのフレーム範囲を使う（TestEnqueue がその中間の1枚を出す）
	_, err = TestEnqueue(ctx, projectID, ws.ID, TestRenderParams{StartFrame: 0, EndFrame: -1})
	return err
}

func findFirstImage(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".png" || ext == ".jpg" || ext == ".jpeg" {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", nil
}

const (
	thumbW = 640
	thumbH = 360
)

// makeBlurredBackground は元画像をカバースケールで 640×360 に拡大クロップし、
// bild/blur でガウスブラーをかけた背景を返す。
func makeBlurredBackground(src image.Image, bounds image.Rectangle, srcW, srcH int) *image.RGBA {
	coverScaleX := float64(thumbW) / float64(srcW)
	coverScaleY := float64(thumbH) / float64(srcH)
	coverScale := coverScaleX
	if coverScaleY > coverScale {
		coverScale = coverScaleY
	}
	coverW := int(float64(srcW) * coverScale)
	coverH := int(float64(srcH) * coverScale)

	covered := image.NewRGBA(image.Rect(0, 0, coverW, coverH))
	xdraw.BiLinear.Scale(covered, covered.Bounds(), src, bounds, xdraw.Src, nil)

	cropX := (coverW - thumbW) / 2
	cropY := (coverH - thumbH) / 2
	cropped := image.NewRGBA(image.Rect(0, 0, thumbW, thumbH))
	xdraw.Copy(cropped, image.Point{}, covered, image.Rect(cropX, cropY, cropX+thumbW, cropY+thumbH), xdraw.Src, nil)

	blurred := blur.Gaussian(cropped, 20)
	canvas := image.NewRGBA(image.Rect(0, 0, thumbW, thumbH))
	stdDraw.Draw(canvas, canvas.Bounds(), blurred, image.Point{}, stdDraw.Src)
	return canvas
}

// convertToJPEG は画像 src を 640×360 の JPEG に変換して dstPath に置く。
// dstPath のロック（lockThumbnail）を取ってから呼ぶ（ensureThumbnail・saveThumbnail を使う）。
func convertToJPEG(src, dstPath string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return xerrors.Errorf("read: %w", err)
	}

	var src_img image.Image
	ext := strings.ToLower(filepath.Ext(src))
	switch ext {
	case ".png":
		src_img, err = png.Decode(bytes.NewReader(data))
	case ".jpg", ".jpeg":
		src_img, err = jpeg.Decode(bytes.NewReader(data))
	default:
		return xerrors.Errorf("unsupported format: %s", ext)
	}
	if err != nil {
		return xerrors.Errorf("decode: %w", err)
	}

	bounds := src_img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()

	scaleX := float64(thumbW) / float64(srcW)
	scaleY := float64(thumbH) / float64(srcH)
	scale := scaleX
	if scaleY < scale {
		scale = scaleY
	}
	fitW := int(float64(srcW) * scale)
	fitH := int(float64(srcH) * scale)

	canvas := makeBlurredBackground(src_img, bounds, srcW, srcH)

	offsetX := (thumbW - fitW) / 2
	offsetY := (thumbH - fitH) / 2
	dst_rect := image.Rect(offsetX, offsetY, offsetX+fitW, offsetY+fitH)

	xdraw.BiLinear.Scale(canvas, dst_rect, src_img, bounds, xdraw.Over, nil)

	if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
		return xerrors.Errorf("mkdir: %w", err)
	}
	return writeJPEG(dstPath, canvas)
}

// writeJPEG は一時ファイルに書き終えてから dstPath に置き換える。
// 有るかどうかの確認と HTTP の配信はロックを取らず「有れば完成している」とみなすので、書きかけを dstPath に見せない。
func writeJPEG(dstPath string, img image.Image) error {
	f, err := os.CreateTemp(filepath.Dir(dstPath), "thumbnail-*.tmp")
	if err != nil {
		return xerrors.Errorf("create: %w", err)
	}
	tmp := f.Name()
	defer os.Remove(tmp) // 置き換えたあとは無いので何もしない

	err = jpeg.Encode(f, img, &jpeg.Options{Quality: 85})
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return xerrors.Errorf("write: %w", err)
	}
	// CreateTemp は 0600 で作る。ほかの出力ファイルと同じく、ほかの利用者も読めるようにする
	if err := os.Chmod(tmp, 0644); err != nil {
		return xerrors.Errorf("chmod: %w", err)
	}

	// Windows では、誰かが dstPath を読んでいる間は置き換えられない。読み終わるのを少し待つ
	for i := 0; ; i++ {
		if err = os.Rename(tmp, dstPath); err == nil {
			return nil
		}
		if i >= 20 {
			return xerrors.Errorf("rename: %w", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// SetProjectThumbnail は imagePath の画像を 640x360 JPEG に変換してプロジェクトサムネイルとして保存し、画面へ渡す形（thumbnailRef）で返す。
// プロジェクトの owner・editor だけ。
func SetProjectThumbnail(ctx context.Context, projectID, imagePath string) (string, error) {
	if err := requireProjectRole(ctx, projectID, model.RoleOwner, model.RoleEditor); err != nil {
		return "", err
	}
	if err := requireImageSource(ctx, imagePath); err != nil {
		return "", err
	}
	baseDir, err := GetProjectBaseDir(projectID)
	if err != nil {
		return "", xerrors.Errorf("SetProjectThumbnail: %w", err)
	}
	thumbPath := filepath.Join(baseDir, projectID, "thumbnail.jpg")
	if err := saveThumbnail(imagePath, thumbPath); err != nil {
		return "", xerrors.Errorf("SetProjectThumbnail: %w", err)
	}
	return thumbnailRef(ctx, thumbPath, projectID, "", "")
}

// SetFileThumbnail は imagePath の画像を 640x360 JPEG に変換してファイルサムネイルとして保存し、画面へ渡す形（thumbnailRef）で返す。
func SetFileThumbnail(ctx context.Context, projectID, fileID, imagePath string) (string, error) {
	// editor 以上の権限が必要（サムネイル設定）
	if err := requireFileRole(ctx, fileID, rolesEditorUp...); err != nil {
		return "", err
	}
	if err := checkResourceIDs(projectID, fileID, ""); err != nil {
		return "", err
	}
	if err := requireImageSource(ctx, imagePath); err != nil {
		return "", err
	}
	baseDir, err := GetProjectBaseDir(projectID)
	if err != nil {
		return "", xerrors.Errorf("SetFileThumbnail: %w", err)
	}
	thumbPath := filepath.Join(baseDir, projectID, fileID, "thumbnail.jpg")
	if err := saveThumbnail(imagePath, thumbPath); err != nil {
		return "", xerrors.Errorf("SetFileThumbnail: %w", err)
	}
	return thumbnailRef(ctx, thumbPath, projectID, fileID, "")
}

// SetWorkspaceThumbnail は imagePath の画像を 640x360 JPEG に変換してワークスペースサムネイルとして保存し、画面へ渡す形（thumbnailRef）で返す。
func SetWorkspaceThumbnail(ctx context.Context, projectID, fileID, workspaceID, imagePath string) (string, error) {
	// editor 以上の権限が必要（サムネイル設定）
	if err := requireFileRole(ctx, fileID, rolesEditorUp...); err != nil {
		return "", err
	}
	if err := checkResourceIDs(projectID, fileID, workspaceID); err != nil {
		return "", err
	}
	if err := requireImageSource(ctx, imagePath); err != nil {
		return "", err
	}
	baseDir, err := GetProjectBaseDir(projectID)
	if err != nil {
		return "", xerrors.Errorf("SetWorkspaceThumbnail: %w", err)
	}
	thumbPath := filepath.Join(baseDir, projectID, fileID, workspaceID, "thumbnail.jpg")
	if err := saveThumbnail(imagePath, thumbPath); err != nil {
		return "", xerrors.Errorf("SetWorkspaceThumbnail: %w", err)
	}
	return thumbnailRef(ctx, thumbPath, projectID, fileID, workspaceID)
}

// SetFileThumbnailFromWorkspace はワークスペースのサムネイル（またはジョブ出力）をファイルサムネイルとして保存し、画面へ渡す形（thumbnailRef）で返す。
func SetFileThumbnailFromWorkspace(ctx context.Context, projectID, fileID, workspaceID string) (string, error) {
	// editor 以上の権限が必要（サムネイル設定）
	if err := requireFileRole(ctx, fileID, rolesEditorUp...); err != nil {
		return "", err
	}
	if err := checkResourceIDs(projectID, fileID, workspaceID); err != nil {
		return "", err
	}
	baseDir, err := GetProjectBaseDir(projectID)
	if err != nil {
		return "", xerrors.Errorf("SetFileThumbnailFromWorkspace: %w", err)
	}

	// ワークスペースのサムネイル（無ければジョブの出力から作る）を元にする
	srcPath, ok := thumbnailPath(projectID, fileID, workspaceID)
	if !ok {
		return "", xerrors.New("サムネイルにする画像が見つかりません")
	}
	fileThumbPath := filepath.Join(baseDir, projectID, fileID, "thumbnail.jpg")
	if err := saveThumbnail(srcPath, fileThumbPath); err != nil {
		return "", xerrors.Errorf("SetFileThumbnailFromWorkspace: %w", err)
	}
	return thumbnailRef(ctx, fileThumbPath, projectID, fileID, "")
}

// SetProjectThumbnailFromFile はファイルのサムネイル（またはジョブ出力）をプロジェクトサムネイルとして保存し、画面へ渡す形（thumbnailRef）で返す。
// プロジェクトの owner・editor で、そのファイルを見られる人だけ。
func SetProjectThumbnailFromFile(ctx context.Context, projectID, fileID string) (string, error) {
	if err := requireProjectRole(ctx, projectID, model.RoleOwner, model.RoleEditor); err != nil {
		return "", err
	}
	if err := requireFileInProjectAccess(ctx, projectID, fileID); err != nil {
		return "", err
	}
	baseDir, err := GetProjectBaseDir(projectID)
	if err != nil {
		return "", xerrors.Errorf("SetProjectThumbnailFromFile: %w", err)
	}

	// ファイルのサムネイル（無ければ Test ジョブの出力から作る）を元にする
	srcPath, ok := thumbnailPath(projectID, fileID, "")
	if !ok {
		return "", xerrors.New("サムネイルにする画像が見つかりません")
	}
	projectThumbPath := filepath.Join(baseDir, projectID, "thumbnail.jpg")
	if err := saveThumbnail(srcPath, projectThumbPath); err != nil {
		return "", xerrors.Errorf("SetProjectThumbnailFromFile: %w", err)
	}
	return thumbnailRef(ctx, projectThumbPath, projectID, "", "")
}

func imageToBase64(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", xerrors.Errorf("imageToBase64: %w", err)
	}
	mime := "image/jpeg"
	if strings.ToLower(filepath.Ext(path)) == ".png" {
		mime = "image/png"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}
