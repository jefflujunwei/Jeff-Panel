package panel_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sun-panel/api/api_v1/middleware"
	"sun-panel/global"
	"sun-panel/initialize/database"
	"sun-panel/lib/cache"
	"sun-panel/lib/secretseal"
	"sun-panel/models"
	panelRouter "sun-panel/router/panel"
	systemRouter "sun-panel/router/system"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type apiEnvelope struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func setupChromeTestEnv(t *testing.T) (*gin.Engine, string, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	tmpDir := t.TempDir()
	secretseal.SetKeyDirForTest(tmpDir)
	t.Cleanup(func() { secretseal.SetKeyDirForTest("") })

	dbPath := filepath.Join(tmpDir, "test.db")
	db, err := database.DbInit(&database.SQLiteConfig{Filename: dbPath})
	if err != nil {
		t.Fatalf("DbInit: %v", err)
	}
	if err := database.CreateDatabase(database.SQLITE, db); err != nil {
		t.Fatalf("CreateDatabase: %v", err)
	}

	origDB := global.Db
	origCUserToken := global.CUserToken
	origUserToken := global.UserToken
	t.Cleanup(func() {
		_ = database.CloseDatabase(db)
		global.Db = origDB
		global.CUserToken = origCUserToken
		global.UserToken = origUserToken
	})

	global.Db = db
	global.CUserToken = cache.NewGoCache[string](time.Hour, time.Minute)
	global.UserToken = cache.NewGoCache[models.User](time.Hour, time.Minute)

	admin := models.User{
		Username: "admin",
		Name:     "Admin",
		Role:     1,
		Status:   1,
		Token:    "btoken_admin",
	}
	member := models.User{
		Username: "member",
		Name:     "Member",
		Role:     2,
		Status:   1,
		Token:    "btoken_member",
	}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatalf("create admin: %v", err)
	}
	if err := db.Create(&member).Error; err != nil {
		t.Fatalf("create member: %v", err)
	}

	adminTok := "ctoken_admin"
	memberTok := "ctoken_member"
	global.CUserToken.SetDefault(adminTok, middleware.EncodeSessionValue(admin.Token, time.Now()))
	global.UserToken.SetDefault(admin.Token, admin)
	global.CUserToken.SetDefault(memberTok, middleware.EncodeSessionValue(member.Token, time.Now()))
	global.UserToken.SetDefault(member.Token, member)

	r := gin.New()
	apiGroup := r.Group("/api")
	systemRouter.InitChrome(apiGroup)
	panelRouter.InitChrome(apiGroup)

	return r, adminTok, memberTok
}

func doChromeReq(t *testing.T, r *gin.Engine, method, path, token string, body any) (*httptest.ResponseRecorder, apiEnvelope) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("token", token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	var env apiEnvelope
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatalf("%s %s non-JSON body %q: %v", method, path, w.Body.String(), err)
	}
	return w, env
}

func TestCloudBrowserAdminCRUDRevealAndRuntimeIsolation(t *testing.T) {
	const gwSecret = "jfc_live_secret_0123456789abcdef012345"
	openReady := false
	lastSleepUser := ""
	lastKeepAliveMin := -1

	mockGW := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+gwSecret {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized","message":"bad token"}`))
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/health":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true, "version": "0.4.3", "brandName": "Jeff-Chrome", "driver": "selkies", "poolEnabled": true, "state": "SLEEPING",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/whoami":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true, "version": "0.4.3", "driver": "selkies", "singleTabMode": true, "defaultUiMode": "immersive",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/status":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"state": "READY", "activeWs": 1, "idleTimeoutSec": 600, "sleepInSec": 500, "singleTabMode": true,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/open":
			if !openReady {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"error":"browser_not_ready","message":"sleeping"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": true, "state": "READY", "url": "https://www.google.com", "singleTabMode": true,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tickets":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ticket": "tk_abc", "expiresIn": 30, "state": "WAKING", "launchPath": "/launch?ticket=tk_abc", "singleTabMode": true, "uiMode": "immersive",
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sleep":
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			lastSleepUser, _ = req["userId"].(string)
			_ = json.NewEncoder(w).Encode(map[string]any{"state": "SLEEPING"})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/keepalive":
			var req map[string]any
			_ = json.NewDecoder(r.Body).Decode(&req)
			if v, ok := req["minutes"].(float64); ok {
				lastKeepAliveMin = int(v)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"keepAliveUntil": int64(1800003600)})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockGW.Close()

	r, adminTok, memberTok := setupChromeTestEnv(t)

	// 1. Unauthenticated / public visitor must get code 1000 and Cache-Control: no-store
	wUnauth, envUnauth := doChromeReq(t, r, http.MethodGet, "/api/chrome/instances", "", nil)
	if envUnauth.Code != 1000 {
		t.Fatalf("unauth /api/chrome/instances code=%d, want 1000", envUnauth.Code)
	}
	if !strings.Contains(wUnauth.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("expected no-store header, got %q", wUnauth.Header().Get("Cache-Control"))
	}

	// 2. Non-admin member cannot access /api/system/chrome/*
	_, envNoAdmin := doChromeReq(t, r, http.MethodGet, "/api/system/chrome/instances", memberTok, nil)
	if envNoAdmin.Code == 0 {
		t.Fatal("expected regular user to be denied /api/system/chrome/instances")
	}

	// 3. Test-draft succeeds with allowLoopback=true
	_, envDraft := doChromeReq(t, r, http.MethodPost, "/api/system/chrome/test-draft", adminTok, map[string]any{
		"publicUrl":     "https://chrome.example.com",
		"internalUrl":   mockGW.URL,
		"apiSecret":     gwSecret,
		"allowLoopback": true,
	})
	if envDraft.Code != 0 {
		t.Fatalf("test-draft failed: code=%d msg=%s", envDraft.Code, envDraft.Msg)
	}

	// 4. Create instance (admin-only by default: allowUserUse=false)
	_, envCreate := doChromeReq(t, r, http.MethodPost, "/api/system/chrome/instances", adminTok, map[string]any{
		"name":          "LA VPS",
		"regionTag":     "US-LA",
		"publicUrl":     "https://chrome.example.com",
		"internalUrl":   mockGW.URL,
		"apiSecret":     gwSecret,
		"allowLoopback": true,
		"allowUserUse":  false,
	})
	if envCreate.Code != 0 {
		t.Fatalf("create failed: code=%d msg=%s", envCreate.Code, envCreate.Msg)
	}
	var created struct {
		ID           uint   `json:"id"`
		SecretMasked string `json:"secretMasked"`
		IsDefault    bool   `json:"isDefault"`
	}
	_ = json.Unmarshal(envCreate.Data, &created)
	if created.ID == 0 || !created.IsDefault {
		t.Fatalf("unexpected created instance: %+v", created)
	}
	if strings.Contains(string(envCreate.Data), gwSecret) {
		t.Fatal("create response leaked plaintext apiSecret")
	}

	// 5. Admin test saved instance syncs version/driver/singleTabMode
	_, envTest := doChromeReq(t, r, http.MethodPost, fmt.Sprintf("/api/system/chrome/instances/%d/test", created.ID), adminTok, nil)
	if envTest.Code != 0 {
		t.Fatalf("test saved instance failed: code=%d msg=%s", envTest.Code, envTest.Msg)
	}

	// 6. Admin reveal returns plaintext secret with no-store
	wRev, envRev := doChromeReq(t, r, http.MethodPost, fmt.Sprintf("/api/system/chrome/instances/%d/reveal", created.ID), adminTok, nil)
	if envRev.Code != 0 || !strings.Contains(string(envRev.Data), gwSecret) {
		t.Fatalf("reveal failed: code=%d data=%s", envRev.Code, string(envRev.Data))
	}
	if !strings.Contains(wRev.Header().Get("Cache-Control"), "no-store") {
		t.Fatalf("reveal missing no-store header")
	}

	// 7. Security rule: changing control URL without re-entering apiSecret must be rejected
	_, envChangedURL := doChromeReq(t, r, http.MethodPut, fmt.Sprintf("/api/system/chrome/instances/%d", created.ID), adminTok, map[string]any{
		"name":          "LA VPS",
		"publicUrl":     "https://chrome.example.com",
		"internalUrl":   "http://127.0.0.1:19999",
		"allowLoopback": true,
	})
	if envChangedURL.Code == 0 {
		t.Fatal("expected changing internalUrl without re-entering apiSecret to be rejected")
	}

	// 8. Member cannot see or launch instance when allowUserUse=false
	_, envMemberList := doChromeReq(t, r, http.MethodGet, "/api/chrome/instances", memberTok, nil)
	if envMemberList.Code != 0 || strings.Contains(string(envMemberList.Data), "LA VPS") {
		t.Fatalf("expected member list to hide admin-only instance, got %s", string(envMemberList.Data))
	}
	_, envMemberLaunch := doChromeReq(t, r, http.MethodPost, fmt.Sprintf("/api/chrome/instances/%d/launch", created.ID), memberTok, map[string]any{
		"targetUrl": "https://www.google.com",
	})
	if envMemberLaunch.Code == 0 {
		t.Fatal("expected member launch to be denied when allowUserUse=false")
	}

	// 9. Admin runtime list strips internalUrl & secret masks
	_, envAdminRuntime := doChromeReq(t, r, http.MethodGet, "/api/chrome/instances", adminTok, nil)
	if envAdminRuntime.Code != 0 {
		t.Fatalf("admin runtime instances failed: %+v", envAdminRuntime)
	}
	if strings.Contains(string(envAdminRuntime.Data), mockGW.URL) || strings.Contains(string(envAdminRuntime.Data), "secretMasked") {
		t.Fatalf("runtime instances leaked internalUrl or secret metadata: %s", string(envAdminRuntime.Data))
	}

	// 10. Launch with mode="open" while sleeping falls back transparently to ticket launch
	_, envLaunch1 := doChromeReq(t, r, http.MethodPost, fmt.Sprintf("/api/chrome/instances/%d/launch", created.ID), adminTok, map[string]any{
		"targetUrl": "https://www.google.com",
		"mode":      "open",
	})
	if envLaunch1.Code != 0 {
		t.Fatalf("launch fallback failed: %+v", envLaunch1)
	}
	var l1 struct {
		Reused        bool   `json:"reused"`
		LaunchURL     string `json:"launchUrl"`
		SingleTabMode bool   `json:"singleTabMode"`
	}
	_ = json.Unmarshal(envLaunch1.Data, &l1)
	if l1.Reused || l1.LaunchURL != "https://chrome.example.com/launch?ticket=tk_abc" || !l1.SingleTabMode {
		t.Fatalf("unexpected fallback launch result: %+v", l1)
	}

	// 11. Launch with mode="open" while READY reuses single tab in-place
	openReady = true
	_, envLaunch2 := doChromeReq(t, r, http.MethodPost, fmt.Sprintf("/api/chrome/instances/%d/launch", created.ID), adminTok, map[string]any{
		"targetUrl": "https://www.google.com",
		"mode":      "open",
	})
	var l2 struct {
		Reused bool `json:"reused"`
	}
	_ = json.Unmarshal(envLaunch2.Data, &l2)
	if envLaunch2.Code != 0 || !l2.Reused {
		t.Fatalf("expected in-place single-tab reuse, got code=%d data=%s", envLaunch2.Code, string(envLaunch2.Data))
	}

	// 12. Status, KeepAlive, Sleep
	_, envStatus := doChromeReq(t, r, http.MethodGet, fmt.Sprintf("/api/chrome/instances/%d/status", created.ID), adminTok, nil)
	if envStatus.Code != 0 || !strings.Contains(string(envStatus.Data), `"state":"READY"`) {
		t.Fatalf("status failed: %+v", envStatus)
	}
	_, envKA := doChromeReq(t, r, http.MethodPost, fmt.Sprintf("/api/chrome/instances/%d/keepalive", created.ID), adminTok, map[string]any{"minutes": 60})
	if envKA.Code != 0 || lastKeepAliveMin != 60 {
		t.Fatalf("keepalive failed: code=%d min=%d", envKA.Code, lastKeepAliveMin)
	}
	_, envSleep := doChromeReq(t, r, http.MethodPost, fmt.Sprintf("/api/chrome/instances/%d/sleep", created.ID), adminTok, nil)
	if envSleep.Code != 0 || lastSleepUser == "" {
		t.Fatalf("sleep failed: code=%d user=%q", envSleep.Code, lastSleepUser)
	}

	// 13. Hard delete removes row physically
	_, envDel := doChromeReq(t, r, http.MethodDelete, fmt.Sprintf("/api/system/chrome/instances/%d", created.ID), adminTok, nil)
	if envDel.Code != 0 {
		t.Fatalf("delete failed: %+v", envDel)
	}
	var cnt int64
	global.Db.Unscoped().Model(&models.CloudBrowserInstance{}).Count(&cnt)
	if cnt != 0 {
		t.Fatalf("expected hard delete to erase row, got count=%d", cnt)
	}
}
