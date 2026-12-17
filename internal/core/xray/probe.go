package xray

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/chenhg5/linker/internal/core"
)

const (
	defaultTestURL = "https://www.gstatic.com/generate_204"
	probeWorkers   = 32
)

func (c *Core) Test(ctx context.Context, names []string, rawURL string, timeout time.Duration) ([]core.Delay, error) {
	s := c.current()
	if s == nil {
		return nil, core.ErrNotRunning
	}
	if rawURL == "" {
		rawURL = defaultTestURL
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("Xray latency probe needs an HTTP or HTTPS URL without credentials")
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	delays := make([]core.Delay, len(names))
	var wg sync.WaitGroup
	jobs := make(chan int)
	for range min(probeWorkers, len(names)) {
		wg.Go(func() {
			for i := range jobs {
				delays[i] = s.measure(ctx, names[i], rawURL, timeout)
			}
		})
	}
send:
	for i := range names {
		select {
		case jobs <- i:
		case <-ctx.Done():
			for j := i; j < len(names); j++ {
				delays[j] = core.Delay{Name: names[j], Error: ctx.Err().Error()}
			}
			break send
		}
	}
	close(jobs)
	wg.Wait()
	return delays, nil
}

func (s *instance) measure(ctx context.Context, name, addr string, timeout time.Duration) core.Delay {
	out := core.Delay{Name: name}
	if err := ctx.Err(); err != nil {
		out.Error = err.Error()
		return out
	}
	select {
	case s.probeSlots <- struct{}{}:
		defer func() { <-s.probeSlots }()
	case <-ctx.Done():
		out.Error = ctx.Err().Error()
		return out
	}
	user := s.auth.users[name]
	if user == "" {
		out.Error = "unknown Xray outbound"
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	d, err := s.dial(user)
	if err != nil {
		out.Error = "Xray probe is unavailable"
		return out
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		out.Error = "invalid Xray probe URL"
		return out
	}
	tr := &http.Transport{DialContext: d.DialContext, DisableKeepAlives: true, MaxResponseHeaderBytes: 64 << 10}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		if e := ctx.Err(); e != nil {
			out.Error = e.Error()
		} else {
			out.Error = "Xray probe could not reach the test URL through this outbound"
		}
		return out
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		out.Error = "Xray probe got an unsuccessful HTTP response"
		return out
	}
	out.MS = max(1, int(time.Since(start).Milliseconds()))
	return out
}
