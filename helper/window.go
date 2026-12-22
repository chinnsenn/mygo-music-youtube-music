package browsersession

import (
	"context"
	"errors"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type PickerActions struct {
	Open   func(Profile) error
	Import func(context.Context, Profile) (Result, error)
}

type pickerCompletion struct {
	generation uint64
	result     Result
	err        error
	opening    bool
}

type Picker struct {
	ctx          context.Context
	cancel       context.CancelFunc
	browsers     []Browser
	language     string
	actions      PickerActions
	browserID    string
	profileID    string
	browserOpen  bool
	detailsOpen  bool
	presentation *pickerPresentation
	busy         bool
	terminal     bool
	generation   uint64
	status       string
	results      chan Result
	completed    chan pickerCompletion
	work         sync.WaitGroup
	native       *mygo.Window
	offQuit      func()
}

// NewPicker 要求真实动作由调用者提供；没有未就绪读取器的 runtime 兜底。
func NewPicker(session *Session, browsers []Browser, language string, actions PickerActions) (*Picker, error) {
	if session == nil || !validLanguage(language) || actions.Open == nil || actions.Import == nil {
		return nil, errors.New("picker requires a session, language and explicit actions")
	}
	ids := map[string]bool{}
	for _, browser := range browsers {
		if !knownBrowser(browser.Installation.Browser) {
			return nil, errors.New("invalid browser selection")
		}
		for _, profile := range browser.Profiles {
			if !validProfileID(profile.ID) || ids[profile.ID] || profile.Browser != browser.Installation.Browser {
				return nil, errors.New("ambiguous profile selection")
			}
			ids[profile.ID] = true
		}
	}
	ctx, cancel := context.WithCancel(session.Context())
	p := &Picker{ctx: ctx, cancel: cancel, browsers: browsers, language: language, actions: actions, results: make(chan Result, 1), completed: make(chan pickerCompletion, 1)}
	if len(browsers) > 0 {
		p.browserID = pickerBrowserID(browsers[0])
	}
	return p, nil
}

// 预选只修改选择状态；不读取凭据、不启动浏览器，也不授予新的读取许可。
func (p *Picker) preselect(browserName, profileID string) {
	browser, profile := selectedSource(p.browsers, browserName, profileID)
	if profile == nil {
		p.status = p.text("The remembered profile is unavailable. Select a profile to import and remember.", "记住的配置不可用，请手动选择并导入新的配置。")
		return
	}
	p.browserID = pickerBrowserID(*browser)
	p.profileID = profile.ID
}

func pickerBrowserID(browser Browser) string {
	if len(browser.Profiles) > 0 {
		return browser.Profiles[0].InstallationID
	}
	return stableID(browser.Installation.Browser, browser.Installation.Root, browser.Installation.Executable)
}

func (p *Picker) Results() <-chan Result { return p.results }

// WaitForWork 在主线程事件循环结束后收尾；不能在进行中的原生 UI 回调中阻塞。
func (p *Picker) WaitForWork() { p.work.Wait() }

// Open 必须在 App.WhenReady 中调用；此模块不启动第二个 helper 或事件循环。
func (p *Picker) Open() *mygo.Window {
	p.native = mygo.NewWindow(mygo.WindowOptions{Title: p.text("Choose browser profile", "选择浏览器配置"), Width: 560, Height: 400, MinWidth: 320, MinHeight: 300, Content: ui.View(p.View)})
	p.native.OnClose(func(*mygo.CloseEvent) { p.finish(Cancelled()) })
	p.offQuit = mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { p.finish(Cancelled()) })
	p.native.OnClosed(func() {
		if p.offQuit != nil {
			p.offQuit()
			p.offQuit = nil
		}
	})
	window := p.native
	go func() { <-p.ctx.Done(); window.Update(func() { p.checkContext() }) }()
	return window
}

func (p *Picker) text(en, zh string) string {
	if p.language == "zh-CN" {
		return zh
	}
	return en
}

// View 的状态只由主线程或 headless tester 的帧修改，后台通过消息和 Window.Update 回传。
func (p *Picker) View(c *ui.Context) {
	p.checkContext()
	select {
	case completion := <-p.completed:
		p.apply(completion)
	default:
	}
	c.DisableAnimations()
	theme := c.Theme()
	if p.presentation == nil {
		p.presentation = newPickerPresentation(p.browsers)
	}
	ui.Column(c).Fill().Padding(theme.Space(5)).Gap(theme.Space(3)).Children(func() {
		ui.Text(c, p.text("Choose browser profile", "选择浏览器配置")).FontSize(theme.Rem(16.0 / 13)).FontWeight(600).Shrink(0)
		ui.Text(c, p.text("Import remembers this profile for automatic reads in future sessions. Cached email is not your YouTube Music identity.", "导入并记住配置，今后自动读取；缓存邮箱不是 YouTube Music 身份。")).FontSize(theme.Rem(12.0 / 13)).TextColor(theme.TextMuted).Shrink(0)
		if pickerSelect(c.Key("browser"), p.text("Browser", "浏览器"), &p.browserID, &p.browserOpen, p.presentation.browsers, p.busy || p.terminal || len(p.browsers) == 0) {
			p.profileID = ""
		}
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(theme.Space(3)).Children(func() {
				var selected *Browser
				for i := range p.browsers {
					if pickerBrowserID(p.browsers[i]) == p.browserID {
						selected = &p.browsers[i]
						break
					}
				}
				if selected == nil {
					ui.Text(c, p.text("No installed browser profiles were found.", "未找到已安装浏览器配置。"))
				} else if len(selected.Profiles) == 0 {
					switch selected.Note {
					case "installationUnreadable":
						ui.Text(c, p.text("Arc installation metadata could not be read.", "无法读取 Arc 安装元数据。"))
					case "installUnavailable":
						ui.Text(c, p.text("Browser installation is unavailable.", "浏览器安装不可用。"))
					case "metadataUnreadable":
						ui.Text(c, p.text("Browser profile metadata could not be read. Check system access or damaged metadata.", "无法读取浏览器配置元数据；请检查系统访问权限或损坏的元数据。"))
					default:
						ui.Text(c, p.text("No existing profile store was found.", "未找到已有配置存储。"))
					}
				} else {
					p.profileGrid(c)
				}
				profile, hasProfile := p.selectedProfile()
				if hasProfile {
					ui.Collapsible(c.Key("details"), p.text("Source details", "来源详情"), &p.detailsOpen, func() {
						ui.Text(c, p.text("Browser data directory", "浏览器数据目录")).TextColor(theme.TextMuted)
						if selected != nil {
							ui.Text(c, selected.Installation.Root).Selectable()
						}
						ui.Text(c, p.text("Profile directory", "配置目录")).TextColor(theme.TextMuted)
						ui.Text(c, profile.ProfileDir).Selectable()
					})
				}
			})
		})
		profile, hasProfile := p.selectedProfile()
		if hasProfile && !profile.CanLaunchSelectedProfile {
			ui.Text(c, p.text(profile.LaunchReason, "尚未验证该浏览器的指定配置启动方式；请手动打开对应配置。")).FontSize(theme.Rem(12.0 / 13)).TextColor(theme.TextMuted).Shrink(0)
		}
		if p.status != "" {
			ui.Text(c, p.status).Role(ui.RoleStatus).Shrink(0)
		}
		ui.Row(c).FillWidth().Gap(theme.Space(2)).Wrap().Shrink(0).Children(func() {
			if ui.ButtonBase(c.Key("open")).Label(p.text("Open in browser", "在浏览器中登录")).Disabled(p.busy || p.terminal || !hasProfile || !profile.CanLaunchSelectedProfile).Padding(theme.Space(1.5), theme.Space(1)).Children(func() {
				ui.Text(c, p.text("Open in browser", "在浏览器中登录")).TextColor(theme.TextMuted).SingleLine()
			}).Clicked() {
				p.start(profile, true)
			}
			ui.Spacer(c).Grow(1)
			if ui.Button(c.Key("cancel"), p.text("Cancel", "取消")).Disabled(p.terminal).Clicked() {
				p.finish(Cancelled())
			}
			if ui.PrimaryButton(c.Key("import"), p.text("Import and remember", "导入并记住")).Disabled(p.busy || p.terminal || !hasProfile || !profile.CanImport).Clicked() {
				p.start(profile, false)
			}
		})
	})
	if !p.browserOpen && c.Shortcut(0, ui.KeyEscape) {
		p.finish(Cancelled())
	}
}

type pickerOption struct{ id, label string }

func pickerSelect(c *ui.Context, label string, value *string, open *bool, options []pickerOption, disabled bool) bool {
	sel := ui.SelectBaseOpen(c, value, open)
	theme := c.Theme()
	shown := "—"
	for _, option := range options {
		if option.id == *value {
			shown = option.label
			break
		}
	}
	sel.Trigger.Label(label).Value(shown).Disabled(disabled).Padding(theme.Space(1.5), theme.Space(2.5)).Border(1, theme.Border).Radius(theme.Radius).FillWidth().Shrink(0).Children(func() {
		ui.Text(c, label+":").Shrink(0)
		ui.Text(c, shown).Grow(1).SingleLine().Tooltip(shown)
		ui.Text(c, "⌄").TextColor(theme.TextMuted).Shrink(0)
	})
	sel.Popup(func(panel ui.Element) {
		panel.Padding(theme.Space(1.5)).Background(theme.Background).Border(1, theme.Border).Radius(theme.Radius)
		ui.Scroll(c).MaxHeight(200).Children(func() {
			for _, option := range options {
				item := sel.Item(option.id).Padding(theme.Space(1.5), theme.Space(2.5))
				if item.Highlighted() {
					item.Background(theme.Accent).TextColor(theme.AccentText)
				}
				item.Children(func() { ui.Text(c, option.label) })
			}
		})
	})
	return sel.Trigger.Changed()
}

func (p *Picker) selectedProfile() (Profile, bool) {
	for _, browser := range p.browsers {
		if pickerBrowserID(browser) != p.browserID {
			continue
		}
		for _, profile := range browser.Profiles {
			if profile.ID == p.profileID {
				return profile, true
			}
		}
	}
	return Profile{}, false
}

func (p *Picker) start(profile Profile, opening bool) {
	if p.busy || p.terminal || p.ctx.Err() != nil {
		p.checkContext()
		return
	}
	p.busy = true
	p.generation++
	generation, window := p.generation, p.native
	p.status = p.text("Working…", "处理中…")
	p.work.Go(func() {
		completion := pickerCompletion{generation: generation, opening: opening}
		if opening {
			completion.err = p.actions.Open(profile)
		} else {
			completion.result, completion.err = p.actions.Import(p.ctx, profile)
		}
		p.completed <- completion
		if window != nil {
			window.Update(func() {
				select {
				case value := <-p.completed:
					p.apply(value)
				default:
				}
			})
		}
	})
}

func (p *Picker) apply(completion pickerCompletion) {
	if p.terminal || completion.generation != p.generation {
		return
	}
	p.checkContext()
	if p.terminal {
		return
	}
	p.busy = false
	if completion.opening {
		if completion.err != nil {
			p.status = p.text("The selected browser could not be opened. Open the profile manually, then import.", "无法打开所选浏览器；请手动打开对应配置，然后导入。")
		} else {
			p.status = p.text("Complete sign-in in the selected profile, then return to import.", "请在所选配置中完成登录，再回到此窗口导入。")
		}
		return
	}
	if completion.err != nil {
		code := "internalError"
		var fault *ProtocolError
		if errors.As(completion.err, &fault) {
			if _, ok := safeMessage(fault.Code, p.language); ok {
				code = fault.Code
			}
		}
		p.finish(Failure(code, p.language))
		return
	}
	if _, err := completion.result.line(); err != nil {
		p.finish(Failure("internalError", p.language))
		return
	}
	p.finish(completion.result)
}

func (p *Picker) checkContext() {
	if p.terminal || p.ctx.Err() == nil {
		return
	}
	if errors.Is(p.ctx.Err(), context.DeadlineExceeded) {
		p.finish(Failure("timeout", p.language))
	} else {
		p.finish(Failure("inputClosed", p.language))
	}
}

func (p *Picker) finish(result Result) {
	if p.terminal {
		return
	}
	p.terminal = true
	p.busy = false
	p.generation++
	p.cancel()
	p.results <- result
	if result.status == "error" {
		p.status, _ = safeMessage(result.code, p.language)
	}
	if p.native != nil {
		p.native.Close()
	}
}
