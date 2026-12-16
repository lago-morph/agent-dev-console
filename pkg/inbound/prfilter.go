package inbound

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Pull-request path filter of a Worker's GitRepositories (bead adc-eye.1,
// owner 2026-12-16; deliberately narrow, the general input filter is
// adc-dqr.11). Provisional decisions:
// docs/owner-review/2026-12-14-orch/adc-eye.1.md.
//
// A route with Filters forwards a verified webhook delivery only if
//   - it announces a newly opened pull request: GitHub X-GitHub-Event
//     "pull_request" with action "opened", or Bitbucket Cloud X-Event-Key
//     "pullrequest:created";
//   - of a repository listed in Filters (matched on the git remote URL);
//   - and that repository's Path is "" or the pull request changes a file at
//     or below Path. The changed files are listed from the provider API with
//     the repository's credential: GitHub GET
//     /repos/{owner}/{repo}/pulls/{n}/files, Bitbucket Cloud GET
//     /2.0/repositories/{workspace}/{slug}/pullrequests/{id}/diffstat.
//
// The Bitbucket Cloud parts are NOT tested against a live Bitbucket endpoint
// (only against a stub built from Atlassian's documentation and API spec).

// The providers of PRFilter.
const (
	ProviderGitHub    = "github"
	ProviderBitbucket = "bitbucket" // Bitbucket Cloud only
)

// The reasons a filtered delivery is not forwarded (FilterDecision.Reason).
const (
	FilterReasonEvent      = "not_pull_request_opened"
	FilterReasonRepository = "repository_not_listed"
	FilterReasonNoFile     = "no_file_under_path"
)

// PRFilter evaluates the Filters of a route. The zero value is ready to use.
type PRFilter struct {
	// Client calls the provider API; nil = a client with a 10 s timeout.
	Client *http.Client
	// APIBase returns the API base URL of a provider for a GitRepository
	// URL; nil = DefaultAPIBase. Tests point it at a stub.
	APIBase func(provider, repoURL string) (string, error)
}

// FilterDecision is the result of PRFilter.Decide.
type FilterDecision struct {
	Forward bool
	// Reason is one of the FilterReason constants when Forward is false.
	Reason string
	// Repository is the GitRepository the delivery matched, if any.
	Repository string
}

// pullRequest is what Decide needs from a delivery.
type pullRequest struct {
	provider string
	number   int
	repoURLs []string // normalised candidate URLs of the repository
}

// maxAPIBody bounds one provider API response.
const maxAPIBody = 16 << 20

// Decide reports whether a delivery (headers h, verified raw body) passes
// filters. An error means the changed files could not be listed (the
// delivery is then neither forwarded nor acknowledged as filtered).
func (f PRFilter) Decide(ctx context.Context, filters []RepoFilter, h http.Header, body []byte, secret func(SecretKey) ([]byte, bool)) (FilterDecision, error) {
	pr, ok := parsePullRequest(h, body)
	if !ok {
		return FilterDecision{Reason: FilterReasonEvent}, nil
	}
	var match *RepoFilter
	for i := range filters {
		u := normalRepoURL(filters[i].URL)
		for _, c := range pr.repoURLs {
			if u != "" && u == c {
				match = &filters[i]
			}
		}
		if match != nil {
			break
		}
	}
	if match == nil {
		return FilterDecision{Reason: FilterReasonRepository}, nil
	}
	d := FilterDecision{Repository: match.GitRepository}
	if match.Path == "" {
		d.Forward = true
		return d, nil
	}
	auth, err := authHeader(match.Auth, secret)
	if err != nil {
		return d, err
	}
	apiBase := f.APIBase
	if apiBase == nil {
		apiBase = DefaultAPIBase
	}
	base, err := apiBase(pr.provider, match.URL)
	if err != nil {
		return d, err
	}
	owner, repo, err := ownerRepo(match.URL)
	if err != nil {
		return d, err
	}
	under := func(p string) bool { return p != "" && pathUnder(p, match.Path) }
	client := f.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	c := apiClient{client: onAPIHost(client, base), auth: auth}
	var found bool
	switch pr.provider {
	case ProviderGitHub:
		found, err = c.githubFiles(ctx, base, owner, repo, pr.number, under)
	case ProviderBitbucket:
		found, err = c.bitbucketFiles(ctx, base, owner, repo, pr.number, under)
	}
	if err != nil {
		return d, err
	}
	if !found {
		d.Reason = FilterReasonNoFile
		return d, nil
	}
	d.Forward = true
	return d, nil
}

// parsePullRequest recognises a newly opened pull request. GitHub: header
// X-GitHub-Event "pull_request", body action "opened", number, repository
// html_url / clone_url. Bitbucket Cloud (not tested live): header
// X-Event-Key "pullrequest:created", body pullrequest.id, repository
// links.html.href / full_name (bitbucket.org).
func parsePullRequest(h http.Header, body []byte) (pullRequest, bool) {
	if ev := h.Get("X-GitHub-Event"); ev != "" {
		if ev != "pull_request" {
			return pullRequest{}, false
		}
		var p struct {
			Action     string `json:"action"`
			Number     int    `json:"number"`
			Repository struct {
				HTMLURL  string `json:"html_url"`
				CloneURL string `json:"clone_url"`
			} `json:"repository"`
		}
		if json.Unmarshal(body, &p) != nil || p.Action != "opened" || p.Number <= 0 {
			return pullRequest{}, false
		}
		return pullRequest{provider: ProviderGitHub, number: p.Number,
			repoURLs: normalAll(p.Repository.HTMLURL, p.Repository.CloneURL)}, true
	}
	if ev := h.Get("X-Event-Key"); ev != "" {
		if ev != "pullrequest:created" {
			return pullRequest{}, false
		}
		var p struct {
			PullRequest struct {
				ID int `json:"id"`
			} `json:"pullrequest"`
			Repository struct {
				FullName string `json:"full_name"`
				Links    struct {
					HTML struct {
						Href string `json:"href"`
					} `json:"html"`
				} `json:"links"`
			} `json:"repository"`
		}
		if json.Unmarshal(body, &p) != nil || p.PullRequest.ID <= 0 {
			return pullRequest{}, false
		}
		var full string
		if p.Repository.FullName != "" {
			full = "https://bitbucket.org/" + p.Repository.FullName
		}
		return pullRequest{provider: ProviderBitbucket, number: p.PullRequest.ID,
			repoURLs: normalAll(p.Repository.Links.HTML.Href, full)}, true
	}
	return pullRequest{}, false
}

func normalAll(urls ...string) []string {
	var out []string
	for _, u := range urls {
		if n := normalRepoURL(u); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// normalRepoURL is the comparable form of a repository URL: https only,
// host and path lower-cased, no user info, no trailing "/" or ".git"; "" if
// u is not such a URL.
func normalRepoURL(u string) string {
	p, err := url.Parse(strings.TrimSpace(u))
	if err != nil || p.Scheme != "https" || p.Host == "" {
		return ""
	}
	path := strings.TrimSuffix(strings.TrimSuffix(p.Path, "/"), ".git")
	if path == "" {
		return ""
	}
	return strings.ToLower("https://" + p.Host + path)
}

// ownerRepo returns the two path segments of a GitHub or Bitbucket Cloud
// repository URL (owner / repo, workspace / slug).
func ownerRepo(repoURL string) (string, string, error) {
	p, err := url.Parse(repoURL)
	if err != nil {
		return "", "", fmt.Errorf("repository URL: %w", err)
	}
	segs := strings.Split(strings.Trim(strings.TrimSuffix(p.Path, ".git"), "/"), "/")
	if len(segs) != 2 || segs[0] == "" || segs[1] == "" {
		return "", "", fmt.Errorf("repository URL %q is not https://<host>/<owner>/<repository>", repoURL)
	}
	return segs[0], segs[1], nil
}

// DefaultAPIBase derives the provider API from the git remote: GitHub
// github.com → https://api.github.com, another host (GitHub Enterprise
// Server) → https://<host>/api/v3; Bitbucket Cloud bitbucket.org →
// https://api.bitbucket.org/2.0 (other hosts are not supported).
func DefaultAPIBase(provider, repoURL string) (string, error) {
	p, err := url.Parse(repoURL)
	if err != nil || p.Host == "" {
		return "", fmt.Errorf("repository URL %q has no host", repoURL)
	}
	host := strings.ToLower(p.Host)
	switch provider {
	case ProviderGitHub:
		if host == "github.com" {
			return "https://api.github.com", nil
		}
		return "https://" + host + "/api/v3", nil
	case ProviderBitbucket:
		if host == "bitbucket.org" {
			return "https://api.bitbucket.org/2.0", nil
		}
		return "", fmt.Errorf("repository host %q is not Bitbucket Cloud (bitbucket.org)", host)
	}
	return "", fmt.Errorf("unknown provider %q", provider)
}

// pathUnder reports whether file is dir or below it, segment-wise.
func pathUnder(file, dir string) bool {
	file = strings.TrimPrefix(file, "/")
	return file == dir || strings.HasPrefix(file, dir+"/")
}

// authHeader builds the API Authorization (or custom) header from the
// repository credential. The git token usernames x-token-auth (Bitbucket
// Cloud access tokens) and x-access-token (GitHub) are sent as Bearer, which
// is how both APIs take those tokens; another basic username is sent as
// Basic; header uses headerName and format.
func authHeader(a *RepoAuth, secret func(SecretKey) ([]byte, bool)) (http.Header, error) {
	h := http.Header{}
	if a == nil {
		return h, nil
	}
	v, ok := secret(a.Credential)
	if !ok || len(v) == 0 {
		return nil, fmt.Errorf("credential %s/%s of the repository is not available", a.Credential.Secret, a.Credential.Key)
	}
	val := strings.TrimSpace(string(v))
	switch a.Scheme {
	case "bearer":
		h.Set("Authorization", "Bearer "+val)
	case "basic":
		if a.Username == "x-token-auth" || a.Username == "x-access-token" {
			h.Set("Authorization", "Bearer "+val)
		} else {
			h.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(a.Username+":"+val)))
		}
	case "header":
		format := a.Format
		if format == "" {
			format = "{{value}}"
		}
		h.Set(a.HeaderName, strings.Replace(format, "{{value}}", val, 1))
	default:
		return nil, fmt.Errorf("unknown credential scheme %q", a.Scheme)
	}
	return h, nil
}

// onAPIHost returns a copy of client that follows a redirect only on the
// scheme and host of the API base: the repository credential stays on the
// provider API (Go drops Authorization on a redirect to another host, but not
// a custom credential header, and it follows https to http).
func onAPIHost(client *http.Client, base string) *http.Client {
	c := *client
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		b, err := url.Parse(base)
		if err != nil {
			return err
		}
		if req.URL.Scheme != b.Scheme || !strings.EqualFold(req.URL.Host, b.Host) {
			return fmt.Errorf("redirect to %s://%s is not on the API host", req.URL.Scheme, req.URL.Host)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &c
}

type apiClient struct {
	client *http.Client
	auth   http.Header
}

// get fetches u as JSON into v.
func (c apiClient) get(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	for k, vs := range c.auth {
		req.Header[k] = vs
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "adc-inbound-proxy")
	res, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, maxAPIBody))
		return fmt.Errorf("GET %s: status %d", redact(u), res.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxAPIBody)).Decode(v); err != nil {
		return fmt.Errorf("GET %s: %w", redact(u), err)
	}
	return nil
}

// redact drops the query (never a credential, but keeps logs short).
func redact(u string) string {
	s, _, _ := strings.Cut(u, "?")
	return s
}

// githubFiles pages through GET /repos/{owner}/{repo}/pulls/{n}/files (100
// per page; GitHub returns at most 3000 files) until one file is under the
// path.
func (c apiClient) githubFiles(ctx context.Context, base, owner, repo string, n int, under func(string) bool) (bool, error) {
	const perPage, maxPages = 100, 30
	for page := 1; page <= maxPages; page++ {
		u := fmt.Sprintf("%s/repos/%s/%s/pulls/%d/files?per_page=%d&page=%d",
			strings.TrimSuffix(base, "/"), url.PathEscape(owner), url.PathEscape(repo), n, perPage, page)
		var files []struct {
			Filename         string `json:"filename"`
			PreviousFilename string `json:"previous_filename"`
		}
		if err := c.get(ctx, u, &files); err != nil {
			return false, err
		}
		for _, f := range files {
			if under(f.Filename) || under(f.PreviousFilename) {
				return true, nil
			}
		}
		if len(files) < perPage {
			return false, nil
		}
	}
	return false, nil
}

// bitbucketFiles pages through Bitbucket Cloud GET
// /repositories/{workspace}/{slug}/pullrequests/{id}/diffstat (which
// redirects to the repository diffstat of the pull request's commits),
// following "next" links on the API host only, until one file is under the
// path. NOT tested against a live Bitbucket endpoint.
func (c apiClient) bitbucketFiles(ctx context.Context, base, workspace, slug string, id int, under func(string) bool) (bool, error) {
	const maxPages = 50
	b, err := url.Parse(base)
	if err != nil {
		return false, err
	}
	u := fmt.Sprintf("%s/repositories/%s/%s/pullrequests/%s/diffstat",
		strings.TrimSuffix(base, "/"), url.PathEscape(workspace), url.PathEscape(slug), strconv.Itoa(id))
	for range maxPages {
		var page struct {
			Values []struct {
				New *struct {
					Path string `json:"path"`
				} `json:"new"`
				Old *struct {
					Path string `json:"path"`
				} `json:"old"`
			} `json:"values"`
			Next string `json:"next"`
		}
		if err := c.get(ctx, u, &page); err != nil {
			return false, err
		}
		for _, v := range page.Values {
			if (v.New != nil && under(v.New.Path)) || (v.Old != nil && under(v.Old.Path)) {
				return true, nil
			}
		}
		if page.Next == "" {
			return false, nil
		}
		n, err := url.Parse(page.Next)
		if err != nil || n.Scheme != b.Scheme || n.Host != b.Host {
			return false, errors.New("bitbucket diffstat: next page is not on the API host")
		}
		u = page.Next
	}
	return false, nil
}
