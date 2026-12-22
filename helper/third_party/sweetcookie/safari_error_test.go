//go:build darwin && !ios

package sweetcookie

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestSafariMissingSourceDoesNotInventPermissionDenial(t *testing.T) {
	_, err := readSafari(context.Background(), filepath.Join(t.TempDir(), "missing.binarycookies"))
	var fault *Error
	if !errors.As(err, &fault) || fault.Code != "databaseUnreadable" {
		t.Fatalf("missing source error: %v", err)
	}
}
