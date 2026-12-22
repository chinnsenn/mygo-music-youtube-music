package browsersession

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestProtocolRejectsQuotedVersion(t *testing.T) {
	_, err := ReadRequest(context.Background(), io.NopCloser(strings.NewReader("{\"protocol\":\"2\",\"operation\":\"signIn\",\"language\":\"en\"}\n")))
	if err == nil {
		t.Fatal("quoted version accepted instead of integer")
	}
}

func TestProtocolEscapingCannotExceedResultLimit(t *testing.T) {
	if _, err := Success(strings.Repeat("\"", MaxCookieBytes), "chrome", strings.Repeat("a", 64)); err == nil {
		t.Fatal("escaped result exceeds 64KiB")
	}
	if _, err := Success(strings.Repeat("a", MaxCookieBytes), "chrome", strings.Repeat("a", 64)); err != nil {
		t.Fatalf("32KiB boundary rejected: %v", err)
	}
}
