package util

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAtomicWriteLeavesExistingLinksAlone(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "result.json")
	original := filepath.Join(dir, "old")
	if err := os.WriteFile(original, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{target, target + ".tmp"} {
		if err := os.Link(original, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := WriteAtomic(target, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]string{target: "new", original: "old", target + ".tmp": "old"} {
		if got, err := os.ReadFile(p); err != nil || string(got) != want {
			t.Fatalf("%s = %q, err=%v", p, got, err)
		}
	}
}

func TestDisplayAndURLSafety(t *testing.T) {
	if got := FaDigits("\u06f0\u06f1\u0662\u0663\u06f4\u06f5\u0666\u0667\u06f8\u06f9"); got != "0123456789" {
		t.Fatal(got)
	}
	err := RequestError(&url.Error{Op: "Post", URL: "https://example.test/PRIVATE", Err: errors.New("offline")})
	if strings.Contains(err.Error(), "PRIVATE") || err.Error() != "offline" {
		t.Fatal("URL exposed in request error")
	}
}
