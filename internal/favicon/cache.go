package favicon

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Cache fetches and caches site favicons on disk.
type Cache struct {
	dir    string
	client *http.Client
	mu     sync.Mutex
}

type faviconMeta struct {
	ContentType string `json:"content_type"`
	FetchedAt   int64  `json:"fetched_at"`
	Failed      bool   `json:"failed"`
}

func NewCache(dir string) *Cache {
	_ = os.MkdirAll(dir, 0755)
	return &Cache{
		dir: dir,
		client: &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		},
	}
}

var (
	reLinkTag = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	reAttr    = regexp.MustCompile(`(?is)([a-zA-Z0-9_-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
)

func extractIconURL(base *url.URL, htmlBody []byte) string {
	tags := reLinkTag.FindAllString(string(htmlBody), -1)
	bestHref := ""
	bestScore := -1
	for _, tag := range tags {
		attrs := map[string]string{}
		for _, m := range reAttr.FindAllStringSubmatch(tag, -1) {
			k := strings.ToLower(m[1])
			v := m[2]
			if v == "" {
				v = m[3]
			}
			if v == "" {
				v = m[4]
			}
			attrs[k] = html.UnescapeString(v)
		}
		rel := strings.ToLower(attrs["rel"])
		href := strings.TrimSpace(attrs["href"])
		if href == "" {
			continue
		}
		score := -1
		switch {
		case strings.Contains(rel, "icon") && strings.Contains(strings.ToLower(attrs["type"]), "svg"):
			score = 4
		case rel == "icon" || rel == "shortcut icon":
			score = 3
		case strings.Contains(rel, "apple-touch-icon"):
			score = 2
		case strings.Contains(rel, "icon"):
			score = 1
		}
		if score > bestScore {
			bestScore = score
			bestHref = href
		}
	}
	if bestHref == "" {
		return ""
	}
	ref, err := url.Parse(bestHref)
	if err != nil {
		return ""
	}
	return base.ResolveReference(ref).String()
}

func (fc *Cache) fetchBytes(rawURL string) ([]byte, string, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; CatalogFavicon/1.0)")
	resp, err := fc.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, "", fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil, "", err
	}
	ct := resp.Header.Get("Content-Type")
	return body, ct, nil
}

func looksLikeImage(ct string, body []byte, targetURL string) (string, bool) {
	if len(body) == 0 {
		return "", false
	}
	ctLower := strings.ToLower(strings.Split(ct, ";")[0])
	trimmed := bytes.TrimSpace(body)
	if strings.HasPrefix(ctLower, "text/html") || bytes.HasPrefix(bytes.ToLower(trimmed), []byte("<!doctype")) || bytes.HasPrefix(bytes.ToLower(trimmed), []byte("<html")) {
		return "", false
	}
	if strings.Contains(ctLower, "svg") || bytes.Contains(trimmed[:min(len(trimmed), 256)], []byte("<svg")) {
		return "image/svg+xml", true
	}
	if strings.HasPrefix(ctLower, "image/") {
		return ctLower, true
	}
	if strings.HasSuffix(strings.ToLower(targetURL), ".ico") {
		return "image/x-icon", true
	}
	detected := http.DetectContentType(body)
	if strings.HasPrefix(detected, "image/") {
		return detected, true
	}
	if len(body) >= 4 && body[0] == 0 && body[1] == 0 && body[2] == 1 && body[3] == 0 {
		return "image/x-icon", true
	}
	return "", false
}

func (fc *Cache) cacheKey(origin string) (string, string) {
	sum := sha256.Sum256([]byte(origin))
	h := hex.EncodeToString(sum[:16])
	return filepath.Join(fc.dir, h+".bin"), filepath.Join(fc.dir, h+".json")
}

func (fc *Cache) Get(targetURL string, forceRefresh bool) ([]byte, string, bool) {
	u, err := url.Parse(targetURL)
	if err != nil || u.Host == "" {
		return nil, "", false
	}
	origin := u.Scheme + "://" + u.Host
	binPath, metaPath := fc.cacheKey(origin)

	if !forceRefresh {
		if metaBytes, err := os.ReadFile(metaPath); err == nil {
			var m faviconMeta
			if json.Unmarshal(metaBytes, &m) == nil {
				age := time.Since(time.Unix(m.FetchedAt, 0))
				if !m.Failed && age < 7*24*time.Hour {
					if data, err := os.ReadFile(binPath); err == nil && len(data) > 0 {
						return data, m.ContentType, true
					}
				}
				if m.Failed && age < 1*time.Hour {
					return nil, "", false
				}
			}
		}
	}

	fc.mu.Lock()
	defer fc.mu.Unlock()

	candidates := []string{}
	if body, ct, err := fc.fetchBytes(targetURL); err == nil && strings.Contains(strings.ToLower(ct), "html") {
		if iconURL := extractIconURL(u, body); iconURL != "" {
			candidates = append(candidates, iconURL)
		}
	}
	if targetURL != origin+"/" {
		if body, ct, err := fc.fetchBytes(origin + "/"); err == nil && strings.Contains(strings.ToLower(ct), "html") {
			if iconURL := extractIconURL(u, body); iconURL != "" {
				candidates = append(candidates, iconURL)
			}
		}
	}
	candidates = append(candidates, origin+"/favicon.ico", origin+"/favicon.png", origin+"/favicon.svg")

	for _, cand := range candidates {
		if strings.HasPrefix(cand, "data:image/") {
			continue
		}
		body, ct, err := fc.fetchBytes(cand)
		if err != nil {
			continue
		}
		if imgCT, ok := looksLikeImage(ct, body, cand); ok {
			_ = os.WriteFile(binPath, body, 0644)
			meta, _ := json.Marshal(faviconMeta{ContentType: imgCT, FetchedAt: time.Now().Unix(), Failed: false})
			_ = os.WriteFile(metaPath, meta, 0644)
			return body, imgCT, true
		}
	}

	meta, _ := json.Marshal(faviconMeta{FetchedAt: time.Now().Unix(), Failed: true})
	_ = os.WriteFile(metaPath, meta, 0644)
	return nil, "", false
}

func FallbackMonogramSVG(name, targetURL string) []byte {
	label := strings.TrimSpace(name)
	if label == "" {
		if u, err := url.Parse(targetURL); err == nil {
			label = u.Host
		}
	}
	ch := "?"
	for _, r := range strings.ToUpper(label) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			ch = string(r)
			break
		}
	}
	palette := []string{"#3b82f6", "#10b981", "#8b5cf6", "#f59e0b", "#ec4899", "#06b6d4"}
	sum := sha256.Sum256([]byte(targetURL))
	color := palette[int(sum[0])%len(palette)]
	return []byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="%s"/><text x="32" y="42" text-anchor="middle" font-family="system-ui,sans-serif" font-size="30" font-weight="700" fill="#ffffff">%s</text></svg>`, color, html.EscapeString(ch)))
}
