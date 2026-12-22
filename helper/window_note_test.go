package browsersession

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestWindowDistinguishesUnreadableMetadataFromNoProfiles(t *testing.T) {
	for _, language := range []string{"en", "zh-CN"} {
		for _, unreadable := range []bool{true, false} {
			name := language + "/noProfiles"
			if unreadable {
				name = language + "/metadataUnreadable"
			}
			t.Run(name, func(t *testing.T) {
				home := t.TempDir()
				executable := fixtureFile(t, filepath.Join(home, "synthetic-firefox"), "synthetic installation")
				root := filepath.Join(home, "Library", "Application Support", "Firefox")
				metadata := "[Profile0]\nName=Empty\nIsRelative=1\nPath=Profiles/missing\n"
				if unreadable {
					metadata = "[broken\nsecret metadata must not be displayed"
				}
				fixtureFile(t, filepath.Join(root, "profiles.ini"), metadata)
				browsers, err := DiscoverBrowsers(DiscoveryConfig{Platform: "darwin", Home: home, Executables: map[string]string{"firefox": executable}})
				if err != nil || len(browsers) != 1 || len(browsers[0].Profiles) != 0 {
					t.Fatalf("metadata fixture: %+v %v", browsers, err)
				}
				session := NewSession(context.Background(), time.Now())
				defer session.Close()
				picker, err := NewPicker(session, browsers, language, PickerActions{
					Open: func(Profile) error { t.Fatal("empty profile opened browser"); return nil },
					Import: func(context.Context, Profile) (Result, error) {
						t.Fatal("empty profile imported session")
						return Result{}, nil
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				tester := ui.NewTester(picker.View, 560, 440)
				missing, failed := "No existing profile store was found.", "Browser profile metadata could not be read. Check system access or damaged metadata."
				if language == "zh-CN" {
					missing, failed = "未找到已有配置存储。", "无法读取浏览器配置元数据；请检查系统访问权限或损坏的元数据。"
				}
				want, unwanted := missing, failed
				if unreadable {
					want, unwanted = failed, missing
				}
				if !tester.HasText(want) || tester.HasText(unwanted) {
					t.Fatalf("wrong user-facing distinction: %q", tester.Texts())
				}
				texts := strings.Join(tester.Texts(), " ")
				if strings.Contains(texts, "secret metadata") {
					t.Fatal("raw metadata diagnostic leaked")
				}
				if button, ok := tester.AccessByRole(ui.RoleButton, picker.text("Import and remember", "导入并记住")); !ok || !button.Disabled {
					t.Fatal("empty profile import enabled")
				}
			})
		}
	}
}
