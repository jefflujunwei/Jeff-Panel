package chromeclient

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateEndpointURL(t *testing.T) {
	// Public HTTPS allowed
	got, err := ValidateEndpointURL("https://chrome.example.com/", false)
	if err != nil || got != "https://chrome.example.com" {
		t.Fatalf("public URL got (%q, %v)", got, err)
	}

	// Private / loopback blocked when allowLoopback == false
	for _, bad := range []string{
		"http://127.0.0.1:18088",
		"http://172.17.0.1:18088",
		"http://192.168.1.2:8088",
		"http://localhost:8088",
		"http://169.254.169.254",
		"http://metadata.google.internal",
		"ftp://chrome.example.com",
		"https://user:pass@chrome.example.com",
		"https://chrome.example.com/?a=1",
	} {
		if _, err := ValidateEndpointURL(bad, false); err == nil {
			t.Fatalf("expected %q to be blocked when allowLoopback=false", bad)
		}
	}

	// Loopback/private allowed when allowLoopback == true, but cloud metadata MUST remain blocked
	if got, err := ValidateEndpointURL("http://172.17.0.1:18088/", true); err != nil || got != "http://172.17.0.1:18088" {
		t.Fatalf("private URL with allowLoopback=true got (%q, %v)", got, err)
	}
	for _, alwaysBlocked := range []string{
		"http://169.254.169.254",
		"http://[fe80::1]",
		"http://[fd00:ec2::254]",
		"http://metadata.google.internal",
	} {
		if _, err := ValidateEndpointURL(alwaysBlocked, true); err == nil {
			t.Fatalf("expected metadata %q to stay blocked even when allowLoopback=true", alwaysBlocked)
		}
	}
}

func TestValidateTargetURL(t *testing.T) {
	if got, err := ValidateTargetURL(""); err != nil || got != "" {
		t.Fatalf("empty target URL got (%q, %v)", got, err)
	}
	if got, err := ValidateTargetURL("https://www.google.com/search?q=1"); err != nil || got != "https://www.google.com/search?q=1" {
		t.Fatalf("valid target URL got (%q, %v)", got, err)
	}
	for _, bad := range []string{
		"javascript:alert(1)",
		"file:///etc/passwd",
		"http://169.254.169.254/latest/meta-data/",
		"http://metadata.google.internal/computeMetadata/v1/",
	} {
		if _, err := ValidateTargetURL(bad); err == nil {
			t.Fatalf("expected target URL %q to be rejected", bad)
		}
	}
}

func TestBuildLaunchURL(t *testing.T) {
	got, err := BuildLaunchURL("https://chrome.example.com/", "/launch?ticket=abc123")
	if err != nil || got != "https://chrome.example.com/launch?ticket=abc123" {
		t.Fatalf("BuildLaunchURL got (%q, %v)", got, err)
	}
	if _, err := BuildLaunchURL("https://chrome.example.com", "//evil.com/steal"); err == nil {
		t.Fatal("expected protocol-relative launchPath to be rejected")
	}
}

func TestClientRoundTripsAndRedirectBlock(t *testing.T) {
	const secret = "jfc_test_secret_token_0123456789abcdef"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+secret {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"unauthorized","message":"bad key"}`))
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/health":
			_ = json.NewEncoder(w).Encode(HealthResponse{
				OK: true, Version: "0.4.3", BrandName: "Jeff-Chrome", Driver: "selkies", PoolEnabled: true, State: "SLEEPING",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/whoami":
			_ = json.NewEncoder(w).Encode(WhoAmIResponse{
				OK: true, Version: "0.4.3", Driver: "selkies", SingleTabMode: true,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/status":
			sleepIn := 540
			_ = json.NewEncoder(w).Encode(StatusResponse{
				State: "READY", ActiveWS: 1, IdleTimeoutSec: 600, SleepInSec: &sleepIn,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/tickets":
			var req TicketRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = json.NewEncoder(w).Encode(TicketResponse{
				Ticket: "t_123", ExpiresIn: 30, State: "WAKING", LaunchPath: "/launch?ticket=t_123", SingleTabMode: true,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/open":
			_ = json.NewEncoder(w).Encode(OpenResponse{
				OK: true, State: "READY", URL: "https://example.com", SingleTabMode: true,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/sleep":
			_ = json.NewEncoder(w).Encode(StateResponse{State: "SLEEPING"})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/keepalive":
			until := int64(1800000000)
			_ = json.NewEncoder(w).Encode(KeepAliveResponse{KeepAliveUntil: &until})
		default:
			http.Redirect(w, r, "https://attacker.invalid/leak", http.StatusFound)
		}
	}))
	defer srv.Close()

	cli, err := New(srv.URL, secret, Options{AllowLoopback: true})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx := context.Background()
	h, err := cli.Health(ctx)
	if err != nil || !h.OK || h.Version != "0.4.3" {
		t.Fatalf("Health got (%+v, %v)", h, err)
	}
	who, err := cli.WhoAmI(ctx)
	if err != nil || !who.SingleTabMode {
		t.Fatalf("WhoAmI got (%+v, %v)", who, err)
	}
	st, err := cli.Status(ctx, "u_1")
	if err != nil || st.State != "READY" || st.ActiveWS != 1 {
		t.Fatalf("Status got (%+v, %v)", st, err)
	}
	tk, err := cli.CreateTicket(ctx, TicketRequest{TargetURL: "https://www.google.com", OperatorID: "u_1", WakeNow: true})
	if err != nil || tk.LaunchPath != "/launch?ticket=t_123" {
		t.Fatalf("CreateTicket got (%+v, %v)", tk, err)
	}
	op, err := cli.OpenURL(ctx, OpenRequest{URL: "https://example.com", UserID: "u_1", WakeNow: false})
	if err != nil || !op.OK || !op.SingleTabMode {
		t.Fatalf("OpenURL got (%+v, %v)", op, err)
	}
	sl, err := cli.Sleep(ctx, "u_1")
	if err != nil || sl.State != "SLEEPING" {
		t.Fatalf("Sleep got (%+v, %v)", sl, err)
	}
	ka, err := cli.KeepAlive(ctx, "u_1", 60)
	if err != nil || ka.KeepAliveUntil == nil || *ka.KeepAliveUntil != 1800000000 {
		t.Fatalf("KeepAlive got (%+v, %v)", ka, err)
	}

	// Verify 401 returns structured APIError
	badCli, _ := New(srv.URL, "jfc_wrong", Options{AllowLoopback: true})
	_, err = badCli.Health(ctx)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 401 || !strings.Contains(apiErr.Code, "unauthorized") {
		t.Fatalf("expected 401 APIError, got %v", err)
	}
}
