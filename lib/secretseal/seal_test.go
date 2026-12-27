package secretseal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSealAndUnsealWithAAD(t *testing.T) {
	tmp := t.TempDir()
	SetKeyDirForTest(tmp)
	t.Cleanup(func() { SetKeyDirForTest("") })

	const (
		purpose = "cloud-browser-secret"
		aad     = "cloud-browser-instance-v1:42"
		plain   = "jfc_test_secret_1234567890abcdef1234567890"
	)

	sealed, err := SealWithAAD(purpose, aad, plain)
	if err != nil {
		t.Fatalf("SealWithAAD: %v", err)
	}
	if !strings.HasPrefix(sealed, cipherTextPrefix) {
		t.Fatalf("unexpected sealed prefix: %q", sealed)
	}
	if strings.Contains(sealed, plain) {
		t.Fatal("sealed payload leaked plaintext")
	}

	// Verify key file was persisted on disk
	if _, err := os.Stat(filepath.Join(tmp, "secret.seal.key")); err != nil {
		t.Fatalf("expected persisted seal key file: %v", err)
	}

	// Verify reload from disk succeeds
	SetKeyDirForTest(tmp)
	got, err := UnsealWithAAD(purpose, aad, sealed)
	if err != nil {
		t.Fatalf("UnsealWithAAD: %v", err)
	}
	if got != plain {
		t.Fatalf("UnsealWithAAD = %q, want %q", got, plain)
	}

	// Wrong AAD must fail
	if _, err := UnsealWithAAD(purpose, "cloud-browser-instance-v1:99", sealed); err == nil {
		t.Fatal("expected unseal with wrong AAD to fail")
	}
	// Wrong purpose must fail
	if _, err := UnsealWithAAD("other-purpose", aad, sealed); err == nil {
		t.Fatal("expected unseal with wrong purpose to fail")
	}
}

func TestMaskSecret(t *testing.T) {
	pref, suf := MaskSecret("jfc_9xK2abcd1234m4P8")
	if pref != "jfc_9xK2" || suf != "m4P8" {
		t.Fatalf("MaskSecret got (%q, %q), want (jfc_9xK2, m4P8)", pref, suf)
	}
	p2, s2 := MaskSecret("short123")
	if p2 != "sh" || s2 != "23" {
		t.Fatalf("MaskSecret short got (%q, %q), want (sh, 23)", p2, s2)
	}
}
