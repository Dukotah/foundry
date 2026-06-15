package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const sessionCookie = "foundry_session"
const sessionMaxAge = 30 * 24 * time.Hour

// sign returns "issuedUnix.mac" — a tamper-evident session token. The key is
// the random per-process key unless FOUNDRY_SESSION_KEY is set (so sessions
// survive restarts only when an explicit key is configured).
func (a *App) sign() string {
	issued := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, a.Cfg.SessionKey)
	mac.Write([]byte(issued))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return issued + "." + sig
}

func (a *App) valid(token string) bool {
	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 {
		return false
	}
	issued, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return false
	}
	if time.Since(time.Unix(issued, 0)) > sessionMaxAge {
		return false
	}
	mac := hmac.New(sha256.New, a.Cfg.SessionKey)
	mac.Write([]byte(parts[0]))
	want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(want), []byte(parts[1])) == 1
}

func (a *App) loggedIn(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	return a.valid(c.Value)
}

// RequireAuth wraps a handler so only an authenticated admin can reach it.
func (a *App) RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.loggedIn(r) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if a.loggedIn(r) {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		a.Render(w, r, "login", View{Title: "Sign in", Active: "auth"})
		return
	}
	// POST
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	pass := r.FormValue("password")
	if subtle.ConstantTimeCompare([]byte(pass), []byte(a.Cfg.AdminPass)) != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		a.Render(w, r, "login", View{Title: "Sign in", Active: "auth", Flash: "Incorrect password."})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    a.sign(),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionMaxAge.Seconds()),
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// ClientIP best-effort extracts the caller's IP, honoring X-Forwarded-For when
// behind a proxy. Used by the analytics module to build the daily-salted,
// non-reversible visitor hash (the IP itself is never stored).
func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if i := strings.IndexByte(xff, ','); i >= 0 {
			return strings.TrimSpace(xff[:i])
		}
		return strings.TrimSpace(xff)
	}
	host := r.RemoteAddr
	if i := strings.LastIndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	return host
}
