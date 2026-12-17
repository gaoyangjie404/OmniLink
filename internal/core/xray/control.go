package xray

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"

	"github.com/chenhg5/linker/internal/core"
	"golang.org/x/net/proxy"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/encoding/protowire"
)

const (
	routingService     = "/xray.app.router.command.RoutingService/"
	observatoryService = "/xray.core.app.observatory.command.ObservatoryService/"
)

// wireCodec serializes the handful of pinned Xray gRPC messages that the
// adapter uses. Their schemas live in upstream app/{router,observatory}/command.
// This keeps Xray's modules and system dependencies outside OmniLink.
type wireCodec struct{}

func (wireCodec) Name() string { return "proto" }
func (wireCodec) Marshal(v any) ([]byte, error) {
	b, ok := v.(*[]byte)
	if !ok {
		return nil, errors.New("invalid Xray API request")
	}
	return *b, nil
}
func (wireCodec) Unmarshal(b []byte, v any) error {
	dst, ok := v.(*[]byte)
	if !ok {
		return errors.New("invalid Xray API response")
	}
	*dst = append((*dst)[:0], b...)
	return nil
}

func textField(b []byte, number protowire.Number, s string) []byte {
	return protowire.AppendString(protowire.AppendTag(b, number, protowire.BytesType), s)
}

func walkWire(b []byte, visit func(protowire.Number, protowire.Type, []byte) bool) {
	for len(b) != 0 {
		number, typ, skip := protowire.ConsumeTag(b)
		if skip < 0 {
			return
		}
		b = b[skip:]
		n := protowire.ConsumeFieldValue(number, typ, b)
		if n < 0 {
			return
		}
		if !visit(number, typ, b[:n]) {
			return
		}
		b = b[n:]
	}
}

func bytesValue(b []byte) []byte {
	v, n := protowire.ConsumeBytes(b)
	if n < 0 {
		return nil
	}
	return v
}

func scalarValue(b []byte) uint64 {
	v, _ := protowire.ConsumeVarint(b)
	return v
}

func (s *instance) dial(user string) (proxy.ContextDialer, error) {
	d, err := proxy.SOCKS5("tcp4", s.probeAddr, &proxy.Auth{User: user, Password: s.auth.password}, proxy.Direct)
	if err != nil {
		return nil, errors.New("could not construct the private Xray probe")
	}
	if cd, ok := d.(proxy.ContextDialer); ok {
		return cd, nil
	}
	return nil, errors.New("Xray SOCKS client does not support cancellation")
}

func (s *instance) openControl(ctx context.Context) error {
	dial, err := s.dial(apiUser)
	if err != nil {
		return err
	}
	// The Xray commander is an outbound handler, not a TCP API service.
	// A secret-bearing SOCKS5 CONNECT selects it privately. The destination
	// is only a routing placeholder and cannot reach an external server.
	conn, err := grpc.NewClient("passthrough:///127.0.0.1:1",
		grpc.WithContextDialer(func(ctx context.Context, addr string) (net.Conn, error) {
			return dial.DialContext(ctx, "tcp", addr)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithNoProxy(),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(wireCodec{}), grpc.MaxCallRecvMsgSize(2<<20)))
	if err != nil {
		return errors.New("could not configure the private Xray controller")
	}
	s.manage = conn
	var request, response []byte
	err = conn.Invoke(ctx, routingService+"ListRule", &request, &response, grpc.WaitForReady(true))
	if err != nil {
		return errors.New("Xray did not start or its private controller did not become ready")
	}
	select {
	case <-s.done:
		return errors.New("Xray exited while starting")
	default:
		return nil
	}
}

func (s *instance) selectGroup(ctx context.Context, group, member string) error {
	s.groupsMu.Lock()
	defer s.groupsMu.Unlock()
	for i := range s.groups {
		g := &s.groups[i]
		if g.Name != group {
			continue
		}
		if g.Type != "select" {
			return fmt.Errorf("Xray group %q does not support manual selection", group)
		}
		if !slices.Contains(g.Members, member) || s.tags[member] == "" {
			return fmt.Errorf("not a member of Xray group %q", group)
		}
		in := textField(textField(nil, 1, group), 2, s.tags[member])
		var out []byte
		if err := s.manage.Invoke(ctx, routingService+"OverrideBalancerTarget", &in, &out); err != nil {
			return fmt.Errorf("Xray could not switch group %q", group)
		}
		g.Selected, g.Now = member, member
		return nil
	}
	return errors.New("unknown Xray policy group")
}

type seen struct {
	alive bool
	delay uint64
}

func observations(b []byte) map[string]seen {
	out := make(map[string]seen)
	walkWire(b, func(n protowire.Number, typ protowire.Type, msg []byte) bool {
		if n != 1 || typ != protowire.BytesType {
			return true
		}
		walkWire(bytesValue(msg), func(k protowire.Number, typ protowire.Type, st []byte) bool {
			if k != 1 || typ != protowire.BytesType {
				return true
			}
			var entry seen
			var tag string
			walkWire(bytesValue(st), func(f protowire.Number, typ protowire.Type, data []byte) bool {
				switch {
				case f == 1 && typ == protowire.VarintType:
					entry.alive = scalarValue(data) != 0
				case f == 2 && typ == protowire.VarintType:
					entry.delay = scalarValue(data)
				case f == 4 && typ == protowire.BytesType:
					tag = string(bytesValue(data))
				}
				return true
			})
			if tag != "" {
				out[tag] = entry
			}
			return true
		})
		return true
	})
	return out
}

func (s *instance) addObserved(ctx context.Context, groups []core.GroupState) {
	var in, out []byte
	if s.manage.Invoke(ctx, observatoryService+"GetOutboundStatus", &in, &out) != nil {
		return
	}
	data := observations(out)
	for i := range groups {
		g := &groups[i]
		if g.Type == "select" {
			continue
		}
		var best string
		bestDelay := ^uint64(0)
		for _, candidate := range g.Members {
			entry, ok := data[s.tags[candidate]]
			if !ok {
				continue
			}
			if !entry.alive {
				if g.Unhealthy == nil {
					g.Unhealthy = make(map[string]string)
				}
				g.Unhealthy[candidate] = "health check failed"
				continue
			}
			if entry.delay < bestDelay {
				best, bestDelay = candidate, entry.delay
			}
		}
		if (g.Type == "url-test" || g.Type == "fallback") && best != "" {
			g.Selected, g.Now = best, best
		}
	}
}
