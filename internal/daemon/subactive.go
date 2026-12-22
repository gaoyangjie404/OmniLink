package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/node"
	"github.com/chenhg5/linker/internal/profile"
)

// The active subscription: the one whose nodes the whole configuration
// uses (profile.ActiveSubscription), and file subscriptions, imported
// from a local file the daemon keeps a copy of.

// migrateActiveSubscription gives a profile from before the active
// subscription one: the subscription lines_from points at, else the
// first. It also keeps lines_from in step with a valid active
// subscription. Reports whether the profile changed.
func migrateActiveSubscription(p *profile.Profile) bool {
	valid := func(name string) bool {
		return name != "" && slices.ContainsFunc(p.Subscriptions, func(x profile.Subscription) bool { return x.Name == name })
	}
	if valid(p.ActiveSubscription) {
		if want := profile.LinesFromSubscription + p.ActiveSubscription; p.LinesFrom != want {
			p.LinesFrom = want
			return true
		}
		return false
	}
	if len(p.Subscriptions) == 0 {
		if p.ActiveSubscription != "" {
			p.ActiveSubscription = ""
			return true
		}
		return false
	}
	pick := p.Subscriptions[0].Name
	if name := strings.TrimPrefix(p.LinesFrom, profile.LinesFromSubscription); strings.HasPrefix(p.LinesFrom, profile.LinesFromSubscription) && valid(name) {
		pick = name
	}
	p.ActiveSubscription = pick
	p.LinesFrom = profile.LinesFromSubscription + pick
	return true
}

// ensureMainSelection moves the main group to a member that exists when
// its saved choice is gone (its subscription was removed or replaced):
// the line last used with the active subscription, else the fastest.
// Callers hold s.mu and call it after a successful change.
func (s *Service) ensureMainSelection() *api.Selection {
	r, err := s.resolve(s.prof)
	if err != nil {
		return nil
	}
	main := mainGroupOf(s.prof)
	g, ok := r.Group(main)
	if !ok || g.Type != profile.GroupSelect {
		return nil
	}
	cur := s.st.Selected[main]
	if cur == "" || slices.Contains(g.Members, cur) {
		return nil
	}
	pick := ""
	if last := s.st.SubSelected[s.prof.ActiveSubscription]; slices.Contains(g.Members, last) {
		pick = last
	} else {
		pick = s.fastestLine(g.Members, r.Sources)
	}
	if pick == "" {
		return nil
	}
	if s.st.Selected == nil {
		s.st.Selected = map[string]string{}
	}
	s.st.Selected[main] = pick
	s.saveState()
	if s.activeCore().Running() {
		_ = s.activeCore().Select(main, pick)
	}
	return &api.Selection{Group: main, Member: pick}
}

// rollbackProfile puts old back after a change that was saved but failed
// to take over (the core would not restart on it): the old profile is
// saved again and a running core reloads it. A change that failed
// before saving needs nothing. Callers hold s.mu.
func (s *Service) rollbackProfile(old *profile.Profile) error {
	if s.prof == old {
		return nil
	}
	_, err := s.apply(old, false, note(api.SumProfileReplaced, "rolled back to the previous profile"))
	return err
}

// SetActiveSubscription makes a subscription the one in use: only its
// nodes take part in the configuration. The main group returns to the
// line last used with it, else its fastest line; the line being left is
// remembered for the way back. A subscription with no cached nodes is
// refused, and a switch that fails to compile or restart rolls back to
// the previous subscription and selection.
func (s *Service) SetActiveSubscription(req api.SubscriptionActiveRequest) (api.Change, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := strings.TrimSpace(req.Name)
	if !slices.ContainsFunc(s.prof.Subscriptions, func(x profile.Subscription) bool { return x.Name == name }) {
		return api.Change{}, errorf(api.CodeNotFound, "`linker sub list` shows subscriptions", "no subscription named %q", req.Name)
	}
	if len(s.loadSub(name).Nodes) == 0 {
		return api.Change{}, actFirst(errorf(api.CodeInvalid, "update the subscription first; it has no nodes to switch to", "subscription %q has no nodes yet", name))
	}
	old := s.prof.ActiveSubscription
	p := s.prof.Clone()
	p.ActiveSubscription = name
	p.LinesFrom = profile.LinesFromSubscription + name
	r, err := s.resolve(p)
	if err != nil {
		return api.Change{}, errorf(api.CodeInvalid, "", "%v", err)
	}
	main := mainGroupOf(p)
	cur := s.st.Selected[main]
	pick := ""
	if g, ok := r.Group(main); ok && g.Type == profile.GroupSelect {
		switch last := s.st.SubSelected[name]; {
		case name == old && slices.Contains(g.Members, cur):
			// Already in use: keep the current line.
		case slices.Contains(g.Members, last):
			pick = last
		case r.Sources[cur] == profile.LinesFromSubscription+name:
			// The current line is one of this subscription's already.
		default:
			pick = s.fastestLine(g.Members, r.Sources)
			if pick == "" && !slices.Contains(g.Members, cur) {
				// No node member (only nested groups or DIRECT): take
				// the first member that is not DIRECT, else DIRECT.
				for _, m := range g.Members {
					if m != profile.PolicyDirect {
						pick = m
						break
					}
				}
				if pick == "" && len(g.Members) > 0 {
					pick = g.Members[0]
				}
			}
		}
	}
	var sm summary
	if pick != "" && pick != cur {
		sm = sum(api.SumLinesSubMoved, "only the lines of subscription %s; now using %s", "name", name, "node", pick)
	} else {
		sm = sum(api.SumLinesSub, "only the lines of subscription %s", "name", name)
	}
	if req.DryRun {
		return s.apply(p, true, sm)
	}
	oldProf := s.prof
	prevSel, hadSel := s.st.Selected[main]
	prevSubSel := maps.Clone(s.st.SubSelected)
	if old != "" && old != name && cur != "" {
		if ro, err := s.resolve(oldProf); err == nil && ro.Sources[cur] == profile.LinesFromSubscription+old {
			if s.st.SubSelected == nil {
				s.st.SubSelected = map[string]string{}
			}
			s.st.SubSelected[old] = cur
		}
	}
	if pick != "" {
		if s.st.Selected == nil {
			s.st.Selected = map[string]string{}
		}
		s.st.Selected[main] = pick
	}
	ch, err := s.apply(p, false, sm)
	if err != nil {
		rbErr := s.rollbackProfile(oldProf)
		s.st.SubSelected = prevSubSel
		if s.st.Selected == nil {
			s.st.Selected = map[string]string{}
		}
		if hadSel {
			s.st.Selected[main] = prevSel
		} else {
			delete(s.st.Selected, main)
		}
		s.saveState()
		if rbErr != nil {
			return ch, errorf(api.CodeUnavailable, "the previous subscription could not be restored either; check the profile and start Linker again", "switching to subscription %q failed (%v) and rolling back failed too (%v)", name, err, rbErr)
		}
		return ch, err
	}
	if pick != "" {
		// apply captured the core's live choice over ours; put the pick
		// back and make the running core use it.
		if s.st.Selected == nil {
			s.st.Selected = map[string]string{}
		}
		s.st.Selected[main] = pick
		if s.activeCore().Running() {
			_ = s.activeCore().Select(main, pick)
		}
		if pick != cur {
			ch.Selected = &api.Selection{Group: main, Member: pick}
		}
	}
	s.saveState()
	return ch, nil
}

// PreviewSubscriptionLink fetches and parses a subscription URL without
// saving anything: how many nodes it would bring, in which format. The
// URL never appears in an error.
func (s *Service) PreviewSubscriptionLink(ctx context.Context, req api.SubscriptionPreviewLink) (api.SubscriptionPreviewContent, error) {
	if req.URL == "" {
		return api.SubscriptionPreviewContent{}, errorf(api.CodeBadRequest, "", "url is required")
	}
	if u, err := url.Parse(req.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return api.SubscriptionPreviewContent{}, errorf(api.CodeBadRequest, "", "url must be http or https")
	}
	c, err := s.fetch(ctx, profile.Subscription{URL: req.URL})
	if err != nil {
		return api.SubscriptionPreviewContent{}, subReason(errorf(api.CodeUnavailable, "check the URL; nothing was saved", "fetch: %v", err), err)
	}
	return api.SubscriptionPreviewContent{Nodes: len(c.Nodes), Format: c.Format}, nil
}

// fileSubName is a file subscription's default name: the file name
// without its directory or extension.
func fileSubName(fileName string) string {
	base := filepath.Base(strings.TrimSpace(fileName))
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// parseSubscriptionContent parses subscription file content (Clash YAML
// or share links) into deduped nodes; no nodes is an error.
func parseSubscriptionContent(content string) (*node.ImportResult, []node.Node, error) {
	if strings.TrimSpace(content) == "" {
		return nil, nil, fmt.Errorf("the file is empty")
	}
	parsed, err := node.ParseSubscription([]byte(content))
	if err != nil {
		return nil, nil, err
	}
	nodes := node.Dedupe(parsed.Nodes, nil)
	if len(nodes) == 0 {
		return nil, nil, fmt.Errorf("no nodes found in the file")
	}
	return parsed, nodes, nil
}

// PreviewSubscriptionFile parses subscription file content without
// saving anything.
func (s *Service) PreviewSubscriptionFile(req api.SubscriptionPreviewFile) (api.SubscriptionPreviewContent, error) {
	parsed, nodes, err := parseSubscriptionContent(req.Content)
	if err != nil {
		return api.SubscriptionPreviewContent{}, actFirst(errorf(api.CodeInvalid, "pick a Clash YAML subscription file", "could not read the file: %v", err))
	}
	return api.SubscriptionPreviewContent{Nodes: len(nodes), Format: parsed.Format, Name: fileSubName(req.FileName)}, nil
}

// subFilePath is where a file subscription's own copy of its file lives.
func (s *Service) subFilePath(name string) string {
	return filepath.Join(s.home, "subscriptions", "files", safeName(name)+".yaml")
}

func (s *Service) writeSubFile(name, content string) error {
	path := s.subFilePath(name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o600)
}

// addToGroup adds a subscription's nodes to a group, creating it as a
// select group when missing (as AddSubscription does).
func addToGroup(p *profile.Profile, group, sub string) {
	if group == "" {
		return
	}
	for i := range p.Groups {
		if p.Groups[i].Name == group {
			p.Groups[i].Use = append(p.Groups[i].Use, sub)
			return
		}
	}
	p.Groups = append(p.Groups, profile.Group{Name: group, Type: profile.GroupSelect, Use: []string{sub}})
}

// AddSubscriptionFile adds a subscription from a local file's content:
// the daemon keeps its own copy under subscriptions/files, the nodes
// are cached like a fetched subscription's, and it never updates by
// itself. The same name, or the same file content as a file
// subscription already added, is refused.
func (s *Service) AddSubscriptionFile(req api.SubscriptionAddFile) (api.Change, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = fileSubName(req.FileName)
	}
	if name == "" {
		return api.Change{}, errorf(api.CodeBadRequest, "", "name or file_name is required")
	}
	parsed, nodes, err := parseSubscriptionContent(req.Content)
	if err != nil {
		return api.Change{}, actFirst(errorf(api.CodeInvalid, "pick a Clash YAML subscription file", "could not read the file: %v", err))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sum256 := sha256.Sum256([]byte(req.Content))
	hash := hex.EncodeToString(sum256[:])
	for _, sub := range s.prof.Subscriptions {
		if sub.Name == name {
			return api.Change{}, reason(errorf(api.CodeInvalid, "remove it first or pick another name", "subscription %q exists", name), api.ReasonSubExists, "name", name)
		}
		if sub.IsFile() {
			if b, err := os.ReadFile(s.subFilePath(sub.Name)); err == nil {
				other := sha256.Sum256(b)
				if hex.EncodeToString(other[:]) == hash {
					return api.Change{}, reason(errorf(api.CodeInvalid, "it is already added; remove it first or pick another file", "subscription %q already exists with this file", sub.Name), api.ReasonSubExists, "name", sub.Name)
				}
			}
		}
	}
	p := s.prof.Clone()
	first := len(p.Subscriptions) == 0
	p.Subscriptions = append(p.Subscriptions, profile.Subscription{
		Name: name, Kind: profile.SubscriptionFile, FileName: filepath.Base(strings.TrimSpace(req.FileName)),
	})
	if first {
		p.ActiveSubscription = name
		p.LinesFrom = profile.LinesFromSubscription + name
	}
	addToGroup(p, req.Group, name)
	sm := sum(api.SumSubAddedNodes, "subscription %s added with %d node(s)", "name", name, "count", len(nodes))
	if req.DryRun {
		return s.apply(p, true, sm)
	}
	oldProf := s.prof
	if err := s.writeSubFile(name, req.Content); err != nil {
		return api.Change{}, errorf(api.CodeInternal, "", "save the file: %v", err)
	}
	now := time.Now().UTC()
	cache := &subCache{Nodes: nodes, Format: parsed.Format, UpdatedAt: now, LastAttempt: now, Skipped: parsed.Skipped}
	if err := s.saveSub(name, cache); err != nil {
		_ = os.Remove(s.subFilePath(name))
		return api.Change{}, errorf(api.CodeInternal, "", "%v", err)
	}
	ch, err := s.apply(p, false, sm)
	if err != nil {
		// Nothing was added: put the profile back if it was saved, and
		// drop the copy and the cache again.
		_ = s.rollbackProfile(oldProf)
		if s.prof == oldProf {
			_ = os.Remove(s.subFilePath(name))
			_ = os.Remove(s.subPath(name))
			delete(s.subs, name)
		}
		return ch, err
	}
	if ch.Applied {
		if sel := s.autoPick(oldProf, "subscription added"); sel != nil {
			ch.Selected = sel
			ch.Summary += fmt.Sprintf("; %s now uses %s", sel.Group, sel.Member)
		}
	}
	return ch, nil
}

// ReplaceSubscriptionFile re-imports a file subscription from new
// content: the stored copy and the cached nodes are replaced, and a
// change that fails to compile or restart rolls back to the old file
// and nodes.
func (s *Service) ReplaceSubscriptionFile(req api.SubscriptionReplaceFile) (api.Change, error) {
	parsed, nodes, err := parseSubscriptionContent(req.Content)
	if err != nil {
		return api.Change{}, actFirst(errorf(api.CodeInvalid, "pick a Clash YAML subscription file", "could not read the file: %v", err))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.IndexFunc(s.prof.Subscriptions, func(x profile.Subscription) bool { return x.Name == req.Name })
	if idx < 0 {
		return api.Change{}, errorf(api.CodeNotFound, "`linker sub list` shows subscriptions", "no subscription named %q", req.Name)
	}
	if !s.prof.Subscriptions[idx].IsFile() {
		return api.Change{}, actFirst(errorf(api.CodeInvalid, "update it instead; only a local file subscription can be replaced from a file", "subscription %q is not a local file", req.Name))
	}
	p := s.prof.Clone()
	if fn := filepath.Base(strings.TrimSpace(req.FileName)); fn != "" && fn != "." {
		p.Subscriptions[idx].FileName = fn
	}
	sm := note(api.SumSubChanged, fmt.Sprintf("subscription %s replaced from file with %d node(s)", req.Name, len(nodes)), "name", req.Name)
	if req.DryRun {
		return s.apply(p, true, sm)
	}
	oldProf := s.prof
	oldFile, oldFileErr := os.ReadFile(s.subFilePath(req.Name))
	oldCache := *s.loadSub(req.Name)
	if err := s.writeSubFile(req.Name, req.Content); err != nil {
		return api.Change{}, errorf(api.CodeInternal, "", "save the file: %v", err)
	}
	now := time.Now().UTC()
	cache := &subCache{Nodes: nodes, Format: parsed.Format, UpdatedAt: now, LastAttempt: now, Skipped: parsed.Skipped}
	if err := s.saveSub(req.Name, cache); err != nil {
		return api.Change{}, errorf(api.CodeInternal, "", "%v", err)
	}
	ch, err := s.apply(p, false, sm)
	if err != nil {
		// The old file and nodes go back first, so rolling the profile
		// back builds the configuration that worked before.
		if oldFileErr == nil {
			_ = s.writeSubFile(req.Name, string(oldFile))
		} else {
			_ = os.Remove(s.subFilePath(req.Name))
		}
		_ = s.saveSub(req.Name, &oldCache)
		_ = s.rollbackProfile(oldProf)
		return ch, err
	}
	if sel := s.ensureMainSelection(); sel != nil {
		ch.Selected = sel
	}
	return ch, nil
}
