package browsersession

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	ProtocolVersion = 2
	MaxRequestBytes = 4096
	MaxResultBytes  = 64 << 10
	MaxCookieBytes  = 32 << 10
	RequestTimeout  = 240 * time.Second
)

var ErrFinished = errors.New("session already finished")

type ProtocolError struct{ Code string }

func (e *ProtocolError) Error() string { return "browser-session: " + e.Code }

type Request struct {
	Operation string
	Language  string
	Browser   string
	Profile   string
}

// ReadRequest 只接收一个有换行结尾的请求；合法 EOF 不表示取消。
func ReadRequest(parent context.Context, input io.ReadCloser) (Request, error) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = input.Close() })
	defer stop()
	if err := ctx.Err(); err != nil {
		return Request{}, inputError(err)
	}
	raw, err := io.ReadAll(io.LimitReader(input, MaxRequestBytes+1))
	if ctx.Err() != nil {
		return Request{}, inputError(ctx.Err())
	}
	if err != nil {
		return Request{}, &ProtocolError{Code: "inputClosed"}
	}
	invalid := func() (Request, error) { return Request{}, &ProtocolError{Code: "invalidRequest"} }
	if len(raw) > MaxRequestBytes || !utf8.Valid(raw) {
		return invalid()
	}
	newline := bytes.IndexByte(raw, '\n')
	if newline < 0 || len(bytes.TrimSpace(raw[newline+1:])) != 0 {
		return invalid()
	}
	dec := json.NewDecoder(bytes.NewReader(raw[:newline]))
	dec.UseNumber()
	token, err := dec.Token()
	if err != nil || token != json.Delim('{') {
		return invalid()
	}
	values := make(map[string]string, 5)
	for dec.More() {
		token, err = dec.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return invalid()
		}
		if _, exists := values[key]; exists {
			return invalid()
		}
		switch key {
		case "protocol":
			token, err := dec.Token()
			value, ok := token.(json.Number)
			if err != nil || !ok {
				return invalid()
			}
			values[key] = string(value)
		case "operation", "language", "browser", "profile":
			var value string
			if err := dec.Decode(&value); err != nil {
				return invalid()
			}
			values[key] = value
		default:
			return invalid()
		}
	}
	if _, err = dec.Token(); err != nil {
		return invalid()
	}
	if _, err = dec.Token(); err != io.EOF {
		return invalid()
	}
	if _, present := values["protocol"]; !present || !validLanguage(values["language"]) {
		return invalid()
	}
	if values["protocol"] != "2" {
		if values["protocol"] == "2.0" || values["protocol"] == "2e0" {
			return invalid()
		}
		return Request{}, &ProtocolError{Code: "unsupportedProtocol"}
	}
	_, hasBrowser := values["browser"]
	_, hasProfile := values["profile"]
	if hasBrowser != hasProfile || hasBrowser && (!knownBrowser(values["browser"]) || !validProfileID(values["profile"])) {
		return invalid()
	}
	switch values["operation"] {
	case "signIn":
		if len(values) != 3 && len(values) != 5 {
			return invalid()
		}
	case "importSelected":
		if !hasBrowser || len(values) != 5 {
			return invalid()
		}
	default:
		return invalid()
	}
	return Request{Operation: values["operation"], Language: values["language"], Browser: values["browser"], Profile: values["profile"]}, nil
}

func inputError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return &ProtocolError{Code: "timeout"}
	}
	return &ProtocolError{Code: "inputClosed"}
}

// Result 只能通过三个互斥构造函数创建，不接受任意诊断正文。
type Result struct {
	status   string
	cookie   string
	browser  string
	profile  string
	code     string
	language string
}

func Success(cookie, browser, profile string) (Result, error) {
	r := Result{status: "ok", cookie: cookie, browser: browser, profile: profile}
	if _, err := r.line(); err != nil {
		return Result{}, err
	}
	return r, nil
}
func Cancelled() Result { return Result{status: "cancelled"} }
func Failure(code, language string) Result {
	return Result{status: "error", code: code, language: language}
}
func (r Result) Status() string { return r.status }

func validProfileID(id string) bool {
	if len(id) != 64 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
func knownBrowser(browser string) bool {
	switch browser {
	case "chrome", "chromium", "edge", "brave", "arc", "vivaldi", "opera", "firefox", "safari":
		return true
	}
	return false
}

func (r Result) line() ([]byte, error) {
	invalid := &ProtocolError{Code: "invalidResult"}
	var value any
	switch r.status {
	case "ok":
		if r.cookie == "" || len(r.cookie) > MaxCookieBytes || !knownBrowser(r.browser) || !validProfileID(r.profile) {
			return nil, invalid
		}
		for i := range len(r.cookie) {
			if r.cookie[i] < 0x20 || r.cookie[i] > 0x7e {
				return nil, invalid
			}
		}
		value = struct {
			Protocol int    `json:"protocol"`
			Status   string `json:"status"`
			Cookie   string `json:"cookie"`
			Browser  string `json:"browser"`
			Profile  string `json:"profile"`
		}{ProtocolVersion, r.status, r.cookie, r.browser, r.profile}
	case "cancelled":
		value = struct {
			Protocol int    `json:"protocol"`
			Status   string `json:"status"`
		}{ProtocolVersion, r.status}
	case "error":
		message, ok := safeMessage(r.code, r.language)
		if !ok {
			return nil, invalid
		}
		value = struct {
			Protocol int    `json:"protocol"`
			Status   string `json:"status"`
			Code     string `json:"code"`
			Message  string `json:"message"`
		}{ProtocolVersion, r.status, r.code, message}
	default:
		return nil, invalid
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, invalid
	}
	if out.Len() > MaxResultBytes {
		return nil, invalid
	}
	return out.Bytes(), nil
}

func safeMessage(code, language string) (string, bool) {
	var en, zh string
	switch code {
	case "unsupportedProtocol":
		en, zh = "Unsupported protocol version.", "不支持的协议版本。"
	case "invalidRequest":
		en, zh = "Invalid helper request.", "辅助程序请求无效。"
	case "unsupportedPlatform":
		en, zh = "This platform is not supported.", "不支持当前平台。"
	case "noProfiles":
		en, zh = "No browser profiles were found.", "未找到可用浏览器配置。"
	case "profileUnavailable":
		en, zh = "The remembered browser profile is unavailable. Import a profile manually.", "记住的浏览器配置不可用，请手动选择并导入。"
	case "permissionDenied":
		en, zh = "System permission was not granted.", "未获系统权限，无法读取所选浏览器会话。"
	case "keyringUnavailable":
		en, zh = "The system keyring tool is unavailable.", "系统钥匙串读取工具不可用。"
	case "databaseUnreadable":
		en, zh = "The selected browser store cannot be read.", "无法读取所选浏览器存储。"
	case "unsupportedEncryption":
		en, zh = "The browser encryption is not supported.", "不支持当前浏览器的加密方式。"
	case "cookieUnavailable":
		en, zh = "No usable session could be obtained.", "未能取得可用会话。"
	case "ambiguousCookies":
		en, zh = "The selected session contains conflicting cookies.", "所选会话包含冲突的凭据。"
	case "timeout":
		en, zh = "The sign-in request timed out.", "本次登录请求已超时。"
	case "inputClosed":
		en, zh = "The request input was interrupted.", "请求输入已中断。"
	case "uiUnavailable":
		en, zh = "The browser selection window is unavailable.", "无法打开浏览器选择窗口。"
	case "internalError":
		en, zh = "The helper could not complete this request.", "辅助程序未能完成本次请求。"
	default:
		return "", false
	}
	if language == "zh-CN" {
		return zh, true
	}
	if language == "en" {
		return en, true
	}
	return "", false
}

type Session struct {
	ctx      context.Context
	cancel   context.CancelFunc
	mu       sync.Mutex
	finished bool
}

// NewSession 的起点由入口传入；不能在用户点击或导入时重置。
func NewSession(parent context.Context, started time.Time) *Session {
	ctx, cancel := context.WithDeadline(parent, started.Add(RequestTimeout))
	return &Session{ctx: ctx, cancel: cancel}
}
func (s *Session) Context() context.Context { return s.ctx }
func (s *Session) Close()                   { s.cancel() }
func (s *Session) Finish(output io.Writer, result Result) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finished {
		return 1, ErrFinished
	}
	if result.status == "ok" && s.ctx.Err() != nil {
		return 1, &ProtocolError{Code: "timeout"}
	}
	line, err := result.line()
	if err != nil {
		return 1, err
	}
	s.finished = true
	s.cancel()
	n, err := output.Write(line)
	if err != nil {
		return 1, &ProtocolError{Code: "outputClosed"}
	}
	if n != len(line) {
		return 1, &ProtocolError{Code: "outputClosed"}
	}
	if result.status == "error" {
		return 1, nil
	}
	return 0, nil
}

func validLanguage(language string) bool {
	return language == "en" || language == "zh-CN"
}
