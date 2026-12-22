package browsersession

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestProtocolRequestBoundary(t *testing.T) {
	valid := `{"protocol":2,"operation":"signIn","language":"zh-CN"}` + "\n"
	request, err := ReadRequest(context.Background(), io.NopCloser(strings.NewReader(valid)))
	if err != nil || request.Language != "zh-CN" {
		t.Fatalf("valid request: %+v, %v", request, err)
	}
	for _, raw := range []string{
		`{"protocol":1,"operation":"signIn","language":"en"}` + "\n",
		`{"protocol":2,"protocol":2,"operation":"signIn","language":"en"}` + "\n",
		`{"protocol":2,"operation":"signIn","language":"en","url":"https://evil.invalid"}` + "\n",
		`{"protocol":2.0,"operation":"signIn","language":"en"}` + "\n",
		`{"protocol":2,"operation":"signIn","language":"en"}`,
		valid + valid, valid + "x", strings.Repeat(" ", 4097), "\xff\n",
	} {
		if _, err := ReadRequest(context.Background(), io.NopCloser(strings.NewReader(raw))); err == nil {
			t.Fatalf("accepted invalid request %q", raw)
		}
	}
	padded := valid + strings.Repeat(" ", 4096-len(valid))
	if _, err := ReadRequest(context.Background(), io.NopCloser(strings.NewReader(padded))); err != nil {
		t.Fatalf("4096-byte request: %v", err)
	}
}

func TestProtocolInputCancellation(t *testing.T) {
	reader, writer := io.Pipe()
	defer writer.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := ReadRequest(ctx, reader)
	var fault *ProtocolError
	if !errors.As(err, &fault) || fault.Code != "inputClosed" {
		t.Fatalf("cancelled pipe: %v", err)
	}
}

func TestProtocolSingleResultAndSecretBoundary(t *testing.T) {
	cookie := "SID=synthetic; SAPISID=synthetic"
	result, err := Success(cookie, "firefox", strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	session := NewSession(context.Background(), time.Now())
	defer session.Close()
	var output bytes.Buffer
	if exit, err := session.Finish(&output, result); err != nil || exit != 0 {
		t.Fatalf("finish: %d %v", exit, err)
	}
	if _, err := session.Finish(&output, Cancelled()); !errors.Is(err, ErrFinished) {
		t.Fatalf("second result: %v", err)
	}
	if strings.Count(output.String(), "\n") != 1 || !strings.Contains(output.String(), `"cookie":"`+cookie+`"`) {
		t.Fatal("result framing or cookie altered")
	}
	for _, cookie := range []string{"", "SID=a\r\nAuthorization: secret", strings.Repeat("a", 32769)} {
		if _, err := Success(cookie, "chrome", strings.Repeat("b", 64)); err == nil || strings.Contains(err.Error(), cookie) && cookie != "" {
			t.Fatal("invalid cookie accepted or echoed")
		}
	}
	for _, result := range []Result{Cancelled(), Failure("permissionDenied", "zh-CN")} {
		s := NewSession(context.Background(), time.Now())
		var b bytes.Buffer
		_, err := s.Finish(&b, result)
		s.Close()
		if err != nil || strings.Contains(b.String(), "cookie") || strings.Contains(b.String(), "profile") {
			t.Fatal("exclusive result leaked success fields")
		}
	}
}

func TestProtocolConcurrentTerminalAndDeadline(t *testing.T) {
	s := NewSession(context.Background(), time.Now())
	defer s.Close()
	var b bytes.Buffer
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { _, _ = s.Finish(&b, Cancelled()) })
	}
	wg.Wait()
	if b.String() != "{\"protocol\":2,\"status\":\"cancelled\"}\n" {
		t.Fatalf("multiple terminal writes: %q", b.String())
	}
	expired := NewSession(context.Background(), time.Now().Add(-241*time.Second))
	defer expired.Close()
	result, _ := Success("SID=synthetic", "firefox", strings.Repeat("a", 64))
	if _, err := expired.Finish(io.Discard, result); err == nil {
		t.Fatal("late success accepted")
	}
	deadline, _ := s.Context().Deadline()
	if remaining := time.Until(deadline); remaining <= 238*time.Second || remaining > 240*time.Second {
		t.Fatalf("deadline reset or wrong: %v", remaining)
	}
}
