package models

import (
	"errors"
	"net/url"
	"strings"
)

// LinkItem represents a service catalog entry.
type LinkItem struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Link      string `json:"link"`
	Category  string `json:"category"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// NormalizeLinkInput validates and normalizes link creation/update fields.
func NormalizeLinkInput(name, rawURL, category string) (string, string, string, error) {
	name = strings.TrimSpace(name)
	rawURL = strings.TrimSpace(rawURL)
	category = strings.TrimSpace(category)
	if name == "" {
		return "", "", "", errors.New("name is required")
	}
	if rawURL == "" {
		return "", "", "", errors.New("link is required")
	}
	if !strings.Contains(rawURL, "://") {
		rawURL = "https://" + rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", "", "", errors.New("invalid link URL")
	}
	if category == "" {
		category = "General"
	}
	return name, u.String(), category, nil
}
