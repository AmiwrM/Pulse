package checker

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"pulse/internal/model"
)

func TestHTTPRedirectDoesNotForwardCredentials(t *testing.T) {
	end := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("X-Private") != "" || r.Header.Get("Referer") != "" {
			t.Error("private headers crossed origins")
		}
		w.WriteHeader(200)
	}))
	defer end.Close()
	start := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Private") != "value" {
			t.Error("missing input header")
		}
		http.Redirect(w, r, end.URL, 302)
	}))
	defer start.Close()
	mon := model.Monitor{Target: start.URL + "/private", Config: json.RawMessage(`{"follow_redirects":true,"headers":{"X-Private":"value"},"basic_user":"example","basic_pass":"test"}`)}
	if res := New("").checkHTTP(t.Context(), mon); !res.OK {
		t.Fatal(res.Error)
	}
}
