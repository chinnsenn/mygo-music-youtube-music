package browsersession

import (
	"context"
	"errors"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// Run 是生产单次请求入口；不接受环境中的测试角色、路径或模拟账号。
func Run(input io.ReadCloser, output io.Writer) int {
	return runRequest(context.Background(), time.Now(), input, output, func() ([]Browser, error) {
		config, err := SystemDiscoveryConfig()
		if err != nil {
			return nil, err
		}
		return DiscoverBrowsers(config)
	}, showPicker)
}

func runRequest(parent context.Context, started time.Time, input io.ReadCloser, output io.Writer, discover func() ([]Browser, error), present func(*Picker) error) (exit int) {
	session := NewSession(parent, started)
	defer session.Close()
	language := "en"
	finish := func(result Result) int {
		code, err := session.Finish(output, result)
		if err != nil && !errors.Is(err, ErrFinished) {
			var fault *ProtocolError
			if errors.As(err, &fault) && fault.Code == "timeout" {
				code, _ = session.Finish(output, Failure("timeout", language))
			}
		}
		return code
	}
	defer func() {
		if recover() != nil {
			exit = finish(Failure("internalError", language))
		}
	}()
	clearRuntimeOverrides()
	request, err := ReadRequest(session.Context(), input)
	if err != nil {
		return finish(Failure(safeErrorCode(err), language))
	}
	language = request.Language
	browsers, err := discover()
	if err != nil {
		return finish(Failure(safeErrorCode(err), language))
	}
	if err := session.Context().Err(); err != nil {
		return finish(Failure(safeErrorCode(err), language))
	}
	if request.Operation == "importSelected" {
		_, profile := selectedSource(browsers, request.Browser, request.Profile)
		if profile == nil {
			return finish(Failure("profileUnavailable", language))
		}
		result, err := ImportSession(session.Context(), *profile)
		if err != nil {
			return finish(Failure(safeErrorCode(err), language))
		}
		return finish(result)
	}
	picker, err := NewPicker(session, browsers, language, PickerActions{Open: LaunchProfile, Import: ImportSession})
	if err != nil {
		return finish(Failure("internalError", language))
	}
	if request.Browser != "" {
		picker.preselect(request.Browser, request.Profile)
	}
	err = present(picker)
	picker.cancel()
	picker.WaitForWork()
	if err != nil {
		return finish(Failure("uiUnavailable", language))
	}
	select {
	case result := <-picker.Results():
		return finish(result)
	default:
		return finish(Failure("internalError", language))
	}
}

// 只匹配已发现的同品牌不透明ID；失踪或重复都不改读其他配置。
func selectedSource(browsers []Browser, browserName, profileID string) (*Browser, *Profile) {
	var selectedBrowser *Browser
	var selectedProfile *Profile
	for i := range browsers {
		browser := &browsers[i]
		if browser.Installation.Browser != browserName {
			continue
		}
		for j := range browser.Profiles {
			profile := &browser.Profiles[j]
			if profile.Browser != browserName || profile.ID != profileID {
				continue
			}
			if selectedProfile != nil {
				return nil, nil
			}
			selectedBrowser, selectedProfile = browser, profile
		}
	}
	return selectedBrowser, selectedProfile
}

func safeErrorCode(err error) string {
	var fault *ProtocolError
	if errors.As(err, &fault) {
		if _, ok := safeMessage(fault.Code, "en"); ok {
			return fault.Code
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	if errors.Is(err, context.Canceled) {
		return "inputClosed"
	}
	return "internalError"
}

func clearRuntimeOverrides() {
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "GOOKIE_") || strings.HasPrefix(key, "BROWSER_SESSION_") || key == "MYGO_GENERATE" || key == "MYGO_INSPECTOR" {
			_ = os.Unsetenv(key)
		}
	}
}

type safeNativeDiagnostic struct{}

func (safeNativeDiagnostic) Write(raw []byte) (int, error) {
	_, err := io.WriteString(os.Stderr, "browser-session: nativeDiagnostic\n")
	return len(raw), err
}
func showPicker(picker *Picker) error {
	log.SetOutput(safeNativeDiagnostic{})
	mygo.App.SetName("browser-session")
	mygo.App.WhenReady(func() { picker.Open() })
	return mygo.App.Run()
}
