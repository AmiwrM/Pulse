package util

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// NoRedirect keeps credentials, signed bodies and custom headers at the
// configured endpoint. The caller handles the original HTTP status.
func NoRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

// RequestError removes the request URL (which can contain API keys).
func RequestError(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err
	}
	return err
}

func PublicTarget(target string) string {
	if !strings.Contains(target, "://") {
		return target
	}
	u, err := url.Parse(target)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "[redacted]"
	}
	return u.Scheme + "://" + u.Host
}
