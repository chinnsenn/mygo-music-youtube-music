package browsersession

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestMain(m *testing.M) {
	if mode := os.Getenv("BROWSER_SESSION_PROTOCOL_FIXTURE"); mode != "" {
		root := os.Getenv("BROWSER_SESSION_PROTOCOL_ROOT")
		os.Exit(runProtocolFixture(mode, root))
	}
	if path := os.Getenv("BROWSER_SESSION_COOKIE_WRITER_DB"); path != "" {
		os.Exit(runCookieWriterFixture(path))
	}
	if mode := os.Getenv("BROWSER_SESSION_LAUNCH_LIFECYCLE"); mode != "" {
		os.Exit(runLaunchLifecycleFixture(mode))
	}
	if os.Getenv("BROWSER_SESSION_GUI_FIXTURE") == "1" {
		os.Exit(runPickerGUIFixture())
	}
	os.Exit(m.Run())
}

// runPickerGUIFixture 仅在显式测试进程中提供合成会话；不属于发布运行时。
func runPickerGUIFixture() int {
	session := NewSession(context.Background(), time.Now())
	defer session.Close()
	var input io.ReadCloser = os.Stdin
	// go test不转发调用方stdin；此输入适配只存在于合成GUI测试分支。
	if raw := os.Getenv("BROWSER_SESSION_GUI_REQUEST"); raw != "" {
		input = io.NopCloser(strings.NewReader(raw + "\n"))
	}
	request, err := ReadRequest(session.Context(), input)
	if err != nil {
		exit, _ := session.Finish(os.Stdout, Failure("invalidRequest", "en"))
		return exit
	}
	root, err := os.MkdirTemp("", "browser-session-grid-fixture-")
	if err != nil {
		exit, _ := session.Finish(os.Stdout, Failure("internalError", request.Language))
		return exit
	}
	defer os.RemoveAll(root)
	avatar := filepath.Join(root, "one", "default", "Google Profile Picture.png")
	if err := os.MkdirAll(filepath.Dir(avatar), 0700); err != nil {
		return 1
	}
	file, err := os.Create(avatar)
	if err != nil {
		return 1
	}
	picture := image.NewRGBA(image.Rect(0, 0, 48, 48))
	for y := range 48 {
		for x := range 48 {
			ink := color.RGBA{R: 210, G: 60, B: 90, A: 255}
			if x >= 16 && x < 32 || y >= 16 && y < 32 {
				ink = color.RGBA{R: 255, G: 230, B: 235, A: 255}
			}
			picture.SetRGBA(x, y, ink)
		}
	}
	if err := png.Encode(file, picture); err != nil {
		file.Close()
		return 1
	}
	if err := file.Close(); err != nil {
		return 1
	}
	profiles := []Profile{
		{ID: strings.Repeat("a", 64), InstallationID: strings.Repeat("1", 64), Browser: "chrome", Name: "合成配置", UserDataDir: root, ProfileDir: filepath.Join(root, "one", "default"), Email: "personal@example.invalid", AvatarPath: avatar, CanImport: true, LaunchReason: "Synthetic fixture: no user browser will be opened."},
		{ID: strings.Repeat("b", 64), InstallationID: strings.Repeat("1", 64), Browser: "chrome", Name: "合成配置", UserDataDir: root, ProfileDir: filepath.Join(root, "two", "default"), Email: "long.synthetic.profile.address.for.native.grid@example.invalid", CanImport: true, LaunchReason: "Synthetic fixture: no user browser will be opened."},
		{ID: strings.Repeat("c", 64), InstallationID: strings.Repeat("1", 64), Browser: "chrome", Name: "未缓存资料", ProfileDir: filepath.Join(root, "Profile 2"), CanImport: true},
		{ID: strings.Repeat("d", 64), InstallationID: strings.Repeat("1", 64), Browser: "chrome", Name: "合成工作", ProfileDir: filepath.Join(root, "Profile 3"), Email: "work@example.invalid", CanImport: true},
		{ID: strings.Repeat("e", 64), InstallationID: strings.Repeat("1", 64), Browser: "chrome", Name: "合成长列表", ProfileDir: filepath.Join(root, "Profile 4"), CanImport: true},
		{ID: strings.Repeat("f", 64), InstallationID: strings.Repeat("1", 64), Browser: "chrome", Name: "合成末项", ProfileDir: filepath.Join(root, "Profile 5"), CanImport: true},
	}
	imports, opens := 0, 0
	picker, err := NewPicker(session, []Browser{{Installation: Installation{Browser: "chrome", Name: "Synthetic Chrome", Root: root}, Profiles: profiles}}, request.Language, PickerActions{
		Open: func(Profile) error {
			opens++
			return &ProtocolError{Code: "unsupportedPlatform"}
		},
		Import: func(ctx context.Context, p Profile) (Result, error) {
			imports++
			if os.Getenv("BROWSER_SESSION_GUI_BUSY") == "1" {
				<-ctx.Done()
				return Success("SID=synthetic; SAPISID=synthetic", p.Browser, p.ID)
			}
			if ctx.Err() != nil {
				return Failure("timeout", request.Language), nil
			}
			return Success("SID=synthetic; SAPISID=synthetic", p.Browser, p.ID)
		},
	})
	if err != nil {
		exit, _ := session.Finish(os.Stdout, Failure("internalError", request.Language))
		return exit
	}
	if request.Browser != "" {
		picker.preselect(request.Browser, request.Profile)
	}
	mygo.App.SetName("browser-session-fixture")
	switch os.Getenv("BROWSER_SESSION_GUI_THEME") {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	}
	mygo.App.WhenReady(func() {
		picker.Open()
		_, _ = fmt.Fprintf(os.Stderr, "rememberedNativeReady pid=%d\n", os.Getpid())
	})
	if err := mygo.App.Run(); err != nil {
		exit, _ := session.Finish(os.Stdout, Failure("uiUnavailable", request.Language))
		return exit
	}
	picker.WaitForWork()
	select {
	case result := <-picker.Results():
		_, _ = fmt.Fprintf(os.Stderr, "rememberedNativeDone imports=%d opens=%d\n", imports, opens)
		exit, _ := session.Finish(os.Stdout, result)
		return exit
	default:
		exit, _ := session.Finish(os.Stdout, Failure("internalError", request.Language))
		return exit
	}
}
