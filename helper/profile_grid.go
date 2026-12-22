package browsersession

import (
	"bytes"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

const (
	profileAvatarBytes     = 2 << 20
	profileAvatarDimension = 1024
)

type profileCard struct {
	profile                 Profile
	label                   string
	source                  string
	email, tooltip, initial string
	avatar                  *ui.Bitmap
	avatarLoaded            bool
}

type pickerPresentation struct {
	browsers []pickerOption
	cards    map[string][]profileCard
}

func newPickerPresentation(browsers []Browser) *pickerPresentation {
	view := &pickerPresentation{cards: make(map[string][]profileCard, len(browsers))}
	roots := make([]string, len(browsers))
	for i, browser := range browsers {
		roots[i] = browser.Installation.Root
	}
	rootLabels := uniqueSourceLabels(roots)
	for i, browser := range browsers {
		id := pickerBrowserID(browser)
		name := browser.Installation.Name
		if name == "" {
			name = browserNames[browser.Installation.Browser]
		}
		label := name
		for j, other := range browsers {
			otherName := other.Installation.Name
			if otherName == "" {
				otherName = browserNames[other.Installation.Browser]
			}
			if j != i && otherName == name {
				label += " — " + rootLabels[i]
				break
			}
		}
		view.browsers = append(view.browsers, pickerOption{id: id, label: label})
		paths := make([]string, len(browser.Profiles))
		for j, profile := range browser.Profiles {
			paths[j] = profile.ProfileDir
		}
		sources := uniqueSourceLabels(paths)
		cards := make([]profileCard, len(browser.Profiles))
		for j, profile := range browser.Profiles {
			cards[j] = profileCard{profile: profile, label: profile.Name + " — " + profile.ProfileDir, source: sources[j]}
		}
		view.cards[id] = cards
	}
	return view
}

// uniqueSourceLabels 保留最短且唯一的真实路径后缀；完整 canonical 字段不变。
func uniqueSourceLabels(paths []string) []string {
	labels := make([]string, len(paths))
	slashPaths := make([]string, len(paths))
	counts := make(map[string]int)
	for i, path := range paths {
		slash := filepath.ToSlash(path)
		slashPaths[i] = slash
		for end := len(slash); ; {
			start := strings.LastIndexByte(slash[:end], '/')
			counts[slash[start+1:]]++
			if start < 0 {
				break
			}
			end = start
		}
	}
	for i, slash := range slashPaths {
		labels[i] = paths[i]
		for end := len(slash); ; {
			start := strings.LastIndexByte(slash[:end], '/')
			suffix := slash[start+1:]
			if suffix != "" && counts[suffix] == 1 {
				labels[i] = suffix
				break
			}
			if start < 0 {
				break
			}
			end = start
		}
	}
	return labels
}

// loadProfileAvatar 在打开时重新约束 UserDataDir/ProfileDir；缓存 PNG 失败回退非照片头像。
func loadProfileAvatar(profile Profile) *ui.Bitmap {
	path := profile.AvatarPath
	if path == "" || !filepath.IsAbs(path) || !filepath.IsAbs(profile.UserDataDir) || !filepath.IsAbs(profile.ProfileDir) {
		return nil
	}
	dataRoot, err := os.OpenRoot(profile.UserDataDir)
	if err != nil {
		return nil
	}
	defer dataRoot.Close()
	relativeProfile, err := filepath.Rel(profile.UserDataDir, profile.ProfileDir)
	if err != nil {
		return nil
	}
	profileRoot, err := dataRoot.OpenRoot(relativeProfile)
	if err != nil {
		return nil
	}
	defer profileRoot.Close()
	relativeAvatar, err := filepath.Rel(profile.ProfileDir, path)
	if err != nil {
		return nil
	}
	file, err := profileRoot.Open(relativeAvatar)
	if err != nil {
		return nil
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > profileAvatarBytes {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(file, profileAvatarBytes+1))
	if err != nil || len(data) > profileAvatarBytes {
		return nil
	}
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > profileAvatarDimension || config.Height > profileAvatarDimension {
		return nil
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil
	}
	return bitmap
}

func (p *Picker) profileGrid(c *ui.Context) {
	theme := c.Theme()
	width, _ := c.Size()
	columns := 2
	if width-theme.Space(10) < 2*theme.Rem(18)+theme.Space(3) {
		columns = 1
	}
	ui.RadioGroup(c.Key("profile"), func() {
		for i := range p.presentation.cards[p.browserID] {
			card := &p.presentation.cards[p.browserID][i]
			if !card.avatarLoaded {
				card.email = card.profile.Email
				if card.email == "" {
					card.email = p.text("Email not provided", "未提供邮箱")
				}
				card.tooltip = card.profile.Name + "\n" + card.email + "\n" + card.profile.ProfileDir
				initial, _ := utf8.DecodeRuneInString(card.profile.Name)
				if initial == utf8.RuneError || initial == 0 {
					initial = '?'
				}
				card.initial = string(unicode.ToUpper(initial))
				card.avatar = loadProfileAvatar(card.profile)
				card.avatarLoaded = true
			}
			profile := card.profile
			choice := ui.RadioBase(c.Key(profile.ID), &p.profileID, profile.ID).
				Label(card.label).Description(card.email).Tooltip(card.tooltip).
				Disabled(p.busy || p.terminal).DimDisabled(false).
				Column().AlignItems(ui.Stretch).Gap(theme.Space(1.5)).Padding(theme.Space(3)).
				Radius(theme.Radius).Background(theme.Surface).Border(1, theme.Border)
			if profile.ID == p.profileID {
				choice.Border(2, theme.Accent)
			}
			choice.Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(theme.Space(2)).Children(func() {
					ui.Box(c).Size(48, 48).Radius(24).Clip().Shrink(0).Background(theme.Background).Center().Children(func() {
						if card.avatar != nil {
							ui.Image(c, card.avatar).Size(48, 48).Fit(ui.Cover).Role(ui.RoleImage).Label(p.text("Cached profile avatar", "配置缓存头像"))
						} else {
							ui.Text(c, card.initial).FontSize(theme.Rem(20.0 / 13)).TextColor(theme.TextMuted).Role(ui.RoleImage).Label(p.text("Generic profile avatar", "通用配置头像"))
						}
					})
					ui.Column(c).Grow(1).Gap(theme.Space(1)).Children(func() {
						ui.Text(c, profile.Name).FontSize(theme.Rem(14.0 / 13)).FontWeight(600).SingleLine()
						ui.Text(c, card.email).FontSize(theme.Rem(12.0 / 13)).TextColor(theme.TextMuted).SingleLine()
					})
					mark := ui.Box(c).Size(theme.Rem(1), theme.Rem(1)).Radius(theme.Rem(0.5)).Border(1, theme.Border).Shrink(0).Center()
					if profile.ID == p.profileID {
						mark.Border(1, theme.Accent).Children(func() {
							ui.Box(c).Size(theme.Rem(0.5), theme.Rem(0.5)).Radius(theme.Rem(0.25)).Background(theme.Accent)
						})
					}
				})
				ui.Text(c, card.source).FontSize(theme.Rem(12.0 / 13)).TextColor(theme.TextMuted)
			})
		}
	}).Grid().Columns(columns).Gap(theme.Space(3)).FillWidth().Label(p.text("Profiles", "配置"))
}
