package web

import (
	"errors"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"tunnelhub/internal/store"
)

var usernamePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{2,31}$`)

const (
	loginWindow     = 15 * time.Minute
	maxLoginEntries = 4096
)

type loginLimiter struct {
	mu          sync.Mutex
	entries     map[string]attemptWindow
	lastCleanup time.Time
}

type attemptWindow struct {
	Start time.Time
	Count int
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{entries: make(map[string]attemptWindow)}
}

func (l *loginLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.lastCleanup.IsZero() || now.Sub(l.lastCleanup) >= 5*time.Minute {
		l.prune(now)
		l.lastCleanup = now
	}
	window, exists := l.entries[key]
	if !exists && len(l.entries) >= maxLoginEntries {
		l.prune(now)
		if len(l.entries) >= maxLoginEntries {
			return false
		}
	}
	if !exists || now.Sub(window.Start) >= loginWindow {
		window = attemptWindow{Start: now}
	}
	if window.Count >= 8 {
		l.entries[key] = window
		return false
	}
	window.Count++
	l.entries[key] = window
	return true
}

func (l *loginLimiter) prune(now time.Time) {
	for key, window := range l.entries {
		if now.Sub(window.Start) >= loginWindow {
			delete(l.entries, key)
		}
	}
}

func (l *loginLimiter) reset(key string) {
	l.mu.Lock()
	delete(l.entries, key)
	l.mu.Unlock()
}

func (a *App) setupPage(w http.ResponseWriter, r *http.Request) {
	if a.db.AdminExists() {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	csrf := a.csrfForRequest(w, r)
	a.render(w, http.StatusOK, "setup.html", pageData{Title: "راه‌اندازی مدیر", CSRF: csrf})
}

func (a *App) setup(w http.ResponseWriter, r *http.Request) {
	if a.db.AdminExists() {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if !a.validCSRF(r) {
		a.render(w, http.StatusForbidden, "setup.html", pageData{Title: "راه‌اندازی مدیر", CSRF: a.csrfForRequest(w, r), Error: "درخواست نامعتبر است؛ صفحه را تازه‌سازی کنید."})
		return
	}
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	if a.db.AdminExists() {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	token, err := a.bootstrapToken()
	if err != nil {
		a.render(w, http.StatusServiceUnavailable, "setup.html", pageData{Title: "راه‌اندازی مدیر", CSRF: a.csrfForRequest(w, r), Error: "توکن راه‌اندازی در دسترس نیست؛ نصب را بررسی کنید."})
		return
	}
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	confirm := r.FormValue("confirm")
	if !validBootstrap(strings.TrimSpace(r.FormValue("bootstrap")), token) {
		a.render(w, http.StatusForbidden, "setup.html", pageData{Title: "راه‌اندازی مدیر", CSRF: a.csrfForRequest(w, r), Error: "توکن راه‌اندازی درست نیست."})
		return
	}
	if !usernamePattern.MatchString(username) {
		a.render(w, http.StatusBadRequest, "setup.html", pageData{Title: "راه‌اندازی مدیر", CSRF: a.csrfForRequest(w, r), Error: "نام مدیر باید ۳ تا ۳۲ نویسه و شامل حروف کوچک انگلیسی، عدد، خط تیره یا زیرخط باشد."})
		return
	}
	if len(password) < 12 || len(password) > 128 {
		a.render(w, http.StatusBadRequest, "setup.html", pageData{Title: "راه‌اندازی مدیر", CSRF: a.csrfForRequest(w, r), Error: "رمز عبور باید دست‌کم ۱۲ و حداکثر ۱۲۸ نویسه باشد."})
		return
	}
	if password != confirm {
		a.render(w, http.StatusBadRequest, "setup.html", pageData{Title: "راه‌اندازی مدیر", CSRF: a.csrfForRequest(w, r), Error: "تکرار رمز عبور با مقدار اول یکسان نیست."})
		return
	}
	if err := a.db.CreateAdmin(username, password); err != nil {
		a.render(w, http.StatusInternalServerError, "setup.html", pageData{Title: "راه‌اندازی مدیر", CSRF: a.csrfForRequest(w, r), Error: "ساخت مدیر انجام نشد؛ گزارش سرویس را بررسی کنید."})
		return
	}
	_ = os.Remove(a.bootstrap)
	http.Redirect(w, r, "/login?ready=1", http.StatusSeeOther)
}

func (a *App) loginPage(w http.ResponseWriter, r *http.Request) {
	if !a.db.AdminExists() {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return
	}
	if c, err := r.Cookie("th_session"); err == nil && c.Value != "" {
		if _, err := a.db.FindSession(tokenHash(c.Value), time.Now()); err == nil {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
	}
	csrf := a.csrfForRequest(w, r)
	notice := ""
	if r.URL.Query().Get("ready") == "1" {
		notice = "حساب مدیر ساخته شد؛ اکنون وارد شوید."
	}
	a.render(w, http.StatusOK, "login.html", pageData{Title: "ورود مدیر", CSRF: csrf, Notice: notice})
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	ip := a.clientAddress(r)
	if !a.limiter.allow(ip, time.Now()) {
		a.render(w, http.StatusTooManyRequests, "login.html", pageData{Title: "ورود مدیر", CSRF: a.csrfForRequest(w, r), Error: "تلاش‌های ورود زیاد است؛ ۱۵ دقیقه دیگر دوباره امتحان کنید."})
		return
	}
	if !a.validCSRF(r) {
		a.render(w, http.StatusForbidden, "login.html", pageData{Title: "ورود مدیر", CSRF: a.csrfForRequest(w, r), Error: "درخواست نامعتبر است؛ صفحه را تازه‌سازی کنید."})
		return
	}
	username := strings.TrimSpace(r.FormValue("username"))
	password := r.FormValue("password")
	if !a.db.VerifyAdmin(username, password) {
		a.render(w, http.StatusUnauthorized, "login.html", pageData{Title: "ورود مدیر", CSRF: a.csrfForRequest(w, r), Error: "نام کاربری یا رمز عبور درست نیست."})
		return
	}
	a.limiter.reset(ip)
	if err := a.createSession(w); err != nil {
		a.render(w, http.StatusInternalServerError, "login.html", pageData{Title: "ورود مدیر", CSRF: a.csrfForRequest(w, r), Error: "ساخت نشست انجام نشد؛ دوباره تلاش کنید."})
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if !a.validCSRF(r) {
		http.Error(w, "درخواست نامعتبر است", http.StatusForbidden)
		return
	}
	if c, err := r.Cookie("th_session"); err == nil {
		_ = a.db.DeleteSession(tokenHash(c.Value))
	}
	expireCookie(w, "th_session")
	expireCookie(w, "th_csrf")
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (a *App) dashboard(w http.ResponseWriter, r *http.Request) {
	users, err := a.db.ListUsers()
	if err != nil {
		http.Error(w, "خطای خواندن اطلاعات", http.StatusInternalServerError)
		return
	}
	data := pageData{Title: "نمای کلی", CSRF: a.csrfForRequest(w, r), Users: users, Total: len(users), AdminName: a.adminName()}
	switch r.URL.Query().Get("notice") {
	case "created":
		data.Notice = "رکورد کاربر ساخته شد. توجه: اتصال واقعی سرویس‌ها هنوز فعال نیست."
	case "updated":
		data.Notice = "وضعیت رکورد کاربر به‌روزرسانی شد."
	case "connections":
		data.Notice = "حداکثر اتصال هم‌زمان این حساب به‌روزرسانی شد؛ تا فعال‌شدن backend این مقدار اعمال نمی‌شود."
	case "protocols":
		data.Notice = "گزینه‌های VPN به‌روزرسانی شدند؛ تا فعال‌شدن backend فقط در پنل ذخیره می‌شوند."
	}
	for _, u := range users {
		if !u.Suspended && (u.ExpiresAt == nil || u.ExpiresAt.After(time.Now())) {
			data.Active++
		}
		if u.SSHEnabled {
			data.SSHAccess++
		}
		if u.VPNEnabled {
			data.VPNAccess++
		}
	}
	a.render(w, http.StatusOK, "dashboard.html", data)
}

func (a *App) adminName() string {
	name, err := a.db.AdminName()
	if err != nil {
		return "مدیر"
	}
	return name
}

func (a *App) newUserPage(w http.ResponseWriter, r *http.Request) {
	a.render(w, http.StatusOK, "user_new.html", pageData{Title: "کاربر جدید", CSRF: a.csrfForRequest(w, r), AdminName: a.adminName()})
}

func (a *App) createUser(w http.ResponseWriter, r *http.Request) {
	if !a.validCSRF(r) {
		http.Error(w, "درخواست نامعتبر است", http.StatusForbidden)
		return
	}
	username := strings.TrimSpace(r.FormValue("username"))
	label := strings.TrimSpace(r.FormValue("label"))
	sshEnabled := r.FormValue("ssh_enabled") == "on"
	vpnEnabled := r.FormValue("vpn_enabled") == "on"
	vpnProtocols := selectedVPNProtocols(r)
	if !vpnEnabled {
		vpnProtocols = 0
	} else if vpnProtocols == 0 {
		a.render(w, http.StatusBadRequest, "user_new.html", pageData{Title: "کاربر جدید", CSRF: a.csrfForRequest(w, r), Error: "برای دسترسی VPN دست‌کم یکی از گزینه‌های REALITY TCP/RAW یا gRPC را انتخاب کنید."})
		return
	}
	quota, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("quota_gb")), 10, 64)
	if err != nil || quota < 0 || quota > 1_000_000 {
		a.render(w, http.StatusBadRequest, "user_new.html", pageData{Title: "کاربر جدید", CSRF: a.csrfForRequest(w, r), Error: "سهمیه باید عددی بین صفر تا یک میلیون گیگابایت باشد."})
		return
	}
	maxConnections, err := strconv.Atoi(strings.TrimSpace(r.FormValue("max_connections")))
	if err != nil || maxConnections < 1 || maxConnections > store.MaxAllowedConnections {
		a.render(w, http.StatusBadRequest, "user_new.html", pageData{Title: "کاربر جدید", CSRF: a.csrfForRequest(w, r), Error: "حداکثر اتصال هم‌زمان باید عددی بین ۱ تا ۱۰۰۰ باشد."})
		return
	}
	if !usernamePattern.MatchString(username) {
		a.render(w, http.StatusBadRequest, "user_new.html", pageData{Title: "کاربر جدید", CSRF: a.csrfForRequest(w, r), Error: "شناسه باید ۳ تا ۳۲ نویسه و با حرف کوچک انگلیسی شروع شود؛ حروف، عدد، خط تیره و زیرخط مجاز است."})
		return
	}
	if label == "" || len([]rune(label)) > 80 {
		a.render(w, http.StatusBadRequest, "user_new.html", pageData{Title: "کاربر جدید", CSRF: a.csrfForRequest(w, r), Error: "نام نمایشی را وارد کنید (حداکثر ۸۰ نویسه)."})
		return
	}
	if !sshEnabled && !vpnEnabled {
		a.render(w, http.StatusBadRequest, "user_new.html", pageData{Title: "کاربر جدید", CSRF: a.csrfForRequest(w, r), Error: "برای کاربر دست‌کم یک نوع دسترسی انتخاب کنید."})
		return
	}
	var expiresAt *time.Time
	if raw := strings.TrimSpace(r.FormValue("expires_at")); raw != "" {
		day, err := time.Parse("2006-01-02", raw)
		if err != nil {
			a.render(w, http.StatusBadRequest, "user_new.html", pageData{Title: "کاربر جدید", CSRF: a.csrfForRequest(w, r), Error: "تاریخ انقضا معتبر نیست."})
			return
		}
		end := day.Add(24*time.Hour - time.Second)
		expiresAt = &end
	}
	_, err = a.db.CreateUser(store.User{Username: username, Label: label, SSHEnabled: sshEnabled, VPNEnabled: vpnEnabled, VPNProtocols: vpnProtocols, QuotaGB: quota, MaxConnections: maxConnections, ExpiresAt: expiresAt})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			a.render(w, http.StatusConflict, "user_new.html", pageData{Title: "کاربر جدید", CSRF: a.csrfForRequest(w, r), Error: "این شناسه قبلاً ثبت شده است."})
			return
		}
		a.render(w, http.StatusInternalServerError, "user_new.html", pageData{Title: "کاربر جدید", CSRF: a.csrfForRequest(w, r), Error: "ثبت کاربر انجام نشد."})
		return
	}
	http.Redirect(w, r, "/?notice=created", http.StatusSeeOther)
}

func (a *App) toggleUser(w http.ResponseWriter, r *http.Request) {
	if !a.validCSRF(r) {
		http.Error(w, "درخواست نامعتبر است", http.StatusForbidden)
		return
	}
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	users, err := a.db.ListUsers()
	if err != nil {
		http.Error(w, "خطای خواندن اطلاعات", http.StatusInternalServerError)
		return
	}
	for _, u := range users {
		if u.ID == id {
			if err := a.db.SetSuspended(id, !u.Suspended); err != nil {
				if errors.Is(err, store.ErrNotFound) {
					http.NotFound(w, r)
					return
				}
				http.Error(w, "به‌روزرسانی انجام نشد", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, "/?notice=updated", http.StatusSeeOther)
			return
		}
	}
	http.NotFound(w, r)
}

func (a *App) updateMaxConnections(w http.ResponseWriter, r *http.Request) {
	if !a.validCSRF(r) {
		http.Error(w, "درخواست نامعتبر است", http.StatusForbidden)
		return
	}
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	limit, err := strconv.Atoi(strings.TrimSpace(r.FormValue("max_connections")))
	if err != nil || limit < 1 || limit > store.MaxAllowedConnections {
		http.Error(w, "حداکثر اتصال هم‌زمان باید عددی بین ۱ تا ۱۰۰۰ باشد.", http.StatusBadRequest)
		return
	}
	if err := a.db.UpdateMaxConnections(id, limit); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "به‌روزرسانی سقف اتصال انجام نشد", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/?notice=connections", http.StatusSeeOther)
}

func selectedVPNProtocols(r *http.Request) int {
	protocols := 0
	if r.FormValue("vpn_reality_tcp") == "on" {
		protocols |= store.VPNProtocolRealityTCP
	}
	if r.FormValue("vpn_reality_grpc") == "on" {
		protocols |= store.VPNProtocolRealityGRPC
	}
	return protocols
}

func (a *App) updateVPNProtocols(w http.ResponseWriter, r *http.Request) {
	if !a.validCSRF(r) {
		http.Error(w, "درخواست نامعتبر است", http.StatusForbidden)
		return
	}
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	protocols := selectedVPNProtocols(r)
	if protocols == 0 {
		http.Error(w, "برای VPN دست‌کم یکی از پروتکل‌های REALITY را انتخاب کنید.", http.StatusBadRequest)
		return
	}
	if err := a.db.UpdateVPNProtocols(id, protocols); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "به‌روزرسانی پروتکل VPN انجام نشد", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/?notice=protocols", http.StatusSeeOther)
}

func (a *App) deleteUser(w http.ResponseWriter, r *http.Request) {
	if !a.validCSRF(r) {
		http.Error(w, "درخواست نامعتبر است", http.StatusForbidden)
		return
	}
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := a.db.DeleteUser(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "حذف انجام نشد", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/?notice=updated", http.StatusSeeOther)
}
