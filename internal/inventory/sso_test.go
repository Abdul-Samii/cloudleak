package inventory

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/ssocreds"
)

// Intercept every request in memory, including the optional OIDC refresh.
type sessionHTTP struct{ calls []string }

func (h *sessionHTTP) Do(r *http.Request) (*http.Response, error) {
	h.calls = append(h.calls, r.URL.Host)
	var body string
	switch r.URL.Host {
	case "oidc.eu-north-1.amazonaws.com":
		body = `{"accessToken":"new","expiresIn":3600,"refreshToken":"synthetic"}`
	case "portal.sso.eu-north-1.amazonaws.com":
		if r.Header.Get("x-amz-sso_bearer_token") != "new" || r.URL.Query().Get("account_id") != testAccount || r.URL.Query().Get("role_name") != "ReadOnly" {
			return nil, fmt.Errorf("unexpected role request")
		}
		body = `{"roleCredentials":{"accessKeyId":"synthetic","secretAccessKey":"synthetic","sessionToken":"synthetic","expiration":4102444800000}}`
	default:
		return nil, fmt.Errorf("unexpected destination")
	}
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func TestNamedSSO(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path, err := ssocreds.StandardCachedTokenFilepath("demo")
	if err != nil || !strings.HasPrefix(path, home+"/") {
		t.Fatal("cache outside test directory")
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	token := `{"accessToken":"old","expiresAt":"2000-01-01T00:00:00Z","refreshToken":"dummy","clientId":"dummy","clientSecret":"dummy"}`
	if err = os.WriteFile(path, []byte(token), 0600); err != nil {
		t.Fatal(err)
	}
	p := config.SharedConfig{SSOSessionName: "demo", SSOAccountID: testAccount, SSORoleName: "ReadOnly", SSOSession: &config.SSOSession{SSORegion: "eu-north-1", SSOStartURL: "https://example.invalid/start"}}
	h := &sessionHTTP{}
	cfg := aws.Config{Region: "eu-west-3", HTTPClient: h, Retryer: func() aws.Retryer { return aws.NopRetryer{} }}
	if _, err := profileProvider(p, "111111111111", cfg); err == nil {
		t.Fatal("accepted mismatched account")
	}
	mixed := p
	mixed.CredentialProcess = "blocked"
	if _, err := profileProvider(mixed, testAccount, cfg); err == nil {
		t.Fatal("accepted mixed credentials")
	}
	provider, err := profileProvider(p, testAccount, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		c, err := provider.Retrieve(t.Context())
		if err != nil || !c.HasKeys() {
			t.Fatalf("calls %v: %v", h.calls, err)
		}
	}
	if len(h.calls) != 2 {
		t.Fatal(h.calls)
	}
}
