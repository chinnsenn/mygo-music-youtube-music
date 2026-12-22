package sweetcookie

import (
	"testing"
)

func TestEncryptedUnknownPrefixCannotBecomePlaintext(t *testing.T) {
	plain, err := chromiumDecryptAESCBC([]byte("opaque ciphertext must not be plaintext"), make([]byte, 16))
	if err == nil || len(plain) != 0 {
		t.Fatal("unknown encrypted prefix was accepted as plaintext")
	}
}
