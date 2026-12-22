package browsersession

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestSelectedRequestRejectsUnsafeSelectors(t *testing.T) {
	profile := strings.Repeat("a", 64)
	for _, tc := range []struct {
		name, raw, code string
	}{
		{"old_protocol", `{"protocol":1,"operation":"signIn","language":"en"}`, "unsupportedProtocol"},
		{"quoted_protocol", `{"protocol":"2","operation":"signIn","language":"en"}`, "invalidRequest"},
		{"decimal_protocol", `{"protocol":2.0,"operation":"signIn","language":"en"}`, "invalidRequest"},
		{"exponent_protocol", `{"protocol":2e0,"operation":"signIn","language":"en"}`, "invalidRequest"},
		{"unknown_protocol", `{"protocol":999,"operation":"signIn","language":"en"}`, "unsupportedProtocol"},
		{"missing_source", `{"protocol":2,"operation":"importSelected","language":"en"}`, "invalidRequest"},
		{"missing_profile", `{"protocol":2,"operation":"signIn","language":"en","browser":"chrome"}`, "invalidRequest"},
		{"missing_browser", `{"protocol":2,"operation":"importSelected","language":"en","profile":"` + profile + `"}`, "invalidRequest"},
		{"unknown_browser", `{"protocol":2,"operation":"importSelected","language":"en","browser":"other","profile":"` + profile + `"}`, "invalidRequest"},
		{"path_injection", `{"protocol":2,"operation":"importSelected","language":"en","browser":"chrome","profile":"` + profile + `","path":"/forbidden/source"}`, "invalidRequest"},
		{"duplicate_source", `{"protocol":2,"operation":"importSelected","language":"en","browser":"chrome","browser":"firefox","profile":"` + profile + `"}`, "invalidRequest"},
		{"escaped_duplicate", `{"protocol":2,"operation":"importSelected","language":"en","browser":"chrome","profile":"` + profile + `","pro\u0066ile":"` + profile + `"}`, "invalidRequest"},
		{"null_profile", `{"protocol":2,"operation":"importSelected","language":"en","browser":"chrome","profile":null}`, "invalidRequest"},
		{"numeric_profile", `{"protocol":2,"operation":"importSelected","language":"en","browser":"chrome","profile":42}`, "invalidRequest"},
		{"uppercase_profile", `{"protocol":2,"operation":"importSelected","language":"en","browser":"chrome","profile":"` + strings.Repeat("A", 64) + `"}`, "invalidRequest"},
		{"unknown_operation", `{"protocol":2,"operation":"refreshAll","language":"en","browser":"chrome","profile":"` + profile + `"}`, "invalidRequest"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ReadRequest(context.Background(), io.NopCloser(strings.NewReader(tc.raw+"\n")))
			var fault *ProtocolError
			if !errors.As(err, &fault) || fault.Code != tc.code || strings.Contains(err.Error(), "/forbidden") {
				t.Fatalf("unsafe request classification: got=%v want=%s", err, tc.code)
			}
		})
	}
}
