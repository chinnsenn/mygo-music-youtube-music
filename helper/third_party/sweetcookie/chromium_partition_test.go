//go:build darwin && !ios

package sweetcookie

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"testing"
	"time"
)

func TestChromiumPartitionSigningMetadata(t *testing.T) {
	// Chromium Serialize(nullopt) writes (empty site, true); FromStorage ignores
	// the ancestor bit for an empty site. Pin the producer/consumer contract:
	// https://chromium.googlesource.com/chromium/src/+/5cb0fce6746acfc926045c45b23d811d479c49b9/net/cookies/cookie_partition_key.cc?format=HTML#114
	for _, name := range []string{"SAPISID", "__Secure-3PAPISID"} {
		for _, cross := range []int{0, 1} {
			t.Run(fmt.Sprintf("%s/cross%d", name, cross), func(t *testing.T) {
				path, db := chromiumFixtureDB(t)
				future := int64(11644473600000000) + time.Now().Add(time.Hour).UnixMicro()
				if _, err := db.Exec(`INSERT INTO cookies VALUES(?,?, '/',?,1,1,'',?,'',?)`, name, ".youtube.com", future, encryptedFixture(".youtube.com", "synthetic-signing"), cross); err != nil {
					t.Fatal(err)
				}
				// Both partition ancestor values remain excluded before value Scan
				// (NULL would fail) or decrypt (the prefix is unsupported).
				for _, partitionCross := range []int{0, 1} {
					if _, err := db.Exec(`INSERT INTO cookies VALUES(?,?, '/',?,1,1,NULL,?,'https://youtube.com',?)`, name, ".youtube.com", future, []byte("v20-not-readable"), partitionCross); err != nil {
						t.Fatal(err)
					}
				}
				old := execCommandContext
				t.Cleanup(func() { execCommandContext = old })
				calls := 0
				execCommandContext = func(ctx context.Context, executable string, args ...string) *exec.Cmd {
					calls++
					wantArgs := []string{"find-generic-password", "-w", "-a", "Chrome", "-s", "Chrome Safe Storage"}
					if executable != "/usr/bin/security" || !reflect.DeepEqual(args, wantArgs) {
						t.Fatalf("unexpected synthetic secret request: %q %q", executable, args)
					}
					command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSyntheticSecretTool$")
					command.Env = append(os.Environ(), "SWEETCOOKIE_SECRET_FIXTURE=1", "GORACE=atexit_sleep_ms=0")
					return command
				}
				opts := getFixtureOptions(path)
				opts.Timeout = 5 * time.Second
				result, err := Get(context.Background(), opts)
				if err != nil || len(result.Cookies) != 1 {
					t.Fatalf("sole unpartitioned signing row: cookies=%d secretCalls=%d err=%v", len(result.Cookies), calls, err)
				}
				cookie := result.Cookies[0]
				if cookie.Name != name || cookie.Value != "synthetic-signing" || cookie.Domain != ".youtube.com" || cookie.Source.Browser != BrowserChrome || cookie.Source.StorePath != path || calls != 1 {
					t.Fatalf("wrong signing result: %+v secretCalls=%d", cookie, calls)
				}
			})
		}
	}
}
