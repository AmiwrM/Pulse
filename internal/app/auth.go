package app

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"pulse/internal/store"
)

const sessionCookie = "pulse_session"

type authManager struct {
	secret []byte
	ttl    time.Duration
	store  *store.Store

	mu        sync.Mutex
	attempts  map[string]*loginAttempt
	nextSweep time.Time
	revoked   chan struct{}
}

type loginAttempt struct {
	count int
	first time.Time
}

func newAuth(secret string, st *store.Store) *authManager {
	return &authManager{secret: []byte(secret), ttl: 14 * 24 * time.Hour, store: st, attempts: map[string]*loginAttempt{}, revoked: make(chan struct{})}
}

// Wake open SSE streams immediately without a database lookup on every event.
func (a *authManager) sessionsChanged() {
	a.mu.Lock()
	close(a.revoked)
	a.revoked = make(chan struct{})
	a.mu.Unlock()
}

func (a *authManager) sessionChanges() <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.revoked
}

func (a *authManager) sessionHash(token string) []byte {
	mac := hmac.New(sha256.New, a.secret)
	mac.Write([]byte(token))
	return mac.Sum(nil)
}

func (a *authManager) issue(w http.ResponseWriter, r *http.Request, username, passwordHash string) bool {
	token := rand.Text()
	if err := a.store.CreateSession(a.sessionHash(token), username, passwordHash, time.Now().Add(a.ttl).Unix()); err != nil {
		writeErr(w, http.StatusInternalServerError, "ایجاد نشست ناموفق بود؛ دوباره وارد شوید")
		return false
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(a.ttl.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   requestIsHTTPS(r),
	})
	return true
}

func (a *authManager) clear(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := a.store.DeleteSession(a.sessionHash(c.Value)); err != nil {
			return err
		}
		a.sessionsChanged()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   requestIsHTTPS(r),
	})
	return nil
}

func (a *authManager) verify(r *http.Request) (string, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return "", false
	}
	return a.store.SessionUser(a.sessionHash(c.Value))
}

func (a *authManager) allow(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	if !now.Before(a.nextSweep) {
		a.nextSweep = now.Add(time.Minute)
		for k, v := range a.attempts {
			if now.Sub(v.first) > 10*time.Minute {
				delete(a.attempts, k)
			}
		}
	}
	at := a.attempts[ip]
	if at == nil || now.Sub(at.first) > 10*time.Minute {
		a.attempts[ip] = &loginAttempt{count: 1, first: now}
		return true
	}
	if at.count >= 8 {
		return false
	}
	// Reserve the attempt before bcrypt, including concurrent requests.
	at.count++
	return true
}

func (a *authManager) reset(ip string) {
	a.mu.Lock()
	delete(a.attempts, ip)
	a.mu.Unlock()
}

func remoteIP(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, _ := netip.ParseAddr(host)
	return ip.Unmap()
}

type proxyList []netip.Prefix
type proxyKey struct{}

func parseProxies(raw string) (proxyList, error) {
	var proxies proxyList
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		p, err := netip.ParsePrefix(entry)
		if err != nil {
			addr, err := netip.ParseAddr(entry)
			if err != nil {
				return nil, fmt.Errorf("invalid PULSE_TRUSTED_PROXIES entry %q", entry)
			}
			p = netip.PrefixFrom(addr, addr.BitLen())
		}
		proxies = append(proxies, p)
	}
	return proxies, nil
}

func (list proxyList) contains(addr netip.Addr) bool {
	if addr.IsLoopback() {
		return true
	}
	for _, p := range list {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func (a *App) forwardedHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(a.proxies) > 0 {
			r = r.WithContext(context.WithValue(r.Context(), proxyKey{}, a.proxies))
		}
		next.ServeHTTP(w, r)
	})
}

func trustedProxy(r *http.Request) bool {
	list, _ := r.Context().Value(proxyKey{}).(proxyList)
	return list.contains(remoteIP(r))
}

func clientIP(r *http.Request) string {
	peer := remoteIP(r)
	list, _ := r.Context().Value(proxyKey{}).(proxyList)
	if list.contains(peer) {
		// Walk from the nearest proxy to the first untrusted hop.
		chain := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		for i := len(chain) - 1; i >= 0 && list.contains(peer); i-- {
			ip, err := netip.ParseAddr(strings.TrimSpace(chain[i]))
			if err != nil {
				break
			}
			peer = ip.Unmap()
		}
	}
	return peer.String()
}

func requestIsHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return trustedProxy(r) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func (a *authManager) hashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	return string(b), err
}

func (a *authManager) checkPassword(hash, password string) bool {
	return len(password) <= 72 && bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
