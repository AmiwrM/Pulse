package app

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStatusAdminAuth(t *testing.T) {
	a, _, _ := newLinkTestApp(t)
	h := a.Handler()
	for _, op := range []string{"GET /api/status-pages", "POST /api/status-pages", "GET /api/status-pages/1", "PUT /api/status-pages/1", "DELETE /api/status-pages/1"} {
		method, path, _ := strings.Cut(op, " ")
		r := httptest.NewRequest(method, "https://panel.test"+path, strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://panel.test")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 401 {
			t.Errorf("%s: %d", op, w.Code)
		}
	}
}
