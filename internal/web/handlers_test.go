package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"tunnelhub/internal/store"
)

var csrfPattern = regexp.MustCompile(`name="csrf" value="([a-f0-9]+)"`)

func TestBrowserSetupLoginAndCreateUser(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	bootstrapPath := filepath.Join(dir, "bootstrap-token")
	const bootstrapToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if err := os.WriteFile(bootstrapPath, []byte(bootstrapToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := New(db, bootstrapPath).Handler()

	setupGet := perform(handler, http.MethodGet, "/setup", nil, nil)
	if setupGet.Code != http.StatusOK {
		t.Fatalf("GET /setup status = %d", setupGet.Code)
	}
	csrf := findCSRF(t, setupGet.Body.String())
	csrfCookie := findCookie(t, setupGet, "th_csrf")
	setupForm := url.Values{
		"csrf": {csrf}, "bootstrap": {bootstrapToken}, "username": {"admin"},
		"password": {"a-long-test-password"}, "confirm": {"a-long-test-password"},
	}
	setupPost := perform(handler, http.MethodPost, "/setup", setupForm, []*http.Cookie{csrfCookie})
	if setupPost.Code != http.StatusSeeOther {
		t.Fatalf("POST /setup status=%d body=%s", setupPost.Code, setupPost.Body.String())
	}
	adminName, err := db.AdminName()
	if err != nil || adminName != "admin" {
		t.Fatalf("administrator not stored: name=%q err=%v", adminName, err)
	}
	if _, err := os.Stat(bootstrapPath); !os.IsNotExist(err) {
		t.Fatal("bootstrap token file was not removed after setup")
	}

	loginGet := perform(handler, http.MethodGet, "/login", nil, []*http.Cookie{csrfCookie})
	csrf = findCSRF(t, loginGet.Body.String())
	loginForm := url.Values{"csrf": {csrf}, "username": {"admin"}, "password": {"a-long-test-password"}}
	loginPost := perform(handler, http.MethodPost, "/login", loginForm, []*http.Cookie{csrfCookie})
	if loginPost.Code != http.StatusSeeOther {
		t.Fatalf("POST /login status=%d body=%s", loginPost.Code, loginPost.Body.String())
	}
	sessionCookie := findCookie(t, loginPost, "th_session")
	if !sessionCookie.Secure || !sessionCookie.HttpOnly || sessionCookie.SameSite != http.SameSiteNoneMode {
		t.Fatalf("session cookie flags are unsafe: %+v", sessionCookie)
	}
	csrfCookie = findCookie(t, loginPost, "th_csrf")
	cookies := []*http.Cookie{sessionCookie, csrfCookie}

	dashboard := perform(handler, http.MethodGet, "/", nil, cookies)
	if dashboard.Code != http.StatusOK || !strings.Contains(dashboard.Body.String(), "مدیریت دسترسی‌ها") {
		t.Fatalf("authenticated dashboard failed: status=%d", dashboard.Code)
	}
	newUserPage := perform(handler, http.MethodGet, "/users/new", nil, cookies)
	if newUserPage.Code != http.StatusOK || !strings.Contains(newUserPage.Body.String(), `name="vpn_reality_tcp" checked`) || !strings.Contains(newUserPage.Body.String(), `name="vpn_reality_grpc"`) {
		t.Fatalf("VPN transport choices missing from new-user form: status=%d body=%s", newUserPage.Code, newUserPage.Body.String())
	}
	userForm := url.Values{
		"csrf": {csrfCookie.Value}, "username": {"guest_001"}, "label": {"کاربر آزمایشی"},
		"ssh_enabled": {"on"}, "vpn_enabled": {"on"}, "vpn_reality_tcp": {"on"}, "vpn_reality_grpc": {"on"},
		"quota_gb": {"12"}, "max_connections": {"3"}, "expires_at": {""},
	}
	created := perform(handler, http.MethodPost, "/users", userForm, cookies)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("POST /users status=%d body=%s", created.Code, created.Body.String())
	}
	users, err := db.ListUsers()
	if err != nil || len(users) != 1 || users[0].Username != "guest_001" || !users[0].SSHEnabled || !users[0].VPNEnabled || users[0].VPNProtocols != store.VPNProtocolsAll || users[0].MaxConnections != 3 {
		t.Fatalf("user record not stored as requested: users=%+v err=%v", users, err)
	}
	dashboard = perform(handler, http.MethodGet, "/", nil, cookies)
	if !strings.Contains(dashboard.Body.String(), "حداکثر اتصال هم‌زمان برای guest_001") || !strings.Contains(dashboard.Body.String(), `value="3"`) || !strings.Contains(dashboard.Body.String(), "TCP/RAW") || !strings.Contains(dashboard.Body.String(), "gRPC") {
		t.Fatalf("dashboard does not show the stored connection limit: %s", dashboard.Body.String())
	}
	updateProtocols := perform(handler, http.MethodPost, "/users/1/protocols", url.Values{"csrf": {csrfCookie.Value}, "vpn_reality_grpc": {"on"}}, cookies)
	if updateProtocols.Code != http.StatusSeeOther {
		t.Fatalf("POST protocol update status=%d body=%s", updateProtocols.Code, updateProtocols.Body.String())
	}
	users, err = db.ListUsers()
	if err != nil || len(users) != 1 || users[0].VPNProtocols != store.VPNProtocolRealityGRPC || users[0].VPNRealityTCP || !users[0].VPNRealityGRPC {
		t.Fatalf("protocol update was not persisted: users=%+v err=%v", users, err)
	}
	emptyProtocols := perform(handler, http.MethodPost, "/users/1/protocols", url.Values{"csrf": {csrfCookie.Value}}, cookies)
	if emptyProtocols.Code != http.StatusBadRequest {
		t.Fatalf("empty protocol selection status=%d, want 400", emptyProtocols.Code)
	}
	badProtocolCSRF := perform(handler, http.MethodPost, "/users/1/protocols", url.Values{"csrf": {"invalid-token"}, "vpn_reality_tcp": {"on"}}, cookies)
	if badProtocolCSRF.Code != http.StatusForbidden {
		t.Fatalf("invalid protocol CSRF status=%d, want 403", badProtocolCSRF.Code)
	}
	users, err = db.ListUsers()
	if err != nil || users[0].VPNProtocols != store.VPNProtocolRealityGRPC {
		t.Fatalf("invalid protocol requests changed the stored selection: users=%+v err=%v", users, err)
	}
	updateLimit := perform(handler, http.MethodPost, "/users/"+url.PathEscape("1")+"/connections", url.Values{"csrf": {csrfCookie.Value}, "max_connections": {"5"}}, cookies)
	if updateLimit.Code != http.StatusSeeOther {
		t.Fatalf("POST connection limit update status=%d body=%s", updateLimit.Code, updateLimit.Body.String())
	}
	users, err = db.ListUsers()
	if err != nil || len(users) != 1 || users[0].MaxConnections != 5 {
		t.Fatalf("connection limit update was not persisted: users=%+v err=%v", users, err)
	}
	connectionPath := "/users/1/connections"
	for _, boundary := range []string{"1", "1000"} {
		response := perform(handler, http.MethodPost, connectionPath, url.Values{"csrf": {csrfCookie.Value}, "max_connections": {boundary}}, cookies)
		if response.Code != http.StatusSeeOther {
			t.Fatalf("boundary %s should be accepted, status=%d body=%s", boundary, response.Code, response.Body.String())
		}
	}
	users, err = db.ListUsers()
	if err != nil || len(users) != 1 || users[0].MaxConnections != 1000 {
		t.Fatalf("upper boundary was not persisted: users=%+v err=%v", users, err)
	}
	invalidLimit := perform(handler, http.MethodPost, "/users/1/connections", url.Values{"csrf": {csrfCookie.Value}, "max_connections": {"1001"}}, cookies)
	if invalidLimit.Code != http.StatusBadRequest {
		t.Fatalf("invalid connection limit status=%d, want 400", invalidLimit.Code)
	}
	zeroLimit := perform(handler, http.MethodPost, connectionPath, url.Values{"csrf": {csrfCookie.Value}, "max_connections": {"0"}}, cookies)
	if zeroLimit.Code != http.StatusBadRequest {
		t.Fatalf("zero connection limit status=%d, want 400", zeroLimit.Code)
	}
	badCSRF := perform(handler, http.MethodPost, connectionPath, url.Values{"csrf": {"invalid-token"}, "max_connections": {"2"}}, cookies)
	if badCSRF.Code != http.StatusForbidden {
		t.Fatalf("invalid CSRF token status=%d, want 403", badCSRF.Code)
	}
	users, err = db.ListUsers()
	if err != nil || users[0].VPNProtocols != store.VPNProtocolRealityGRPC {
		t.Fatalf("invalid protocol requests changed the stored selection: users=%+v err=%v", users, err)
	}
	missingVPNProtocol := perform(handler, http.MethodPost, "/users", url.Values{
		"csrf": {csrfCookie.Value}, "username": {"guest_002"}, "label": {"VPN بدون transport"}, "vpn_enabled": {"on"},
	}, cookies)
	if missingVPNProtocol.Code != http.StatusBadRequest {
		t.Fatalf("VPN account without transport status=%d, want 400", missingVPNProtocol.Code)
	}
	users, err = db.ListUsers()
	if err != nil || len(users) != 1 {
		t.Fatalf("invalid VPN account was created: users=%+v err=%v", users, err)
	}

	manifest := perform(handler, http.MethodGet, "/manus-routes.json", nil, nil)
	if manifest.Code != http.StatusOK || !strings.Contains(manifest.Body.String(), `"path":"/users/new"`) {
		t.Fatalf("route manifest response incorrect: status=%d body=%s", manifest.Code, manifest.Body.String())
	}
	anonymous := perform(handler, http.MethodGet, "/", nil, nil)
	if anonymous.Code != http.StatusSeeOther || anonymous.Header().Get("Location") != "/login" {
		t.Fatalf("anonymous dashboard request was not redirected: status=%d location=%q", anonymous.Code, anonymous.Header().Get("Location"))
	}
}

func perform(handler http.Handler, method, path string, form url.Values, cookies []*http.Cookie) *httptest.ResponseRecorder {
	var request *http.Request
	if form != nil {
		request = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		request = httptest.NewRequest(method, path, nil)
	}
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func findCSRF(t *testing.T, html string) string {
	t.Helper()
	match := csrfPattern.FindStringSubmatch(html)
	if len(match) != 2 {
		t.Fatalf("CSRF field missing from HTML: %s", html)
	}
	return match[1]
}

func findCookie(t *testing.T, response *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("cookie %q missing in response", name)
	return nil
}
