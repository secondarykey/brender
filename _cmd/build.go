//go:build ignore

// build.go は版上げ・ビルド・インストール・配布物づくりを 1 つにまとめたスクリプト(wails3 スキルの標準)。
// wails3・npm・git はここから呼ぶ。リポジトリルートで動かす(ほかの場所から呼んでもルートに移る)。
//
//	go run ./_cmd/build.go version                 今の版を出す(-next で次の版、-all で上がる先の一覧)
//	go run ./_cmd/build.go versionup               版を上げ、ビルド情報を反映してコミットする(v+今の版のタグがあれば patch を上げる)
//	go run ./_cmd/build.go versionup minor         minor を上げる(major・1.2.3 も書ける。patch は引数なしと同じ)
//	go run ./_cmd/build.go sync                    版を上げずにビルド情報を反映する(コミットしない)
//	go run ./_cmd/build.go check                   ビルド情報が version にそろっているか確かめる(CI のタグの前)
//	go run ./_cmd/build.go install                 全アプリをビルドし、起動中のものを止めてコピーする(-only・-dest)
//	go run ./_cmd/build.go dist                    配布物の zip を dist/ に作る(CI の release.yml が呼ぶ)
//	go run ./_cmd/build.go audit                   全アプリの frontend で npm audit fix をして、package.json・lock だけをコミットする
//	go run ./_cmd/build.go audit -check            npm audit で見るだけ(何も変えない)
//	go run ./_cmd/build.go ldflags -next -label Local -commit   exe に埋め込む -X を出す(build/<OS>/Taskfile.yml 用)
//
// 版の正は versionFile の 1 行。versionup・sync が各アプリの version・build/config.yml・frontend/package.json・
// package-lock.json に写し、wails3 update build-assets で各 OS のファイル(info.json・Info.plist など)を作り直す。
//
// 個人の値(コピー先など)は Git 管理外の _cmd/local.env に KEY=VALUE で書く(worktree ではメインのチェックアウトのものを読む)。
//
//	DEPLOY_DEST=D:/Program Files/brender        install のコピー先(全アプリ)
//	DEPLOY_DEST_BRENDER=D:/tmp/brender          アプリごとに変えるとき(DEPLOY_DEST_ + 名前の大文字)
//
// 標準ライブラリだけで書く(go run で動かすので、モジュールの依存を増やさない)。

package main

import (
	"archive/zip"
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// ---------------------------------------------------------------------------
// ★ リポジトリごとに書き換えるのはここだけ

const (
	// 版の正(全アプリ同じ版)。ほかのアプリの version ファイルにも同じ版を書く
	versionFile = "_cmd/brender/version"
	// zip・コミットのメッセージに使う名前
	repoName = "brender"
	// CI(.github/workflows/release.yml)がタグを打つなら true。false なら versionup がタグを打つ(push はしない)
	ciTags = true
	// ビルド情報のコミットの 2 行目(空なら付けない)
	commitTrailer = "Glory to mankind."
)

var apps = []App{
	{
		Name:    "brender",
		Dir:     "_cmd/brender",
		Product: "brender",
		// universal(arm64 + amd64)の .app を作る。arm64 だけでよければ空にする(wails3 package)
		MacTask:      "darwin:package:universal",
		MacUniversal: true,
		Extras: []Extra{
			{Name: "brender-tool", Pkg: "./_cmd/brender-tool", VersionVar: "main.version"},
		},
	},
}

// ---------------------------------------------------------------------------

// App は _cmd/ の下の Wails のアプリ 1 つ
type App struct {
	Name         string  // -only で選ぶ名前。exe の名前(wails3 update build-assets の -binaryname・Taskfile.yml の APP_NAME)
	Dir          string  // Taskfile.yml のあるディレクトリ(ルートから)
	Product      string  // wails3 update build-assets の -name(config.yml からは読まれない)
	MacTask      string  // macOS の配布物を作る wails3 task。空なら wails3 package
	MacUniversal bool    // macOS の配布物が universal(zip の名前・Extras の作り方が変わる)
	Extras       []Extra // 同じ bin/ に入れる Go の exe(Wails ではない。CLI など)
}

// Extra は Wails ではない Go の exe。CGO_ENABLED=0 で作り、版を -X で渡す
type Extra struct {
	Name       string // exe の名前
	Pkg        string // go build に渡すパッケージ(ルートから)
	VersionVar string // 版を入れる変数(-X <VersionVar>=<版>)。空なら渡さない
}

// buildInfoFiles は versionup・sync が書き換えうるファイル(アプリのディレクトリから)。あるものだけコミットする
var buildInfoFiles = []string{
	"version",
	"build/config.yml",
	"build/darwin/Info.plist",
	"build/darwin/Info.dev.plist",
	"build/darwin/icons.icns",
	"build/linux/desktop",
	"build/linux/nfpm/nfpm.yaml",
	"build/windows/info.json",
	"build/windows/icon.ico",
	"build/windows/nsis/wails_tools.nsh",
	"build/windows/wails.exe.manifest",
	"frontend/package.json",
	"frontend/package-lock.json",
}

const usage = `usage: go run ./_cmd/build.go <command> [args]

commands:
  version [-next|-all]            今の版(-next: 次の版、-all: タグの有無と versionup で上がる先)を出す
  versionup [minor|major|X.Y.Z]   版を上げ、ビルド情報を反映してコミットする(引数なしは、出した版なら patch +1)
  sync                            版を上げずにビルド情報を反映する(コミットしない)
  check                           ビルド情報が version にそろっているか確かめる
  install [-only name] [-dest dir]  ビルドして、起動中のものを止めてコピーする
  dist                            配布物の zip を dist/ に作る
  audit [-check] [npm の引数]      npm audit fix をして package.json・lock だけをコミットする(-check は見るだけ)
  ldflags [-next] [-label L] [-commit]  exe に埋め込む -X を出す
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := toRoot(); err != nil {
		fail(err)
	}
	cmd, args := os.Args[1], os.Args[2:]
	var err error
	switch cmd {
	case "version":
		err = cmdVersion(args)
	case "versionup":
		err = cmdVersionup(args)
	case "sync":
		err = cmdSync(args)
	case "check":
		err = cmdCheck(args)
	case "install":
		err = cmdInstall(args)
	case "dist":
		err = cmdDist(args)
	case "audit":
		err = cmdAudit(args)
	case "ldflags":
		err = cmdLdflags(args)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		err = fmt.Errorf("unknown command: %s", cmd)
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "build.go: %v\n", err)
	os.Exit(1)
}

// toRoot はリポジトリルートに移る(versionFile などはルートからのパス)
func toRoot() error {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return fmt.Errorf("git のリポジトリの中で動かしてください: %w", err)
	}
	return os.Chdir(strings.TrimSpace(string(out)))
}

// ---------------------------------------------------------------------------
// version

func cmdVersion(args []string) error {
	fl := flag.NewFlagSet("version", flag.ExitOnError)
	next := fl.Bool("next", false, "次の版(v+今の版のタグがあれば patch +1、無ければ今の版)を出す")
	all := fl.Bool("all", false, "今の版・タグの有無・versionup で上がる先をまとめて出す")
	fl.Parse(args)
	v, err := currentVersion()
	if err != nil {
		return err
	}
	if *all {
		return printVersionAll(v)
	}
	if *next {
		if v, err = nextVersion(v); err != nil {
			return err
		}
	}
	fmt.Println(v)
	return nil
}

// printVersionAll は今の版の状態と、versionup で上がる先を出す
func printVersionAll(v ver) error {
	tagged, err := tagExists(v)
	if err != nil {
		return err
	}
	next, err := nextVersion(v)
	if err != nil {
		return err
	}
	released, err := releasedVersions()
	if err != nil {
		return err
	}
	last := "-"
	if len(released) > 0 {
		last = "v" + released[0].String()
	}
	minor, err := raiseVersion(v, ver.addMinor)
	if err != nil {
		return err
	}
	major, err := raiseVersion(v, ver.addMajor)
	if err != nil {
		return err
	}

	state := "unreleased"
	if tagged {
		state = "released"
	}
	fmt.Printf("current:          %s (%s)\n", v, state)
	fmt.Printf("released:        %s\n", last)
	fmt.Printf("versionup:        %s\n", next)
	fmt.Printf("versionup minor:  %s\n", minor)
	fmt.Printf("versionup major:  %s\n", major)
	return nil
}

// ---------------------------------------------------------------------------
// versionup・sync

func cmdVersionup(args []string) error {
	fl := flag.NewFlagSet("versionup", flag.ExitOnError)
	fl.Parse(args)

	// ビルド情報のファイルに記録していない変更があると、それもコミットしてしまうので止める
	files := existingBuildInfoFiles()
	if dirty := changedFiles(files); len(dirty) > 0 {
		msg := "ビルド情報のファイルに記録していない変更があります。先にコミットするか戻してください:\n  " + strings.Join(dirty, "\n  ")
		for _, f := range dirty {
			if strings.HasSuffix(f, "package-lock.json") {
				// wails3 build の npm install が lock を書き換えることがある(npm の版の違い・範囲指定の解決)
				msg += "\npackage-lock.json は、npm audit fix など意図した変更ならコミット、ビルドで書き換わっただけなら git checkout -- <パス> で戻してください"
				break
			}
		}
		return errors.New(msg)
	}

	// タグは CI が打つので、GitHub のタグを取ってから決める(取らないと、出した版をまた使ってしまう)
	if err := run("", "git", "fetch", "--tags", "--quiet"); err != nil {
		fmt.Fprintln(os.Stderr, "warning: git fetch --tags に失敗しました。手元のタグだけで版を決めます")
	}

	now, err := currentVersion()
	if err != nil {
		return err
	}
	var to ver
	arg := fl.Arg(0)
	switch arg {
	case "":
		if to, err = nextVersion(now); err != nil {
			return err
		}
	case "patch":
		// 引数なしと同じ。まだ出していない版(タグ無し)を飛ばして上げない
		if to, err = nextVersion(now); err != nil {
			return err
		}
	case "minor":
		if to, err = raiseVersion(now, ver.addMinor); err != nil {
			return err
		}
	case "major":
		if to, err = raiseVersion(now, ver.addMajor); err != nil {
			return err
		}
	default:
		if to, err = parseVer(arg); err != nil {
			return err
		}
	}
	if exists, err := tagExists(to); err != nil {
		return err
	} else if exists {
		return fmt.Errorf("タグ v%s はもうあります。版を指定してください(go run ./_cmd/build.go versionup X.Y.Z)", to)
	}
	fmt.Printf("version: %s -> %s\n", now, to)
	if to == now && (arg == "minor" || arg == "major") {
		fmt.Printf("note: %s はまだ出していないので、そのまま使います(ほかの版にするなら X.Y.Z で指定する)\n", now)
	}

	// ここから先で失敗したら、書き換えたビルド情報を元に戻す(始めに変更が無いことを確かめてあるので、消えるのは自分の書き換えだけ)
	undo := func(cause error) error {
		dirty := changedFiles(files)
		if len(dirty) == 0 {
			return cause
		}
		fmt.Fprintln(os.Stderr, "undo: 書き換えたビルド情報を元に戻します")
		return errors.Join(cause, run("", "git", append([]string{"checkout", "HEAD", "--"}, dirty...)...))
	}
	if err := writeBuildInfo(to); err != nil {
		return undo(err)
	}

	changed := changedFiles(files)
	if len(changed) == 0 {
		fmt.Println("build info: no changes")
	} else {
		cmd := []string{"commit", "-m", fmt.Sprintf("chore: %s %s のビルド情報を反映する", repoName, to)}
		if commitTrailer != "" {
			cmd = append(cmd, "-m", commitTrailer)
		}
		cmd = append(cmd, "--")
		cmd = append(cmd, changed...)
		if err := run("", "git", cmd...); err != nil {
			return undo(err)
		}
	}

	if ciTags {
		fmt.Printf("tag: skipped(v%s は CI が打つ。リリースするなら PR に release のラベルを付ける)\n", to)
		return nil
	}
	return run("", "git", "tag", "v"+to.String())
}

func cmdSync(args []string) error {
	fl := flag.NewFlagSet("sync", flag.ExitOnError)
	fl.Parse(args)
	v, err := currentVersion()
	if err != nil {
		return err
	}
	fmt.Println("version:", v)
	return writeBuildInfo(v)
}

// writeBuildInfo は版を各ファイルに写し、ビルド情報を作り直す
func writeBuildInfo(v ver) error {
	// config.yml・package.json を先に書き、全部できてから正の version を書く(途中で失敗しても食い違いを残さない)
	type edit struct {
		path string
		rg   *regexp.Regexp
	}
	var edits []edit
	for _, a := range apps {
		edits = append(edits, edit{filepath.Join(a.Dir, "build", "config.yml"), configRg})
		if p := filepath.Join(a.Dir, "frontend", "package.json"); fileExists(p) {
			edits = append(edits, edit{p, packRg})
		}
	}
	outs := make([][]byte, len(edits))
	for i, e := range edits {
		out, err := replaceVersion(e.path, e.rg, v)
		if err != nil {
			return err
		}
		outs[i] = out
	}
	for i, e := range edits {
		if err := os.WriteFile(e.path, outs[i], 0644); err != nil {
			return err
		}
	}
	for _, a := range apps {
		p := filepath.Join(a.Dir, "version")
		if p != filepath.FromSlash(versionFile) && !fileExists(p) {
			continue
		}
		if err := os.WriteFile(p, []byte(v.String()+"\n"), 0644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(versionFile, []byte(v.String()+"\n"), 0644); err != nil {
		return err
	}

	for _, a := range apps {
		// package-lock.json の版を package.json にそろえる。npm install --package-lock-only は npm の版によって
		// ほかの行まで書き換える(npm 10 は libc の欄を消す)ので、版の 2 か所だけを書き換える
		if p := filepath.Join(a.Dir, "frontend", "package-lock.json"); fileExists(p) {
			if err := writeLockVersion(p, v); err != nil {
				return err
			}
		}
		// wails3 update build-assets は build/ の下のほかのファイル(Taskfile.yml など)も作り直すことがあるので、
		// 前に変更の無かったファイルのうち、ビルド情報でないものは元に戻す
		before := dirtySet(filepath.Join(a.Dir, "build"))
		// 失敗しても、ビルド情報でないファイルを戻してから返す
		updateErr := run(a.Dir, "wails3", "update", "build-assets",
			"-name", a.Product, "-binaryname", a.Name, "-config", "build/config.yml", "-dir", "build")
		keep := map[string]bool{}
		for _, f := range buildInfoFiles {
			keep[filepath.ToSlash(filepath.Join(a.Dir, f))] = true
		}
		for f := range dirtySet(filepath.Join(a.Dir, "build")) {
			if before[f] || keep[f] {
				continue
			}
			fmt.Printf("restore: %s(build-assets が書き換えたが、ビルド情報ではない)\n", f)
			if err := run("", "git", "checkout", "--", f); err != nil {
				return errors.Join(updateErr, err)
			}
		}
		if updateErr != nil {
			return updateErr
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// check

func cmdCheck(args []string) error {
	v, err := currentVersion()
	if err != nil {
		return err
	}
	var ng []string
	for _, a := range apps {
		for _, f := range []string{
			"build/config.yml",
			"build/windows/info.json",
			"build/darwin/Info.plist",
			"build/linux/nfpm/nfpm.yaml",
			"frontend/package.json",
		} {
			p := filepath.Join(a.Dir, f)
			b, err := os.ReadFile(p)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			} else if err != nil {
				return err
			}
			if !strings.Contains(string(b), v.String()) {
				ng = append(ng, filepath.ToSlash(p))
			}
		}
	}
	if len(ng) > 0 {
		for _, p := range ng {
			// GitHub Actions ではファイルに印が付く
			fmt.Printf("::error file=%s::版 %s が入っていません。手元で go run ./_cmd/build.go sync(版上げなら versionup)を実行してください\n", p, v)
		}
		return fmt.Errorf("ビルド情報が version(%s)にそろっていません", v)
	}
	fmt.Printf("check: ok(%s)\n", v)
	return nil
}

// ---------------------------------------------------------------------------
// install

func cmdInstall(args []string) error {
	fl := flag.NewFlagSet("install", flag.ExitOnError)
	only := fl.String("only", "", "1 つだけ(アプリの名前)")
	dest := fl.String("dest", "", "コピー先(local.env の DEPLOY_DEST より優先)")
	fl.Parse(args)

	targets, err := selectApps(*only)
	if err != nil {
		return err
	}
	env, envPath := loadLocalEnv()

	// 先にコピー先を全部決めておく(ビルドしてから足りないと分かるのを避ける)
	dests := map[string]string{}
	for _, a := range targets {
		d := *dest
		if d == "" {
			d = env["DEPLOY_DEST_"+strings.ToUpper(strings.ReplaceAll(a.Name, "-", "_"))]
		}
		if d == "" {
			d = env["DEPLOY_DEST"]
		}
		if d == "" {
			where := "_cmd/local.env"
			if envPath != "" {
				where = envPath
			}
			return fmt.Errorf("コピー先がありません。%s に DEPLOY_DEST=<コピー先> を書くか、-dest で指定してください", where)
		}
		dests[a.Name] = d
	}

	v, err := currentVersion()
	if err != nil {
		return err
	}
	for _, a := range targets {
		// LOCAL=true は、Taskfile が対応していれば表示を「次の版+Local」にする(対応していなければ無視される)
		if err := run(a.Dir, "wails3", "build", "LOCAL=true"); err != nil {
			return err
		}
		if err := buildExtras(a, v, false); err != nil {
			return err
		}
	}
	for _, a := range targets {
		stopApp(a.Name)
		for _, e := range a.Extras {
			stopApp(e.Name)
		}
		d := dests[a.Name]
		fmt.Printf("copy: %s/bin -> %s\n", a.Dir, d)
		if err := copyDir(filepath.Join(a.Dir, "bin"), d); err != nil {
			return err
		}
	}
	return nil
}

// stopApp は起動中の exe を終わらせる(起動中の exe は上書きできないため)。動いていなくてもエラーにしない
func stopApp(name string) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("taskkill", "/F", "/IM", name+".exe")
	} else {
		cmd = exec.Command("pkill", "-x", name)
	}
	if cmd.Run() == nil {
		fmt.Println("stop:", name)
	}
}

// ---------------------------------------------------------------------------
// dist

func cmdDist(args []string) error {
	fl := flag.NewFlagSet("dist", flag.ExitOnError)
	fl.Parse(args)

	v, err := currentVersion()
	if err != nil {
		return err
	}
	if err := os.MkdirAll("dist", 0755); err != nil {
		return err
	}
	for _, a := range apps {
		mac := runtime.GOOS == "darwin"
		switch {
		case mac && a.MacTask != "":
			err = run(a.Dir, "wails3", "task", a.MacTask)
		case mac:
			err = run(a.Dir, "wails3", "package")
		default:
			err = run(a.Dir, "wails3", "build")
		}
		if err != nil {
			return err
		}
		universal := mac && a.MacUniversal
		if err := buildExtras(a, v, universal); err != nil {
			return err
		}

		arch := runtime.GOARCH
		if universal {
			arch = "universal"
		}
		name := repoName
		if len(apps) > 1 {
			name = a.Name
		}
		zipPath := filepath.Join("dist", fmt.Sprintf("%s-%s_%s_%s.zip", name, v, runtime.GOOS, arch))
		bin := filepath.Join(a.Dir, "bin")
		if mac {
			// .app は拡張属性・シンボリックリンク・署名を保つ必要があるので ditto で包む。
			// 入れるのは .app と Extras だけ(bin/ には .app に入れる前の素の exe も残っている)
			if err := zipMac(bin, a, zipPath); err != nil {
				return err
			}
		} else if err := zipDir(bin, zipPath); err != nil {
			return err
		}
		fmt.Println("dist:", zipPath)
	}
	return nil
}

func zipMac(bin string, a App, zipPath string) error {
	stage, err := os.MkdirTemp("", "dist-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	entries, err := os.ReadDir(bin)
	if err != nil {
		return err
	}
	extras := map[string]bool{}
	for _, e := range a.Extras {
		extras[e.Name] = true
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".app") || extras[e.Name()] {
			if err := run("", "ditto", filepath.Join(bin, e.Name()), filepath.Join(stage, e.Name())); err != nil {
				return err
			}
		}
	}
	return run("", "ditto", "-c", "-k", "--sequesterRsrc", stage, zipPath)
}

// zipDir は dir の中身を、親のフォルダを付けずに zip にする
func zipDir(dir, zipPath string) error {
	f, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		h, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		h.Name = filepath.ToSlash(rel)
		h.Method = zip.Deflate
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		src, err := os.Open(p)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(w, src)
		return err
	})
	if err != nil {
		zw.Close()
		return err
	}
	return zw.Close()
}

// buildExtras は Wails ではない exe を、アプリの bin/ に作る
func buildExtras(a App, v ver, universal bool) error {
	bin := filepath.Join(a.Dir, "bin")
	for _, e := range a.Extras {
		ldflags := "-s -w"
		if e.VersionVar != "" {
			ldflags += " -X " + e.VersionVar + "=" + v.String()
		}
		build := func(goarch, out string) error {
			cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", ldflags, "-o", out, e.Pkg)
			cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
			if goarch != "" {
				cmd.Env = append(cmd.Env, "GOARCH="+goarch)
			}
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			fmt.Println(">", strings.Join(cmd.Args, " "))
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("go build %s: %w", e.Pkg, err)
			}
			return nil
		}
		out := filepath.Join(bin, e.Name)
		if runtime.GOOS == "windows" {
			out += ".exe"
		}
		if !universal {
			if err := build("", out); err != nil {
				return err
			}
			continue
		}
		// universal: arm64 と amd64 を lipo でまとめる。まとめると署名が外れるので ad-hoc 署名を付け直す
		// (署名の無い arm64 の exe は起動できない)
		if err := build("arm64", out+"-arm64"); err != nil {
			return err
		}
		if err := build("amd64", out+"-amd64"); err != nil {
			return err
		}
		if err := run("", "lipo", "-create", "-output", out, out+"-arm64", out+"-amd64"); err != nil {
			return err
		}
		os.Remove(out + "-arm64")
		os.Remove(out + "-amd64")
		if err := run("", "codesign", "--force", "--sign", "-", out); err != nil {
			return err
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// audit

// cmdAudit は全アプリの frontend で npm audit fix をして、変わった package.json・package-lock.json だけをコミットする。
// 残りの引数は npm にそのまま渡す(例: audit --force)。npm audit fix は直せない脆弱性が残ると 0 以外で終わるが、止めずにコミットまで進む
func cmdAudit(args []string) error {
	fl := flag.NewFlagSet("audit", flag.ExitOnError)
	check := fl.Bool("check", false, "npm audit で見るだけ(何も変えない)")
	fl.Parse(args)

	var fronts, files []string
	for _, a := range apps {
		dir := filepath.Join(a.Dir, "frontend")
		if !fileExists(filepath.Join(dir, "package.json")) {
			continue
		}
		fronts = append(fronts, dir)
		for _, f := range []string{"package.json", "package-lock.json"} {
			if p := filepath.ToSlash(filepath.Join(dir, f)); fileExists(p) {
				files = append(files, p)
			}
		}
	}
	if len(fronts) == 0 {
		return errors.New("frontend/package.json のあるアプリがありません")
	}

	if *check {
		for _, dir := range fronts {
			// 脆弱性があると 0 以外で終わるので、エラーにしない
			if err := run(dir, "npm", append([]string{"audit"}, fl.Args()...)...); err != nil {
				fmt.Println("(脆弱性あり)")
			}
		}
		return nil
	}

	// 先に入っている変更(ビルドで書き換わった lock など)を audit のコミットに混ぜない
	if dirty := changedFiles(files); len(dirty) > 0 {
		return fmt.Errorf("package.json・package-lock.json に記録していない変更があります。先にコミットするか、git checkout -- <パス> で戻してください:\n  %s", strings.Join(dirty, "\n  "))
	}

	for _, dir := range fronts {
		if err := run(dir, "npm", append([]string{"audit", "fix"}, fl.Args()...)...); err != nil {
			fmt.Fprintf(os.Stderr, "warning: %s: 直せない脆弱性が残っています(npm audit で確かめてください)\n", dir)
		}
	}

	changed := changedFiles(files)
	if len(changed) == 0 {
		fmt.Println("audit: no changes")
		return nil
	}
	cmd := []string{"commit", "-m", "chore: npm audit fix"}
	if commitTrailer != "" {
		cmd = append(cmd, "-m", commitTrailer)
	}
	cmd = append(cmd, "--")
	cmd = append(cmd, changed...)
	return run("", "git", cmd...)
}

// ---------------------------------------------------------------------------
// ldflags(build/<OS>/Taskfile.yml が呼ぶ。exe の表示を「次の版+DEV」「次の版+Local」にする)

func cmdLdflags(args []string) error {
	fl := flag.NewFlagSet("ldflags", flag.ExitOnError)
	next := fl.Bool("next", false, "次の版を埋め込む")
	label := fl.String("label", "", "版の後ろに + で付ける印(DEV / Local)")
	commit := fl.Bool("commit", false, "ビルドしたコミットを埋め込む")
	fl.Parse(args)

	var flags []string
	if *next {
		v, err := currentVersion()
		if err != nil {
			return err
		}
		if v, err = nextVersion(v); err != nil {
			return err
		}
		flags = append(flags, "-X main.buildVersion="+v.String())
	}
	if *label != "" {
		flags = append(flags, "-X main.buildLabel="+*label)
	}
	if *commit {
		if out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output(); err == nil {
			id := strings.TrimSpace(string(out))
			if st, err := exec.Command("git", "status", "--porcelain", "--untracked-files=no").Output(); err == nil && len(strings.TrimSpace(string(st))) > 0 {
				id += "-dirty"
			}
			flags = append(flags, "-X main.buildCommit="+id)
		}
	}
	fmt.Print(strings.Join(flags, " "))
	return nil
}

// ---------------------------------------------------------------------------
// 版

type ver struct{ major, minor, patch int }

func (v ver) String() string { return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch) }
func (v ver) addPatch() ver  { return ver{v.major, v.minor, v.patch + 1} }
func (v ver) addMinor() ver  { return ver{v.major, v.minor + 1, 0} }
func (v ver) addMajor() ver  { return ver{v.major + 1, 0, 0} }

// less は v が o より古いか
func (v ver) less(o ver) bool {
	if v.major != o.major {
		return v.major < o.major
	}
	if v.minor != o.minor {
		return v.minor < o.minor
	}
	return v.patch < o.patch
}

func parseVer(s string) (ver, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return ver{}, fmt.Errorf("版は X.Y.Z で書いてください: %q", s)
	}
	var n [3]int
	for i, p := range parts {
		x, err := strconv.Atoi(p)
		if err != nil || x < 0 {
			return ver{}, fmt.Errorf("版は X.Y.Z で書いてください: %q", s)
		}
		n[i] = x
	}
	return ver{n[0], n[1], n[2]}, nil
}

func currentVersion() (ver, error) {
	b, err := os.ReadFile(versionFile)
	if err != nil {
		return ver{}, err
	}
	v, err := parseVer(string(b))
	if err != nil {
		return ver{}, fmt.Errorf("%s: %w", versionFile, err)
	}
	return v, nil
}

// nextVersion は v+今の版のタグがあれば(= 出した版)patch を上げた版、無ければ今の版を返す
func nextVersion(now ver) (ver, error) {
	exists, err := tagExists(now)
	if err != nil || !exists {
		return now, err
	}
	return now.addPatch(), nil
}

// raiseVersion は minor・major を上げた版。今の版をまだ出していなければ(タグ無し)最後に出した版から数え、
// もうそこまで上がっていれば今の版のまま(versionup minor をやり直しても 2 回上がらない)
func raiseVersion(now ver, up func(ver) ver) (ver, error) {
	exists, err := tagExists(now)
	if err != nil || exists {
		return up(now), err
	}
	released, err := releasedVersions()
	if err != nil {
		return ver{}, err
	}
	for _, r := range released {
		if !r.less(now) {
			continue
		}
		if to := up(r); now.less(to) {
			return to, nil
		}
		return now, nil
	}
	return up(now), nil
}

// releasedVersions は v+版のタグがある版(新しい順)
func releasedVersions() ([]ver, error) {
	out, err := exec.Command("git", "tag", "--list", "v*", "--sort=-v:refname").Output()
	if err != nil {
		return nil, fmt.Errorf("git tag --list: %w", err)
	}
	var vs []ver
	for _, t := range strings.Fields(string(out)) {
		if v, err := parseVer(t); err == nil {
			vs = append(vs, v)
		}
	}
	return vs, nil
}

func tagExists(v ver) (bool, error) {
	tag := "v" + v.String()
	out, err := exec.Command("git", "tag", "--list", tag).Output()
	if err != nil {
		return false, fmt.Errorf("git tag --list %s: %w", tag, err)
	}
	return strings.TrimSpace(string(out)) == tag, nil
}

// 値の部分だけを置き換え、インデント・行末コメント・改行コードは残す。
// 行頭を空白だけに限るので、config.yml のコメントアウトされた version: 行(ios の記入例)には当たらない
var (
	configRg = regexp.MustCompile(`^(\s*version:\s*")[0-9]+\.[0-9]+\.[0-9]+(".*)$`)
	packRg   = regexp.MustCompile(`^(\s*"version":\s*")[0-9]+\.[0-9]+\.[0-9]+(".*)$`)
)

// replaceVersion は最初に当たった 1 行だけを置き換える
func replaceVersion(path string, rg *regexp.Regexp, v ver) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.SplitAfter(string(data), "\n")
	for i, line := range lines {
		body := strings.TrimRight(line, "\r\n")
		if !rg.MatchString(body) {
			continue
		}
		lines[i] = rg.ReplaceAllString(body, "${1}"+v.String()+"${2}") + line[len(body):]
		return []byte(strings.Join(lines, "")), nil
	}
	return nil, fmt.Errorf("version の行がありません: %s", path)
}

// writeLockVersion は package-lock.json の版(先頭の "version" と packages[""] の "version")を書き換える
func writeLockVersion(path string, v ver) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.SplitAfter(string(data), "\n")
	top := regexp.MustCompile(`^(  "version":\s*")[^"]*(".*)$`)
	root := regexp.MustCompile(`^(      "version":\s*")[^"]*(".*)$`)
	doneTop, inRoot, doneRoot := false, false, false
	for i, line := range lines {
		body := strings.TrimRight(line, "\r\n")
		eol := line[len(body):]
		switch {
		case !doneTop && top.MatchString(body):
			lines[i] = top.ReplaceAllString(body, "${1}"+v.String()+"${2}") + eol
			doneTop = true
		case strings.TrimSpace(body) == `"": {`:
			inRoot = true
		case inRoot && !doneRoot && root.MatchString(body):
			lines[i] = root.ReplaceAllString(body, "${1}"+v.String()+"${2}") + eol
			doneRoot = true
		case inRoot && strings.HasPrefix(body, "    }"):
			inRoot = false
		}
	}
	if !doneTop || !doneRoot {
		return fmt.Errorf("version の行がありません: %s", path)
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "")), 0644)
}

// ---------------------------------------------------------------------------
// local.env

// loadLocalEnv は _cmd/local.env を読む。無ければメインのチェックアウト(worktree の元)のものを読む
func loadLocalEnv() (map[string]string, string) {
	env := map[string]string{}
	paths := []string{filepath.Join("_cmd", "local.env")}
	if out, err := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output(); err == nil {
		main := filepath.Dir(strings.TrimSpace(string(out)))
		paths = append(paths, filepath.Join(main, "_cmd", "local.env"))
	}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, val, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			env[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(val), `"'`)
		}
		return env, p
	}
	return env, ""
}

// ---------------------------------------------------------------------------
// 小物

func selectApps(only string) ([]App, error) {
	if only == "" {
		return apps, nil
	}
	var names []string
	for _, a := range apps {
		if a.Name == only {
			return []App{a}, nil
		}
		names = append(names, a.Name)
	}
	return nil, fmt.Errorf("-only %s: アプリがありません(%s)", only, strings.Join(names, " / "))
}

// run はコマンドを動かし、出力をそのまま流す。dir が空ならルートで動かす
func run(dir, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	fmt.Println(">", name, strings.Join(args, " "))
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// existingBuildInfoFiles は全アプリのビルド情報のファイルのうち、あるもの(ルートからのパス)
func existingBuildInfoFiles() []string {
	var files []string
	for _, a := range apps {
		for _, f := range buildInfoFiles {
			p := filepath.ToSlash(filepath.Join(a.Dir, f))
			if fileExists(p) {
				files = append(files, p)
			}
		}
	}
	return files
}

// changedFiles は files のうち、記録していない変更があるもの
func changedFiles(files []string) []string {
	if len(files) == 0 {
		return nil
	}
	out, err := exec.Command("git", append([]string{"diff", "--name-only", "HEAD", "--"}, files...)...).Output()
	if err != nil {
		return nil
	}
	var changed []string
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if l != "" {
			changed = append(changed, l)
		}
	}
	return changed
}

// dirtySet は dir の下で、記録していない変更のある追跡中のファイル(ルートからのパス)
func dirtySet(dir string) map[string]bool {
	set := map[string]bool{}
	out, err := exec.Command("git", "diff", "--name-only", "HEAD", "--", filepath.ToSlash(dir)).Output()
	if err != nil {
		return set
	}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if l != "" {
			set[l] = true
		}
	}
	return set
}

// copyDir は src の中身を dst へ上書きでコピーする
func copyDir(src, dst string) error {
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("%s がありません(ビルドが何も出していません)", src)
	}
	var files []string
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, p := range files {
		rel, _ := filepath.Rel(src, p)
		to := filepath.Join(dst, rel)
		if err := os.MkdirAll(filepath.Dir(to), 0755); err != nil {
			return err
		}
		if err := copyFile(p, to); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
