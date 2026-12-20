package xray

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	// DefaultManagedBinaryPath is the only location Pulse may replace. It is
	// deliberately separate from system Xray binaries used by VPN panels.
	DefaultManagedBinaryPath = "/usr/local/lib/pulse/xray"
	DefaultXrayRepository    = "XTLS/Xray-core"

	maxXrayArchiveBytes = 160 << 20
	maxXrayBinaryBytes  = 256 << 20
)

var releaseVersionRE = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+([-+][A-Za-z0-9.-]+)?$`)

func ValidRelease(version string) bool {
	return version == "latest" || (len(version) <= 64 && releaseVersionRE.MatchString(version))
}

// UpdateOptions controls a manual Xray core update.
type UpdateOptions struct {
	Version    string
	TargetPath string
	// BaseURL overrides the GitHub release download directory. Primarily used
	// by tests and local mirrors.
	BaseURL string
	Client  *http.Client
	// Validate verifies a staged binary and returns its `xray version` output.
	// It is injectable for tests; production callers must leave it nil.
	Validate func(path string) (string, error)
}

// UpdateResult describes a successfully installed Xray binary.
type UpdateResult struct {
	OK              bool   `json:"ok"`
	Path            string `json:"path"`
	Version         string `json:"version"`
	VersionOutput   string `json:"version_output,omitempty"`
	Asset           string `json:"asset,omitempty"`
	SHA256          string `json:"sha256,omitempty"`
	Size            int64  `json:"size,omitempty"`
	At              int64  `json:"at"`
	Error           string `json:"error,omitempty"`
	Message         string `json:"message,omitempty"`
	PreviousVersion string `json:"previous_version,omitempty"`
}

// ManagedTargetPath resolves the Pulse-owned Xray path. It is never derived
// from the user-configured binary path so a system Xray can never be replaced.
func ManagedTargetPath() string {
	return DefaultManagedBinaryPath
}

// XrayAssetForArch maps Go architectures to official XTLS release assets.
func XrayAssetForArch(arch string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(arch)) {
	case "amd64":
		return "Xray-linux-64.zip", nil
	case "arm64":
		return "Xray-linux-arm64-v8a.zip", nil
	default:
		return "", fmt.Errorf("unsupported architecture for Xray: %s", arch)
	}
}

func xrayReleaseBase(version, baseOverride string) (string, error) {
	if strings.TrimSpace(baseOverride) != "" {
		base := strings.TrimRight(strings.TrimSpace(baseOverride), "/")
		return base + "/", nil
	}
	version = strings.TrimSpace(version)
	if version == "" || strings.EqualFold(version, "latest") {
		return "https://github.com/" + DefaultXrayRepository + "/releases/latest/download/", nil
	}
	if !ValidRelease(version) {
		return "", fmt.Errorf("invalid Xray version: %s", version)
	}
	if !strings.HasPrefix(strings.ToLower(version), "v") {
		version = "v" + version
	}
	return "https://github.com/" + DefaultXrayRepository + "/releases/download/" + url.PathEscape(version) + "/", nil
}

// ParseXrayDigest extracts the SHA-256 value from an XTLS `.dgst` file.
// Official files use `SHA2-256= <hex>` while some mirrors publish `SHA256=<hex>`;
// both forms are accepted.
func ParseXrayDigest(text string) (string, error) {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		switch key {
		case "sha256", "sha2-256", "sha-256", "sha2_256":
		default:
			continue
		}
		value = strings.ToLower(strings.TrimSpace(value))
		if decoded, err := hex.DecodeString(value); err == nil && len(decoded) == sha256.Size {
			return value, nil
		}
	}
	return "", errors.New("Xray digest file does not contain a valid SHA256 entry")
}

func parseXrayVersionOutput(text string) (string, error) {
	if m := versionRE.FindStringSubmatch(text); len(m) >= 2 {
		return m[1], nil
	}
	return "", fmt.Errorf("could not detect Xray version from %q", truncate(strings.TrimSpace(text), 200))
}

func validateXrayBinary(path string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "version").CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text == "" {
			text = err.Error()
		}
		return text, fmt.Errorf("downloaded Xray binary is not runnable: %s", truncate(text, 240))
	}
	if _, err := parseXrayVersionOutput(text); err != nil {
		return text, err
	}
	return text, nil
}

// UpdateXray downloads the requested official Xray release, verifies its
// published SHA256 digest, extracts the binary, validates it and atomically
// replaces only the Pulse-owned copy. It never starts, stops or edits system
// Xray services or binaries.
func UpdateXray(ctx context.Context, opts UpdateOptions) (UpdateResult, error) {
	base, err := xrayReleaseBase(opts.Version, opts.BaseURL)
	if err != nil {
		return UpdateResult{}, err
	}
	asset, err := XrayAssetForArch(runtime.GOARCH)
	if err != nil {
		return UpdateResult{}, err
	}
	target := strings.TrimSpace(opts.TargetPath)
	if target == "" {
		target = ManagedTargetPath()
	}
	if target == "" {
		return UpdateResult{}, errors.New("Xray target path is empty")
	}
	if opts.BaseURL == "" && target != DefaultManagedBinaryPath {
		return UpdateResult{}, errors.New("unmanaged Xray update path")
	}
	if info, err := os.Lstat(target); err == nil && !info.Mode().IsRegular() {
		return UpdateResult{}, errors.New("Xray target must be a regular file")
	}
	client := opts.Client
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Minute}
	}
	validate := opts.Validate
	if validate == nil {
		validate = validateXrayBinary
	}

	zipData, err := fetchLimited(ctx, client, base+asset, maxXrayArchiveBytes)
	if err != nil {
		return UpdateResult{}, fmt.Errorf("download %s: %w", asset, err)
	}
	digestData, err := fetchLimited(ctx, client, base+asset+".dgst", 64<<10)
	if err != nil {
		return UpdateResult{}, fmt.Errorf("download %s.dgst: %w", asset, err)
	}
	want, err := ParseXrayDigest(string(digestData))
	if err != nil {
		return UpdateResult{}, err
	}
	sum := sha256.Sum256(zipData)
	got := hex.EncodeToString(sum[:])
	if got != want {
		return UpdateResult{}, fmt.Errorf("Xray archive checksum mismatch (expected %s, got %s)", want, got)
	}

	binaryData, err := extractXrayFromZip(zipData)
	if err != nil {
		return UpdateResult{}, err
	}
	if len(binaryData) == 0 {
		return UpdateResult{}, errors.New("Xray archive contained an empty binary")
	}

	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return UpdateResult{}, fmt.Errorf("create %s: %w", parent, err)
	}
	if target == DefaultManagedBinaryPath {
		resolved, err := filepath.EvalSymlinks(parent)
		if err != nil || resolved != parent {
			return UpdateResult{}, errors.New("refusing redirected Xray directory")
		}
	}
	tmp, err := os.CreateTemp(parent, ".xray-update-*")
	if err != nil {
		return UpdateResult{}, fmt.Errorf("create temporary Xray binary in %s: %w", parent, err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		_ = tmp.Close()
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(binaryData); err != nil {
		return UpdateResult{}, err
	}
	if err := tmp.Chmod(0o755); err != nil {
		return UpdateResult{}, err
	}
	if err := tmp.Sync(); err != nil {
		return UpdateResult{}, err
	}
	if err := tmp.Close(); err != nil {
		return UpdateResult{}, err
	}

	versionOutput, err := validate(tmpPath)
	if err != nil {
		return UpdateResult{}, err
	}
	version, err := parseXrayVersionOutput(versionOutput)
	if err != nil {
		return UpdateResult{}, err
	}

	previousVersion := ""
	if want := strings.TrimPrefix(strings.TrimSpace(opts.Version), "v"); want != "" && want != "latest" && want != version {
		return UpdateResult{}, fmt.Errorf("expected Xray %s, received %s", want, version)
	}
	if before, err := validateXrayBinary(target); err == nil {
		previousVersion, _ = parseXrayVersionOutput(before)
	}
	if err := ctx.Err(); err != nil {
		return UpdateResult{}, err
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return UpdateResult{}, fmt.Errorf("replace %s: %w", target, err)
	}
	cleanup = false
	res := UpdateResult{
		OK:              true,
		Path:            target,
		Version:         version,
		VersionOutput:   versionOutput,
		Asset:           asset,
		SHA256:          got,
		Size:            int64(len(binaryData)),
		At:              time.Now().Unix(),
		PreviousVersion: previousVersion,
	}
	res.Message = "Xray core updated to " + version + " at " + target
	return res, nil
}

func fetchLimited(ctx context.Context, client *http.Client, rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Pulse-Xray-Updater/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.New("release asset not found")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("download exceeds %d bytes", limit)
	}
	return data, nil
}

func extractXrayFromZip(data []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open Xray archive: %w", err)
	}
	for _, file := range zr.File {
		name := strings.TrimSuffix(strings.ReplaceAll(file.Name, "\\", "/"), "/")
		if name != "xray" && !strings.HasSuffix(name, "/xray") && filepath.Base(name) != "xray" {
			continue
		}
		if file.FileInfo().IsDir() {
			continue
		}
		if file.UncompressedSize64 > maxXrayBinaryBytes {
			return nil, errors.New("Xray binary in archive is unexpectedly large")
		}
		rc, err := file.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		out, err := io.ReadAll(io.LimitReader(rc, maxXrayBinaryBytes+1))
		if err != nil {
			return nil, err
		}
		if len(out) > maxXrayBinaryBytes {
			return nil, errors.New("Xray binary in archive is unexpectedly large")
		}
		return out, nil
	}
	return nil, errors.New("Xray archive does not contain the xray binary")
}
