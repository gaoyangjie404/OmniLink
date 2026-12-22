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
		if !secrets && sub.URL != "" {
			sub.URL = MaskURL(sub.URL)
		}
		info := api.SubscriptionInfo{Subscription: sub, Active: sub.Name == s.prof.ActiveSubscription && sub.Name != "", Nodes: len(c.Nodes), LastError: c.LastError, LastErrorCode: c.LastErrorCode, LastErrorArgs: c.LastErrorArgs, Failures: c.Failures}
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
	if req.Kind == profile.SubscriptionFile {
		return api.Change{}, errorf(api.CodeBadRequest, "use POST /v1/subscriptions/add-file for a local file", "a file subscription has no url to fetch")
	}
	if req.Kind != "" && req.Kind != profile.SubscriptionLink {
		return api.Change{}, errorf(api.CodeBadRequest, "", "kind %q: want link or file", req.Kind)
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
		if sub.URL != "" && sub.URL == req.URL {
			s.mu.Unlock()
			return api.Change{}, reason(errorf(api.CodeInvalid, "it is already added; remove it first or pick another link", "subscription %q already exists with this url", sub.Name), api.ReasonSubExists, "name", sub.Name)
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
	// Another add may have landed while fetching.
	for _, sub := range s.prof.Subscriptions {
		if sub.Name == req.Name || (sub.URL != "" && sub.URL == req.URL) {
			return api.Change{}, reason(errorf(api.CodeInvalid, "it is already added; remove it first or pick another link", "subscription %q already exists", sub.Name), api.ReasonSubExists, "name", sub.Name)
		}
	}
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
	first := len(p.Subscriptions) == 0
	p.Subscriptions = append(p.Subscriptions, req.Subscription)
	if first {
		// The first subscription becomes the one in use.
		p.ActiveSubscription = req.Name
		p.LinesFrom = profile.LinesFromSubscription + req.Name
	}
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
	var kept, removed []profile.Subscription
	for _, sub := range p.Subscriptions {
		if drop[sub.Name] {
			removed = append(removed, sub)
		} else {
			kept = append(kept, sub)
		}
	}
	if len(removed) == 0 {
		return api.Change{}, errorf(api.CodeNotFound, "", "no subscription named %s", strings.Join(req.Names, ", "))
	}
	if p.ActiveSubscription != "" && drop[p.ActiveSubscription] {
		// The subscription in use is gone: the next one takes over (the
		// first kept after it, else the first kept); none left means
		// every line again.
		next := ""
		for i, sub := range p.Subscriptions {
			if sub.Name == p.ActiveSubscription {
				for _, after := range p.Subscriptions[i+1:] {
					if !drop[after.Name] {
						next = after.Name
						break
					}
				}
			}
		}
		if next == "" && len(kept) > 0 {
			next = kept[0].Name
		}
		p.ActiveSubscription = next
		if next != "" {
			p.LinesFrom = profile.LinesFromSubscription + next
		} else {
			p.LinesFrom = ""
		}
	} else if strings.HasPrefix(p.LinesFrom, profile.LinesFromSubscription) && drop[strings.TrimPrefix(p.LinesFrom, profile.LinesFromSubscription)] {
		if p.ActiveSubscription != "" {
			p.LinesFrom = profile.LinesFromSubscription + p.ActiveSubscription
		} else {
			p.LinesFrom = ""
		}
	}
	p.Subscriptions = kept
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
		for _, sub := range removed {
			_ = os.Remove(s.subPath(sub.Name))
			if sub.IsFile() {
				_ = os.Remove(s.subFilePath(sub.Name))
			}
			delete(s.subs, sub.Name)
			delete(s.st.SubSelected, sub.Name)
		}
		s.saveState()
		if sel := s.ensureMainSelection(); sel != nil {
			ch.Selected = sel
		}
	}
	return ch, err
}

// subscriptionUA asks providers for Clash YAML, which carries the most detail.
var subscriptionUA = "Linker/" + version.Version + " clash.meta"

func (s *Service) fetch(ctx context.Context, sub profile.Subscription) (*subCache, error) {
	if sub.IsFile() {
		// A local file has nothing to fetch; replace the file instead.
		return nil, &fetchError{fmt.Sprintf("subscription %q is a local file and cannot be fetched", sub.Name), "", nil}
	}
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
// reloads the core if anything changed. File subscriptions never fetch:
// updating all skips them, naming one answers with a skipped result
// saying so.
func (s *Service) UpdateSubscriptions(ctx context.Context, names []string) ([]api.SubscriptionUpdateResult, error) {
	s.mu.Lock()
	var todo []profile.Subscription
	var skipped []api.SubscriptionUpdateResult
	matched := 0
	for _, sub := range s.prof.Subscriptions {
		if len(names) == 0 || contains(names, sub.Name) {
			matched++
			if sub.IsFile() {
				if len(names) > 0 {
					skipped = append(skipped, api.SubscriptionUpdateResult{Name: sub.Name,
						Error: "local file subscription: replace the file instead of updating"})
				}
				continue
			}
			todo = append(todo, sub)
		}
	}
	s.mu.Unlock()
	if matched == 0 {
		return nil, errorf(api.CodeNotFound, "`linker sub list` shows subscriptions", "no matching subscription")
	}
	results := skipped
	if results == nil {
		results = []api.SubscriptionUpdateResult{}
	}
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
	for _, res := range results[len(skipped):] {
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
		if sub.IsFile() {
			continue // a local file never updates by itself
		}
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
