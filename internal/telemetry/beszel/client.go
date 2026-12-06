package beszel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultHTTPTimeout = 15 * time.Second
	defaultStatsType   = "1m"
	defaultStatsLimit  = 15
	defaultSystemsPage = 200
)

// Client talks to a Beszel Hub (PocketBase) over HTTP.
// Credentials are held in memory only; they are never written to inventory or cache.
type Client struct {
	baseURL  string
	email    string
	password string
	http     *http.Client

	mu    sync.Mutex
	token string
}

// Options configures optional Client behavior.
type Options struct {
	HTTPClient *http.Client
}

// NewClient builds a Hub client. baseURL is the Hub root (e.g. https://beszel.example:8090).
func NewClient(baseURL, email, password string, opts Options) (*Client, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("beszel: base URL is required")
	}
	if _, err := url.ParseRequestURI(base); err != nil {
		return nil, fmt.Errorf("beszel: invalid base URL: %w", err)
	}
	email = strings.TrimSpace(email)
	password = strings.TrimSpace(password)
	if email == "" || password == "" {
		return nil, fmt.Errorf("beszel: email and password are required")
	}
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: defaultHTTPTimeout}
	}
	return &Client{
		baseURL:  base,
		email:    email,
		password: password,
		http:     hc,
	}, nil
}

// System is one Beszel systems collection record (fields we need for mapping).
type System struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Host   string `json:"host,omitempty"`
	Status string `json:"status,omitempty"`
}

// StatRecord is one system_stats row (created + nested stats blob).
type StatRecord struct {
	ID      string          `json:"id,omitempty"`
	Created string          `json:"created,omitempty"`
	Type    string          `json:"type,omitempty"`
	System  string          `json:"system,omitempty"`
	Stats   json.RawMessage `json:"stats"`
}

type authResponse struct {
	Token string `json:"token"`
}

type listResponse[T any] struct {
	Page       int `json:"page"`
	PerPage    int `json:"perPage"`
	TotalItems int `json:"totalItems"`
	TotalPages int `json:"totalPages"`
	Items      []T `json:"items"`
}

// Authenticate obtains a PocketBase auth token via auth-with-password.
func (c *Client) Authenticate(ctx context.Context) error {
	body, err := json.Marshal(map[string]string{
		"identity": c.email,
		"password": c.password,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/collections/users/auth-with-password", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("beszel auth: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("beszel auth: HTTP %d: %s", res.StatusCode, trimErrBody(raw))
	}
	var parsed authResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return fmt.Errorf("beszel auth: decode: %w", err)
	}
	if strings.TrimSpace(parsed.Token) == "" {
		return fmt.Errorf("beszel auth: empty token")
	}
	c.mu.Lock()
	c.token = parsed.Token
	c.mu.Unlock()
	return nil
}

// ListSystems returns all systems the authenticated user can see.
func (c *Client) ListSystems(ctx context.Context) ([]System, error) {
	var out []System
	page := 1
	for {
		q := url.Values{}
		q.Set("page", strconv.Itoa(page))
		q.Set("perPage", strconv.Itoa(defaultSystemsPage))
		q.Set("fields", "id,name,host,status")
		q.Set("sort", "name")
		var pageData listResponse[System]
		if err := c.getJSON(ctx, "/api/collections/systems/records?"+q.Encode(), &pageData); err != nil {
			return nil, err
		}
		out = append(out, pageData.Items...)
		if pageData.TotalPages == 0 || page >= pageData.TotalPages || len(pageData.Items) == 0 {
			break
		}
		page++
	}
	return out, nil
}

// StatsQuery selects which system_stats window to fetch.
type StatsQuery struct {
	Type  string // default "1m"
	Limit int    // default 15 (~15m of 1m samples)
}

// FetchSystemStats returns the newest Limit system_stats records for systemID.
func (c *Client) FetchSystemStats(ctx context.Context, systemID string, q StatsQuery) ([]StatRecord, error) {
	systemID = strings.TrimSpace(systemID)
	if systemID == "" {
		return nil, fmt.Errorf("beszel: system id is required")
	}
	typ := strings.TrimSpace(q.Type)
	if typ == "" {
		typ = defaultStatsType
	}
	limit := q.Limit
	if limit <= 0 {
		limit = defaultStatsLimit
	}

	params := url.Values{}
	params.Set("page", "1")
	params.Set("perPage", strconv.Itoa(limit))
	params.Set("sort", "-created")
	params.Set("fields", "id,created,type,system,stats")
	// PocketBase filter: system='…' && type='1m'
	params.Set("filter", fmt.Sprintf("system='%s' && type='%s'", escapeFilter(systemID), escapeFilter(typ)))

	var pageData listResponse[StatRecord]
	if err := c.getJSON(ctx, "/api/collections/system_stats/records?"+params.Encode(), &pageData); err != nil {
		return nil, err
	}
	return pageData.Items, nil
}

func (c *Client) getJSON(ctx context.Context, pathAndQuery string, dest any) error {
	if err := c.ensureAuth(ctx); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+pathAndQuery, nil)
	if err != nil {
		return err
	}
	c.mu.Lock()
	token := c.token
	c.mu.Unlock()
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("beszel request: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))

	if res.StatusCode == http.StatusUnauthorized {
		// One retry after re-auth (expired token).
		if err := c.Authenticate(ctx); err != nil {
			return err
		}
		c.mu.Lock()
		token = c.token
		c.mu.Unlock()
		req2, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+pathAndQuery, nil)
		if err != nil {
			return err
		}
		req2.Header.Set("Authorization", "Bearer "+token)
		req2.Header.Set("Accept", "application/json")
		res2, err := c.http.Do(req2)
		if err != nil {
			return fmt.Errorf("beszel request: %w", err)
		}
		defer res2.Body.Close()
		raw, _ = io.ReadAll(io.LimitReader(res2.Body, 4<<20))
		res = res2
	}

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("beszel HTTP %d: %s", res.StatusCode, trimErrBody(raw))
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("beszel decode: %w", err)
	}
	return nil
}

func (c *Client) ensureAuth(ctx context.Context) error {
	c.mu.Lock()
	has := c.token != ""
	c.mu.Unlock()
	if has {
		return nil
	}
	return c.Authenticate(ctx)
}

func escapeFilter(v string) string {
	return strings.ReplaceAll(v, "'", "\\'")
}

func trimErrBody(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if len(s) > 240 {
		return s[:240] + "…"
	}
	return s
}
