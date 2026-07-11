package cmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

var ErrGitLabRateLimited = errors.New("gitlab rate limited")

type GitLabProject struct {
	ID                int64  `json:"id"`
	Name              string `json:"name"`
	PathWithNamespace string `json:"path_with_namespace"`
	WebURL            string `json:"web_url"`
	DefaultBranch     string `json:"default_branch"`
	Archived          bool   `json:"archived"`
}

type GitLabProjectPage struct {
	Items    []GitLabProject
	NextPage int
}

type GitLabClient struct {
	baseURL *url.URL
	token   string
	http    *http.Client
}

func NewGitLabClient(rawURL, token string, client *http.Client) (*GitLabClient, error) {
	baseURL, err := url.Parse(strings.TrimRight(rawURL, "/"))
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" {
		return nil, fmt.Errorf("invalid gitlab base url: %w", err)
	}
	if client == nil {
		return nil, errors.New("gitlab http client is required")
	}
	return &GitLabClient{baseURL: baseURL, token: strings.TrimSpace(token), http: client}, nil
}

func (c *GitLabClient) ListProjects(ctx context.Context, page, perPage int) (GitLabProjectPage, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 100
	}

	endpoint := *c.baseURL
	endpoint.Path = strings.TrimRight(endpoint.Path, "/") + "/api/v4/projects"
	query := endpoint.Query()
	query.Set("page", strconv.Itoa(page))
	query.Set("per_page", strconv.Itoa(perPage))
	query.Set("membership", "true")
	endpoint.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return GitLabProjectPage{}, fmt.Errorf("build gitlab request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set("PRIVATE-TOKEN", c.token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return GitLabProjectPage{}, fmt.Errorf("request gitlab projects: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return GitLabProjectPage{}, fmt.Errorf("%w: retry-after=%s", ErrGitLabRateLimited, resp.Header.Get("Retry-After"))
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return GitLabProjectPage{}, fmt.Errorf("gitlab authorization failed: status=%d", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return GitLabProjectPage{}, fmt.Errorf("gitlab projects status=%d body=%q", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var items []GitLabProject
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&items); err != nil {
		return GitLabProjectPage{}, fmt.Errorf("decode gitlab projects: %w", err)
	}
	nextPage, err := parseGitLabNextPage(resp.Header.Get("X-Next-Page"))
	if err != nil {
		return GitLabProjectPage{}, err
	}
	return GitLabProjectPage{Items: items, NextPage: nextPage}, nil
}

func parseGitLabNextPage(value string) (int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	next, err := strconv.Atoi(value)
	if err != nil || next < 1 {
		return 0, fmt.Errorf("invalid gitlab X-Next-Page %q", value)
	}
	return next, nil
}
