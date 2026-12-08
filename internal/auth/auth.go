package auth

import (
	"bytes"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type UniAuthClaims struct {
	TokenType string `json:"token_type"`
	jwt.RegisteredClaims
}

// Client verifies UniAuth JWTs via JWKS and refreshes expired access tokens.
type Client struct {
	authURL   string
	mu        sync.RWMutex
	keys      []*rsa.PublicKey
	keysByKID map[string]*rsa.PublicKey
	fetchedAt time.Time
}

func NewClient(authURL string) *Client {
	ac := &Client{
		authURL:   strings.TrimSuffix(strings.TrimSpace(authURL), "/"),
		keysByKID: map[string]*rsa.PublicKey{},
	}
	if ac.authURL != "" {
		_ = ac.refreshJWKS(false)
	}
	return ac
}

func (a *Client) AuthURL() string {
	if a == nil {
		return ""
	}
	return a.authURL
}

func (a *Client) IsEnabled() bool {
	return a != nil && a.authURL != ""
}

func (a *Client) refreshJWKS(force bool) error {
	if a.authURL == "" {
		return errors.New("authURL not configured")
	}
	a.mu.RLock()
	hasKeys := len(a.keys) > 0
	current := time.Since(a.fetchedAt) < 6*time.Hour
	a.mu.RUnlock()
	if hasKeys && current && !force {
		return nil
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.keys) > 0 && time.Since(a.fetchedAt) < 6*time.Hour && !force {
		return nil
	}

	jwksURL := a.authURL + "/.well-known/jwks.json"
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(jwksURL)
	if err != nil {
		log.Printf("jwks fetch failed (%s): %v", jwksURL, err)
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jwks status %d", resp.StatusCode)
	}

	var doc struct {
		Keys []struct {
			Kty string `json:"kty"`
			KID string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return err
	}

	var keys []*rsa.PublicKey
	byKID := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kty != "RSA" || k.N == "" || k.E == "" {
			continue
		}
		nBytes, err1 := base64.RawURLEncoding.DecodeString(k.N)
		eBytes, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil {
			continue
		}
		eInt := 0
		for _, b := range eBytes {
			eInt = eInt<<8 | int(b)
		}
		pub := &rsa.PublicKey{
			N: new(big.Int).SetBytes(nBytes),
			E: eInt,
		}
		keys = append(keys, pub)
		if k.KID != "" {
			byKID[k.KID] = pub
		}
	}
	if len(keys) == 0 {
		return errors.New("no RSA keys in jwks")
	}
	a.keys = keys
	a.keysByKID = byKID
	a.fetchedAt = time.Now()
	return nil
}

func (a *Client) keyFunc(token *jwt.Token) (any, error) {
	if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
		return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
	}
	if err := a.refreshJWKS(false); err != nil && len(a.keys) == 0 {
		return nil, err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if kid, _ := token.Header["kid"].(string); kid != "" {
		if k, ok := a.keysByKID[kid]; ok {
			return k, nil
		}
	}
	if len(a.keys) > 0 {
		return a.keys[0], nil
	}
	return nil, errors.New("no jwks key available")
}

func (a *Client) refreshToken(refreshToken string) (string, time.Time, error) {
	body, _ := json.Marshal(map[string]string{"refresh_token": refreshToken})
	req, err := http.NewRequest(http.MethodPost, a.authURL+"/refresh", bytes.NewReader(body))
	if err != nil {
		return "", time.Time{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", time.Time{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", time.Time{}, fmt.Errorf("refresh status %d", resp.StatusCode)
	}

	var out struct {
		AccessToken  string `json:"access_token"`
		AccessExpiry string `json:"access_expiry"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", time.Time{}, err
	}
	exp, err := time.Parse(time.RFC3339, out.AccessExpiry)
	if err != nil {
		exp = time.Now().Add(15 * time.Minute)
	}
	return out.AccessToken, exp, nil
}

// VerifyRequest checks access_token cookie, Bearer header, or refresh_token cookie.
// If auth is not configured (empty AuthURL), it returns true.
func (a *Client) VerifyRequest(w http.ResponseWriter, r *http.Request) bool {
	if !a.IsEnabled() {
		return true
	}
	parseAccess := func(tok string) bool {
		if tok == "" {
			return false
		}
		claims := &UniAuthClaims{}
		token, err := jwt.ParseWithClaims(tok, claims, a.keyFunc)
		return err == nil && token.Valid && claims.TokenType == "access"
	}

	if c, err := r.Cookie("access_token"); err == nil && parseAccess(c.Value) {
		return true
	}

	if authHdr := r.Header.Get("Authorization"); strings.HasPrefix(authHdr, "Bearer ") {
		if parseAccess(strings.TrimPrefix(authHdr, "Bearer ")) {
			return true
		}
	}

	if rc, err := r.Cookie("refresh_token"); err == nil && rc.Value != "" {
		newTok, exp, err := a.refreshToken(rc.Value)
		if err == nil && parseAccess(newTok) {
			cookieDomain := ""
			host := r.Host
			if idx := strings.Index(host, ":"); idx != -1 {
				host = host[:idx]
			}
			if strings.HasSuffix(host, ".strbagus.com") || host == "strbagus.com" {
				cookieDomain = ".strbagus.com"
			}
			isSecure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
			sameSite := http.SameSiteLaxMode
			if isSecure {
				sameSite = http.SameSiteNoneMode
			}
			http.SetCookie(w, &http.Cookie{
				Name:        "access_token",
				Value:       newTok,
				Path:        "/",
				Domain:      cookieDomain,
				Expires:     exp,
				HttpOnly:    true,
				Secure:      isSecure,
				SameSite:    sameSite,
				Partitioned: isSecure,
			})
			return true
		}
	}
	return false
}

// LoginRedirectURL returns the UniAuth login URL with callback to the current request.
func (a *Client) LoginRedirectURL(r *http.Request) string {
	if !a.IsEnabled() {
		return "/"
	}
	scheme := r.Header.Get("X-Forwarded-Proto")
	if scheme == "" {
		if r.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	host := r.Header.Get("X-Forwarded-Host")
	if host == "" {
		host = r.Host
	}
	if host == "" {
		host = "todo.strbagus.com"
	}
	callback := fmt.Sprintf("%s://%s%s", scheme, host, r.URL.RequestURI())
	return a.authURL + "/?redirect=" + url.QueryEscape(callback)
}

// RequirePage protects HTML pages by redirecting unauthenticated requests to UniAuth.
func (a *Client) RequirePage(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.VerifyRequest(w, r) {
			http.Redirect(w, r, a.LoginRedirectURL(r), http.StatusFound)
			return
		}
		next(w, r)
	}
}

// RequireHTMX protects HTMX endpoints, returning HX-Redirect for HTMX requests or 401 otherwise.
func (a *Client) RequireHTMX(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.VerifyRequest(w, r) {
			if r.Header.Get("HX-Request") == "true" {
				w.Header().Set("HX-Redirect", a.LoginRedirectURL(r))
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// RequireAPI protects JSON API endpoints with 401 JSON.
func (a *Client) RequireAPI(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.VerifyRequest(w, r) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}
