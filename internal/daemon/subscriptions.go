package daemon

import (
	"context"
	"errors"
	"fmt"
	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/node"
	"github.com/chenhg5/linker/internal/profile"
	"github.com/chenhg5/linker/internal/version"
	"gopkg.in/yaml.v3"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// subCache is the cached content of one subscription.
type subCache struct {
	Nodes     []node.Node `yaml:"nodes"`
	Format    string      `yaml:"format,omitempty"`
	UpdatedAt time.Time   `yaml:"updated_at,omitempty"`
	LastError string      `yaml:"last_error,omitempty"`
	// LastErrorCode and LastErrorArgs: which known problem it was.
	LastErrorCode string             `yaml:"last_error_code,omitempty"`
	LastErrorArgs map[string]string  `yaml:"last_error_args,omitempty"`
	Skipped       []node.SkippedItem `yaml:"skipped,omitempty"`
	// LastAttempt is the last fetch, successful or not; Failures counts
	// failed fetches in a row, for backing off (subRetryAfter).
	LastAttempt time.Time `yaml:"last_attempt,omitempty"`
	Failures    int       `yaml:"failures,omitempty"`
	// Usage is the plan's data and expiry (subscription-userinfo), and
	// Suggested the provider's update interval (profile-update-interval).
	Usage     *subUsage `yaml:"usage,omitempty"`
	Suggested string    `yaml:"suggested_interval,omitempty"`
	// Alerted is the plan alert last put in the event log, to note each
	// once.
	Alerted string `yaml:"alerted,omitempty"`
}

func (s *Service) subPath(name string) string {
	return filepath.Join(s.home, "subscriptions", safeName(name)+".yaml")
}

func (s *Service) loadSub(name string) *subCache {
	if c, ok := s.subs[name]; ok {
		return c
	}
	c := &subCache{}
	if b, err := os.ReadFile(s.subPath(name)); err == nil {
		_ = yaml.Unmarshal(b, c)
	}
	// Caches written before errors were scrubbed may hold the URL.
	c.LastError = scrubURLs(c.LastError, s.subURL(name))
	s.subs[name] = c
	return c
}

// subURL is the URL of the named subscription ("" if none).
func (s *Service) subURL(name string) string {
	for _, sub := range s.prof.Subscriptions {
		if sub.Name == name {
			return sub.URL
		}
	}
	return ""
}

func (s *Service) saveSub(name string, c *subCache) error {
	s.subs[name] = c
	b, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.subPath(name)), 0o700); err != nil {
		return err
	}
	s.updateLogSecrets()
	return os.WriteFile(s.subPath(name), b, 0o600)
}

func (s *Service) subNodes(name string) []node.Node { return s.loadSub(name).Nodes }

// Subscriptions lists subscriptions; their URLs are masked (they carry a
// token) unless secrets.
func (s *Service) Subscriptions(secrets bool) []api.SubscriptionInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []api.SubscriptionInfo{}
	for _, sub := range s.prof.Subscriptions {
		c := s.loadSub(sub.Name)
		if !secrets {
			sub.URL = MaskURL(sub.URL)
		}
		info := api.SubscriptionInfo{Subscription: sub, Nodes: len(c.Nodes), LastError: c.LastError, LastErrorCode: c.LastErrorCode, LastErrorArgs: c.LastErrorArgs, Failures: c.Failures}
		if !c.UpdatedAt.IsZero() {
			info.UpdatedAt = c.UpdatedAt.Format(time.RFC3339)
		}
		if !c.LastAttempt.IsZero() {
			info.LastAttempt = c.LastAttempt.Format(time.RFC3339)
		}
		info.Usage = usageInfo(c.Usage, time.Now())
		info.SuggestedInterval = c.Suggested
		out = append(out, info)
	}
	return out
}

// AddSubscription adds a subscription, optionally fetching it right away.
func (s *Service) AddSubscription(ctx context.Context, req api.SubscriptionAdd) (api.Change, error) {
	if req.Name == "" || req.URL == "" {
		return api.Change{}, errorf(api.CodeBadRequest, "", "name and url are required")
	}
	if u, err := url.Parse(req.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return api.Change{}, errorf(api.CodeBadRequest, "", "url must be http or https")
	}
	explicit := req.Interval != ""
	if explicit {
		iv, err := normInterval(req.Interval)
		if err != nil {
			return api.Change{}, err
		}
		req.Interval = iv
	}
	s.mu.Lock()
	for _, sub := range s.prof.Subscriptions {
		if sub.Name == req.Name {
			s.mu.Unlock()
			return api.Change{}, reason(errorf(api.CodeInvalid, "remove it first or pick another name", "subscription %q exists", req.Name), api.ReasonSubExists, "name", req.Name)
		}
	}
	s.mu.Unlock()
	var fetched *subCache
	if req.Update && !req.DryRun {
		c, err := s.fetch(ctx, req.Subscription)
		if err != nil {
			return api.Change{}, subReason(errorf(api.CodeUnavailable, "check the URL; the subscription was not added", "fetch: %v", err), err)
		}
		fetched = c
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if fetched != nil {
		if err := s.saveSub(req.Name, fetched); err != nil {
			return api.Change{}, errorf(api.CodeInternal, "", "%v", err)
		}
	}
	if !explicit {
		// Not given: the provider's suggestion, else a day.
		req.Interval = defaultSubInterval
		if fetched != nil && fetched.Suggested != "" {
			req.Interval = fetched.Suggested
		}
	}
	p := s.prof.Clone()
	p.Subscriptions = append(p.Subscriptions, req.Subscription)
	if req.Group != "" {
		found := false
		for i := range p.Groups {
			if p.Groups[i].Name == req.Group {
				p.Groups[i].Use = append(p.Groups[i].Use, req.Name)
				found = true
			}
		}
		if !found {
			p.Groups = append(p.Groups, profile.Group{Name: req.Group, Type: profile.GroupSelect, Use: []string{req.Name}})
		}
	}
	sm := sum(api.SumSubAdded, "subscription %s added", "name", req.Name)
	if fetched != nil {
		sm = sum(api.SumSubAddedNodes, "subscription %s added with %d node(s)", "name", req.Name, "count", len(fetched.Nodes))
	}
	before := s.prof
	ch, err := s.apply(p, req.DryRun, sm)
	if err == nil && ch.Applied {
		if sel := s.autoPick(before, "subscription added"); sel != nil {
			ch.Selected = sel
			ch.Summary += fmt.Sprintf("; %s now uses %s", sel.Group, sel.Member)
		}
	}
	return ch, err
}

// RemoveSubscription deletes subscriptions and their group references.
func (s *Service) RemoveSubscription(req api.NamesRequest) (api.Change, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	drop := map[string]bool{}
	for _, n := range req.Names {
		drop[n] = true
	}
	p := s.prof.Clone()
	var kept []profile.Subscription
	for _, sub := range p.Subscriptions {
		if !drop[sub.Name] {
			kept = append(kept, sub)
		}
	}
	if len(kept) == len(p.Subscriptions) {
		return api.Change{}, errorf(api.CodeNotFound, "", "no subscription named %s", strings.Join(req.Names, ", "))
	}
	p.Subscriptions = kept
	if drop[strings.TrimPrefix(p.LinesFrom, profile.LinesFromSubscription)] && strings.HasPrefix(p.LinesFrom, profile.LinesFromSubscription) {
		p.LinesFrom = "" // the current subscription is gone: every line again
	}
	for i := range p.Groups {
		var use []string
		for _, u := range p.Groups[i].Use {
			if !drop[u] {
				use = append(use, u)
			}
		}
		p.Groups[i].Use = use
	}
	ch, err := s.apply(p, req.DryRun, sum(api.SumSubsRemoved, "removed subscription(s) %s", "names", strings.Join(req.Names, ", ")))
	if err == nil && !req.DryRun {
		for n := range drop {
			_ = os.Remove(s.subPath(n))
			delete(s.subs, n)
		}
	}
	return ch, err
}

// subscriptionUA asks providers for Clash YAML, which carries the most detail.
var subscriptionUA = "Linker/" + version.Version + " clash.meta"

func (s *Service) fetch(ctx context.Context, sub profile.Subscription) (*subCache, error) {
	body, hdr, err := s.downloadHeader(ctx, sub.URL, s.http)
	if err != nil && s.activeCore().Running() {
		// Retry through Linker's own proxy, for providers blocked locally.
		if host, port, perr := s.listenHostPort(); perr == nil {
			pu := &url.URL{Scheme: "http", Host: net.JoinHostPort(host, strconv.Itoa(port))}
			via := &http.Client{Timeout: s.http.Timeout, Transport: &http.Transport{Proxy: http.ProxyURL(pu)}}
			body, hdr, err = s.downloadHeader(ctx, sub.URL, via)
		}
	}
	if err != nil {
		// Never pass on the URL: it carries the provider's token.
		var st httpStatusError
		if errors.As(err, &st) {
			return nil, &fetchError{subError(err, sub.URL), api.ReasonSubHTTP, map[string]string{"status": strconv.Itoa(st.code)}}
		}
		return nil, &fetchError{subError(err, sub.URL), api.ReasonSubNetwork, nil}
	}
	parsed, err := node.ParseSubscription(body)
	if err != nil {
		return nil, &fetchError{subError(err, sub.URL), api.ReasonSubFormat, nil}
	}
	now := time.Now().UTC()
	c := &subCache{Nodes: node.Dedupe(parsed.Nodes, nil), Format: parsed.Format, UpdatedAt: now, LastAttempt: now, Skipped: parsed.Skipped,
		Suggested: parseUpdateInterval(hdr.Get("Profile-Update-Interval"))}
	if u, ok := parseUserinfo(hdr.Get("Subscription-Userinfo")); ok {
		c.Usage = &u
	}
	return c, nil
}

func (s *Service) download(ctx context.Context, u string, client *http.Client) ([]byte, error) {
	b, _, err := s.downloadHeader(ctx, u, client)
	return b, err
}

// downloadHeader is download that also returns the response headers.
func (s *Service) downloadHeader(ctx context.Context, u string, client *http.Client) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", subscriptionUA)
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, httpStatusError{resp.StatusCode, resp.Status}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	return b, resp.Header, err
}

// UpdateSubscriptions fetches the named subscriptions (all when empty) and
// reloads the core if anything changed.
func (s *Service) UpdateSubscriptions(ctx context.Context, names []string) ([]api.SubscriptionUpdateResult, error) {
	s.mu.Lock()
	var todo []profile.Subscription
	for _, sub := range s.prof.Subscriptions {
		if len(names) == 0 || contains(names, sub.Name) {
			todo = append(todo, sub)
		}
	}
	s.mu.Unlock()
	if len(todo) == 0 {
		return nil, errorf(api.CodeNotFound, "`linker sub list` shows subscriptions", "no matching subscription")
	}
	results := make([]api.SubscriptionUpdateResult, 0, len(todo))
	fetched := map[string]*subCache{}
	for _, sub := range todo {
		c, err := s.fetch(ctx, sub)
		res := api.SubscriptionUpdateResult{Name: sub.Name}
		if err != nil {
			res.Error = err.Error()
			res.ErrorCode, res.ErrorArgs = fetchReason(err)
		} else {
			res.Format, res.Nodes, res.Skipped = c.Format, len(c.Nodes), c.Skipped
			fetched[sub.Name] = c
		}
		results = append(results, res)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, res := range results {
		if c, ok := fetched[res.Name]; ok {
			c.Alerted = s.loadSub(res.Name).Alerted
			if c.Usage != nil {
				if a := subAlert(*c.Usage, time.Now()); a != c.Alerted {
					if a != "" {
						s.eventCode("subscription", subAlertEvent(res.Name, a, *c.Usage))
					}
					c.Alerted = a
				}
			}
			if err := s.saveSub(res.Name, c); err != nil {
				return results, errorf(api.CodeInternal, "", "%v", err)
			}
		} else {
			// Keep the cached nodes; remember the failure for backing off.
			old := s.loadSub(res.Name)
			old.LastError, old.LastErrorCode, old.LastErrorArgs = res.Error, res.ErrorCode, res.ErrorArgs
			old.LastAttempt = time.Now().UTC()
			old.Failures++
			_ = s.saveSub(res.Name, old)
			s.event("subscription", "%s: update failed (%s); still using its %d cached node(s)", res.Name, res.Error, len(old.Nodes))
		}
	}
	if len(fetched) > 0 {
		if _, err := s.apply(s.prof, false, sum(api.SumSubsUpdated, "subscriptions updated")); err != nil {
			return results, err
		}
	}
	return results, nil
}

// AutoUpdate refreshes subscriptions whose interval has elapsed. Call it
// periodically.
func (s *Service) AutoUpdate(ctx context.Context) {
	s.mu.Lock()
	var due []string
	now := time.Now()
	for _, sub := range s.prof.Subscriptions {
		iv, err := time.ParseDuration(sub.Interval)
		if err != nil || iv <= 0 {
			continue
		}
		c := s.loadSub(sub.Name)
		last := c.UpdatedAt
		if c.Failures > 0 && c.LastAttempt.After(last) {
			// Failing: retry 5 min after the last attempt, doubling, at
			// most the interval, instead of every minute.
			last = c.LastAttempt
		}
		if now.Sub(last) >= subRetryAfter(c.Failures, iv) {
			due = append(due, sub.Name)
		}
	}
	s.mu.Unlock()
	if len(due) > 0 {
		_, _ = s.UpdateSubscriptions(ctx, due)
	}
	s.fetchDueRuleSets(ctx)
}
