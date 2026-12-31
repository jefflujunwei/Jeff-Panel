package panel

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sun-panel/models"
	"testing"
)

func TestSelfAppSeedCRUDIDORAndProbe(t *testing.T) {
	db, _ := setupPanelTestEnv(t)
	if err := db.AutoMigrate(&models.SelfApp{}); err != nil {
		t.Fatalf("automigrate self_app failed: %v", err)
	}

	u1 := models.User{Username: "owner", Name: "Owner", Status: 1, Role: 1}
	u2 := models.User{Username: "other", Name: "Other", Status: 1, Role: 2}
	db.Create(&u1)
	db.Create(&u2)

	api := SelfApp{}
	r1 := newTestRouterWithUser(u1)
	r1.POST("/list", api.GetList)
	r1.POST("/edit", api.Edit)
	r1.POST("/deletes", api.Deletes)
	r1.POST("/sort", api.SaveSort)
	r1.POST("/probe", api.Probe)

	// 1. First list auto-seeds default self apps
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/list", nil)
	r1.ServeHTTP(w, req)
	var listResp struct {
		Code int `json:"code"`
		Data struct {
			List []models.SelfApp `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal listResp: %v", err)
	}
	if listResp.Code != 0 || len(listResp.Data.List) < 10 {
		t.Fatalf("expected default seeded self apps, got code=%d len=%d", listResp.Code, len(listResp.Data.List))
	}
	firstApp := listResp.Data.List[0]
	if firstApp.DomainUrl != "https://www.daoyaotu.cn" {
		t.Fatalf("expected first seeded app to be https://www.daoyaotu.cn, got %q", firstApp.DomainUrl)
	}

	// 2. IDOR protection: u2 cannot edit u1's app
	r2 := newTestRouterWithUser(u2)
	r2.POST("/edit", api.Edit)
	attackBody, _ := json.Marshal(map[string]any{
		"id":    firstApp.ID,
		"title": "Tampered",
	})
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/edit", bytes.NewReader(attackBody))
	req2.Header.Set("Content-Type", "application/json")
	r2.ServeHTTP(w2, req2)
	var attackResp struct {
		Code int `json:"code"`
	}
	_ = json.Unmarshal(w2.Body.Bytes(), &attackResp)
	if attackResp.Code == 0 {
		t.Fatalf("expected IDOR edit to fail")
	}

	// 3. Reject unsafe javascript: URL
	badBody, _ := json.Marshal(map[string]any{
		"title":     "Bad",
		"domainUrl": "javascript:alert(1)",
	})
	wBad := httptest.NewRecorder()
	reqBad := httptest.NewRequest(http.MethodPost, "/edit", bytes.NewReader(badBody))
	reqBad.Header.Set("Content-Type", "application/json")
	r1.ServeHTTP(wBad, reqBad)
	var badResp struct {
		Code int `json:"code"`
	}
	_ = json.Unmarshal(wBad.Body.Bytes(), &badResp)
	if badResp.Code == 0 {
		t.Fatalf("expected javascript: domainUrl to be rejected")
	}

	// 4. Probe uses stored app URLs with mocked HTTP client
	prevFactory := selfAppProbeHTTPClientFactory
	selfAppProbeHTTPClientFactory = func() *http.Client {
		return &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				status := http.StatusOK
				if strings.Contains(req.URL.Host, "bi.daoyaotu.cn") {
					status = http.StatusServiceUnavailable
				}
				return &http.Response{
					StatusCode: status,
					Body:       io.NopCloser(strings.NewReader(`{"status":"ok"}`)),
					Header:     make(http.Header),
				}, nil
			}),
		}
	}
	t.Cleanup(func() { selfAppProbeHTTPClientFactory = prevFactory })

	wProbe := httptest.NewRecorder()
	reqProbe := httptest.NewRequest(http.MethodPost, "/probe", bytes.NewReader([]byte(`{}`)))
	reqProbe.Header.Set("Content-Type", "application/json")
	r1.ServeHTTP(wProbe, reqProbe)
	var probeResp struct {
		Code int `json:"code"`
		Data struct {
			List []selfAppProbeResult `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(wProbe.Body.Bytes(), &probeResp); err != nil {
		t.Fatalf("unmarshal probeResp: %v", err)
	}
	expectedProbed := 0
	for _, app := range listResp.Data.List {
		if strings.TrimSpace(app.DomainUrl) != "" || strings.TrimSpace(app.HealthUrl) != "" {
			expectedProbed++
		}
	}
	if probeResp.Code != 0 || len(probeResp.Data.List) != expectedProbed || expectedProbed < 3 {
		t.Fatalf("expected %d probed online apps, got code=%d len=%d", expectedProbed, probeResp.Code, len(probeResp.Data.List))
	}
	onlineCount := 0
	for _, item := range probeResp.Data.List {
		if item.Online {
			onlineCount++
		}
	}
	if onlineCount != expectedProbed-1 {
		t.Fatalf("expected %d online and 1 503 offline, got online=%d", expectedProbed-1, onlineCount)
	}
}
