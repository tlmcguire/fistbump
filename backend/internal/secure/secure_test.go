package secure

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSealOpenRoundTrip(t *testing.T) {
	c := Ephemeral()
	a, _ := c.Seal([]byte("likes remote Go roles"))
	b, _ := c.Seal([]byte("likes remote Go roles"))
	if bytes.Equal(a, b) {
		t.Fatal("two seals of the same text must differ")
	}
	if bytes.Contains(a, []byte("remote")) {
		t.Fatal("ciphertext leaks plaintext")
	}
	got, err := c.Open(a)
	if err != nil || string(got) != "likes remote Go roles" {
		t.Fatalf("open = %q, %v", got, err)
	}
}

func TestOpenRejectsTamperAndWrongKey(t *testing.T) {
	c := Ephemeral()
	sealed, _ := c.Seal([]byte("secret"))
	sealed[len(sealed)-1] ^= 1
	if _, err := c.Open(sealed); err != ErrCorrupt {
		t.Fatalf("tampered open err = %v", err)
	}
	good, _ := c.Seal([]byte("secret"))
	if _, err := Ephemeral().Open(good); err != ErrCorrupt {
		t.Fatalf("wrong key err = %v", err)
	}
	if _, err := c.Open([]byte("short")); err != ErrCorrupt {
		t.Fatalf("short err = %v", err)
	}
}

func TestLookupIsStableAndCaseBlind(t *testing.T) {
	c := Ephemeral()
	if c.Lookup("skill", " Go ") != c.Lookup("skill", "go") {
		t.Fatal("lookup must ignore case and spaces")
	}
	if c.Lookup("skill", "go") == c.Lookup("like", "go") {
		t.Fatal("lookup must separate namespaces")
	}
	if c.Lookup("a", "bc") == c.Lookup("ab", "c") {
		t.Fatal("lookup must separate parts")
	}
}

func TestLoadKey(t *testing.T) {
	dir := t.TempDir()
	host := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, KeySize))
	if k, src, err := LoadKey(host, dir); err != nil || src != "keychain" || len(k) != KeySize {
		t.Fatalf("host key: %v %q %v", len(k), src, err)
	}
	if _, err := os.Stat(filepath.Join(dir, KeyFileName)); err == nil {
		t.Fatal("a host key must not create a key file")
	}
	k1, src, err := LoadKey("", dir)
	if err != nil || src != "file" {
		t.Fatalf("file key: %q %v", src, err)
	}
	k2, _, _ := LoadKey("", dir)
	if !bytes.Equal(k1, k2) {
		t.Fatal("the key file must be reused")
	}
	// Windows has no POSIX permission bits to assert on.
	if info, _ := os.Stat(filepath.Join(dir, KeyFileName)); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode = %v", info.Mode().Perm())
	}
	if _, _, err := LoadKey("not base64!!", dir); err == nil {
		t.Fatal("a bad host key must fail")
	}
}
