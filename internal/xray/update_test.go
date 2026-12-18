package xray

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func testXrayZip(t *testing.T, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, err := zw.Create("xray")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseXrayDigest(t *testing.T) {
	hexSum := strings.Repeat("ab", 32)
	for _, input := range []string{
		"MD5=ignored\r\nSHA256=" + strings.ToUpper(hexSum) + "\r\n",
		"MD5= 1234\r\nSHA1= 5678\r\nSHA2-256= " + hexSum + "\r\nSHA2-512= deadbeef\r\n",
	} {
		got, err := ParseXrayDigest(input)
		if err != nil {
			t.Fatalf("ParseXrayDigest(%q): %v", input, err)
		}
		if got != hexSum {
			t.Fatalf("ParseXrayDigest = %q, want %q", got, hexSum)
		}
	}
	if _, err := ParseXrayDigest("MD5=1234"); err == nil {
		t.Fatal("digest without SHA256 must fail")
	}
}

func TestUpdateXrayVerifiesDigestAndReplacesAtomically(t *testing.T) {
	asset, err := XrayAssetForArch(runtime.GOARCH)
	if err != nil {
		t.Skipf("unsupported test arch: %v", err)
	}
	fakeBinary := []byte("#!/bin/sh\necho xray 26.12.1\n")
	archive := testXrayZip(t, fakeBinary)
	sum := sha256.Sum256(archive)
	sumHex := hex.EncodeToString(sum[:])
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + asset:
			_, _ = w.Write(archive)
		case "/" + asset + ".dgst":
			_, _ = w.Write([]byte("SHA256=" + sumHex + "\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dir := t.TempDir()
	target := filepath.Join(dir, "xray")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	result, err := UpdateXray(context.Background(), UpdateOptions{
		Version:    "latest",
		TargetPath: target,
		BaseURL:    server.URL,
		Validate: func(path string) (string, error) {
			data, err := os.ReadFile(path)
			if err != nil {
				return "", err
			}
			if !bytes.Equal(data, fakeBinary) {
				t.Fatalf("staged binary mismatch: %q", data)
			}
			return "Xray 26.12.1 (Xray, Penetrates Everything.) Custom (go1.26 linux/amd64)", nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || result.Version != "26.12.1" || result.SHA256 != sumHex || result.Path != target {
		t.Fatalf("unexpected update result: %+v", result)
	}
	installed, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(installed, fakeBinary) {
		t.Fatalf("target was not replaced: %q, %v", installed, err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, ".xray-update-*"))
	if len(matches) != 0 {
		t.Fatalf("temporary update files were left behind: %v", matches)
	}
}

func TestUpdateXrayRejectsChecksumMismatchAndKeepsOldBinary(t *testing.T) {
	asset, err := XrayAssetForArch(runtime.GOARCH)
	if err != nil {
		t.Skipf("unsupported test arch: %v", err)
	}
	archive := testXrayZip(t, []byte("fake"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + asset:
			_, _ = w.Write(archive)
		case "/" + asset + ".dgst":
			_, _ = w.Write([]byte("SHA256=" + strings.Repeat("00", 32) + "\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	target := filepath.Join(t.TempDir(), "xray")
	if err := os.WriteFile(target, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	cleaned := false
	_, err = UpdateXray(context.Background(), UpdateOptions{
		TargetPath: target,
		BaseURL:    server.URL,
		Validate: func(path string) (string, error) {
			cleaned = true
			return "Xray 26.0.0", nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("expected checksum error, got %v", err)
	}
	if cleaned {
		t.Fatal("binary validation must not run for unverified archives")
	}
	got, _ := os.ReadFile(target)
	if string(got) != "old" {
		t.Fatalf("old binary must remain untouched, got %q", got)
	}
}

func TestXrayAssetForArch(t *testing.T) {
	if got, err := XrayAssetForArch("amd64"); err != nil || got != "Xray-linux-64.zip" {
		t.Fatalf("amd64 asset = %q, %v", got, err)
	}
	if got, err := XrayAssetForArch("arm64"); err != nil || got != "Xray-linux-arm64-v8a.zip" {
		t.Fatalf("arm64 asset = %q, %v", got, err)
	}
	if _, err := XrayAssetForArch("386"); err == nil {
		t.Fatal("unsupported architecture must fail")
	}
}
