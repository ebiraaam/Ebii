package web

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"html/template"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"tunnelhub/internal/store"
)

//go:embed manifest.json templates/*.html static/*
var assets embed.FS

type App struct {
	db             *store.Store
	bootstrap      string
	setupMu        sync.Mutex
	limiter        *loginLimiter
	trustedProxies []*net.IPNet
}

type sessionKey struct{}

type pageData struct {
	Title     string
	CSRF      string
	Error     string
	Notice    string
	AdminName string
	Users     []store.User
	Total     int
	Active    int
	SSHAccess int
	VPNAccess int
}

func New(db *store.Store, bootstrapPath string) *App {
	return &App{db: db, bootstrap: bootstrapPath, limiter: newLoginLimiter(), trustedProxies: parseTrustedProxyCIDRs(os.Getenv("TRUSTED_PROXY_CIDRS"))}
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", a.requireAdmin(a.dashboard))
	mux.HandleFunc("GET /login", a.loginPage)
	mux.HandleFunc("POST /login", a.login)
	mux.HandleFunc("POST /logout", a.requireAdmin(a.logout))
	mux.HandleFunc("GET /setup", a.setupPage)
	mux.HandleFunc("POST /setup", a.setup)
	mux.HandleFunc("GET /users/new", a.requireAdmin(a.newUserPage))
	mux.HandleFunc("POST /users", a.requireAdmin(a.createUser))
	mux.HandleFunc("POST /users/{id}/toggle", a.requireAdmin(a.toggleUser))
	mux.HandleFunc("POST /users/{id}/connections", a.requireAdmin(a.updateMaxConnections))
	mux.HandleFunc("POST /users/{id}/protocols", a.requireAdmin(a.updateVPNProtocols))
	mux.HandleFunc("POST /users/{id}/delete", a.requireAdmin(a.deleteUser))
	mux.HandleFunc("GET /manus-routes.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		manifest, err := assets.ReadFile("manifest.json")
		if err != nil {
			http.Error(w, "route manifest unavailable", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(manifest)
	})
	staticFS, err := fs.Sub(assets, "static")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	return a.securityHeaders(mux)
}

func (a *App) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("th_session")
		if err != nil || cookie.Value == "" {
			a.redirectUnauthenticated(w, r)
			return
		}
		session, err := a.db.FindSession(tokenHash(cookie.Value), time.Now())
		if err != nil {
			expireCookie(w, "th_session")
			a.redirectUnauthenticated(w, r)
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), sessionKey{}, session))
		next(w, r)
	}
}

func (a *App) redirectUnauthenticated(w http.ResponseWriter, r *http.Request) {
	if !a.db.AdminExists() {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (a *App) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; form-action 'self'; base-uri 'self'")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Del("X-Powered-By")
		next.ServeHTTP(w, r)
	})
}

func (a *App) render(w http.ResponseWriter, status int, name string, data pageData) {
	t, err := template.ParseFS(assets, "templates/layout.html", "templates/"+name)
	if err != nil {
		log.Printf("template parse error: %v", err)
		http.Error(w, "خطای داخلی سرور", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := t.ExecuteTemplate(w, "layout", data); err != nil {
		log.Printf("template execute error: %v", err)
	}
}

func (a *App) csrfForRequest(w http.ResponseWriter, r *http.Request) string {
	if session, ok := sessionFromRequest(r); ok {
		setCookie(w, "th_csrf", session.CSRF, false, 12*time.Hour)
		return session.CSRF
	}
	if c, err := r.Cookie("th_csrf"); err == nil && len(c.Value) >= 32 {
		return c.Value
	}
	token := randomToken()
	setCookie(w, "th_csrf", token, false, 24*time.Hour)
	return token
}

func (a *App) validCSRF(r *http.Request) bool {
	if err := r.ParseForm(); err != nil {
		return false
	}
	cookie, err := r.Cookie("th_csrf")
	if err != nil {
		return false
	}
	formToken := r.FormValue("csrf")
	if len(formToken) < 32 || len(cookie.Value) != len(formToken) || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(formToken)) != 1 {
		return false
	}
	if session, ok := sessionFromRequest(r); ok {
		return len(session.CSRF) == len(formToken) && subtle.ConstantTimeCompare([]byte(session.CSRF), []byte(formToken)) == 1
	}
	return true
}

func (a *App) createSession(w http.ResponseWriter) error {
	token := randomToken()
	csrf := randomToken()
	session := store.Session{TokenHash: tokenHash(token), CSRF: csrf, ExpiresAt: time.Now().Add(12 * time.Hour)}
	if err := a.db.NewSession(session); err != nil {
		return err
	}
	setCookie(w, "th_session", token, true, 12*time.Hour)
	setCookie(w, "th_csrf", csrf, false, 12*time.Hour)
	return nil
}

func setCookie(w http.ResponseWriter, name, value string, httpOnly bool, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", HttpOnly: httpOnly,
		Secure: true, SameSite: http.SameSiteNoneMode,
		MaxAge: int(maxAge.Seconds()),
	})
}

func expireCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", HttpOnly: name == "th_session", Secure: true, SameSite: http.SameSiteNoneMode, MaxAge: -1})
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func randomToken() string {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic("secure random source unavailable")
	}
	return hex.EncodeToString(raw[:])
}

func sessionFromRequest(r *http.Request) (store.Session, bool) {
	session, ok := r.Context().Value(sessionKey{}).(store.Session)
	return session, ok
}

func (a *App) bootstrapToken() (string, error) {
	b, err := os.ReadFile(a.bootstrap)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func validBootstrap(submitted, expected string) bool {
	if len(submitted) != len(expected) || len(expected) < 32 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(submitted), []byte(expected)) == 1
}

func parseTrustedProxyCIDRs(raw string) []*net.IPNet {
	if strings.TrimSpace(raw) == "" {
		raw = "127.0.0.1/32,::1/128"
	}
	var networks []*net.IPNet
	for _, item := range strings.Split(raw, ",") {
		if _, network, err := net.ParseCIDR(strings.TrimSpace(item)); err == nil {
			networks = append(networks, network)
		}
	}
	return networks
}

func (a *App) clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "unknown"
	}
	remoteIP := net.ParseIP(host)
	if remoteIP == nil {
		return "unknown"
	}
	if a.isTrustedProxy(remoteIP) {
		forwarded := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		for i := len(forwarded) - 1; i >= 0; i-- {
			clientIP := net.ParseIP(strings.TrimSpace(forwarded[i]))
			if clientIP == nil {
				return remoteIP.String()
			}
			if !a.isTrustedProxy(clientIP) {
				return clientIP.String()
			}
		}
	}
	return remoteIP.String()
}

func (a *App) isTrustedProxy(ip net.IP) bool {
	for _, network := range a.trustedProxies {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

func parsePositiveID(raw string) (int64, bool) {
	var value int64
	if raw == "" || len(raw) > 18 {
		return 0, false
	}
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 0, false
		}
		value = value*10 + int64(r-'0')
	}
	return value, value > 0
}
