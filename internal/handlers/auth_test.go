package handlers_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"todo/internal/auth"
	"todo/internal/database"
	"todo/internal/favicon"
	"todo/internal/handlers"
	"todo/internal/repository"
	"todo/internal/templates"

	"github.com/golang-jwt/jwt/v5"
)

func setupUniAuthTest(t *testing.T) (http.Handler, *rsa.PrivateKey, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	kid := "test-key-1"
	eBytes := big.NewInt(int64(priv.PublicKey.E)).Bytes()
	jwksSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/jwks.json" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"keys": []map[string]string{{
					"kty": "RSA",
					"kid": kid,
					"n":   base64.RawURLEncoding.EncodeToString(priv.PublicKey.N.Bytes()),
					"e":   base64.RawURLEncoding.EncodeToString(eBytes),
				}},
			})
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(jwksSrv.Close)

	db, err := database.InitDB(":memory:")
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(db); err != nil {
		t.Fatalf("migrate db: %v", err)
	}

	repo := repository.NewItemRepo(db)
	linkRepo := repository.NewLinkRepo(db)
	favCache := favicon.NewCache(t.TempDir())
	tmpl, err := templates.ParseTemplates()
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}
	authClient := auth.NewClient(jwksSrv.URL)
	h := handlers.RegisterRoutes(repo, linkRepo, favCache, tmpl, authClient)
	return h, priv, kid
}

func makeAccessToken(t *testing.T, priv *rsa.PrivateKey, kid string) string {
	t.Helper()
	claims := auth.UniAuthClaims{
		TokenType: "access",
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	tok.Header["kid"] = kid
	signed, err := tok.SignedString(priv)
	if err != nil {
		t.Fatalf("sign jwt: %v", err)
	}
	return signed
}

func TestUniAuth_PublicAndProtectedRoutes(t *testing.T) {
	h, priv, kid := setupUniAuthTest(t)

	// 1. Public GET / renders catalog + Sign in with UniAuth card
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Sign in with UniAuth") {
		t.Errorf("expected Sign in with UniAuth card on unauthenticated /")
	}

	// 2. Public GET /api/links succeeds without auth
	req = httptest.NewRequest(http.MethodGet, "/api/links", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /api/links, got %d", rec.Code)
	}

	// 3. Protected GET /manage redirects to UniAuth when unauthenticated
	req = httptest.NewRequest(http.MethodGet, "/manage", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("expected 302 on /manage without auth, got %d", rec.Code)
	}

	// 4. Protected POST /api/links returns 401 without auth
	req = httptest.NewRequest(http.MethodPost, "/api/links", strings.NewReader(`{"name":"Test","link":"https://example.com"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on POST /api/links without auth, got %d", rec.Code)
	}

	// 5. Protected POST /items returns 401 with HX-Redirect for HTMX
	req = httptest.NewRequest(http.MethodPost, "/items", strings.NewReader("title=Task"))
	req.Header.Set("HX-Request", "true")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("HX-Redirect") == "" {
		t.Fatalf("expected 401 + HX-Redirect on POST /items without auth, got %d", rec.Code)
	}

	// 6. Authenticated requests succeed
	token := makeAccessToken(t, priv, kid)
	req = httptest.NewRequest(http.MethodPost, "/api/links", strings.NewReader(`{"name":"Ping","link":"https://ping.strbagus.com","category":"Monitoring"}`))
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on authenticated POST /api/links, got %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/manage", nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on authenticated /manage, got %d", rec.Code)
	}
}
