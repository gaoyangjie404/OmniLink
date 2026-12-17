package node

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"golang.org/x/net/http/httpguts"
)

// XHTTP is a VLESS transport. Keep its HTTP Host separate from headers
// and TLS SNI: none of these settings is interchangeable with the others.
func validateXHTTP(typ string, tr *Transport) error {
	if typ != TypeVLESS {
		return errors.New("xhttp transport requires VLESS")
	}
	switch tr.Mode {
	case "", "auto", "packet-up", "stream-up", "stream-one":
	default:
		return errors.New("unsupported xhttp mode (want auto, packet-up, stream-up or stream-one)")
	}
	if tr.ServiceName != "" || tr.MaxEarlyData != 0 || tr.EarlyDataHeader != "" {
		return errors.New("xhttp cannot use gRPC or WebSocket transport options")
	}
	if strings.ContainsAny(tr.Host+tr.Path, "\r\n") {
		return errors.New("invalid xhttp host or path")
	}
	for k, v := range tr.Headers {
		if strings.EqualFold(k, "host") || !httpguts.ValidHeaderFieldName(k) || !httpguts.ValidHeaderFieldValue(v) {
			return errors.New("invalid xhttp headers (set host separately)")
		}
	}
	return nil
}

func xhttpFromURI(rawQuery string) (*Transport, error) {
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		// The query may include a password in extra.headers.
		return nil, errors.New("invalid XHTTP query")
	}
	for k, values := range q {
		if len(values) > 1 {
			return nil, errors.New("duplicate XHTTP share-link query field")
		}
		switch k {
		case "type", "host", "path", "mode", "extra", "encryption", "flow", "security", "sni", "peer",
			"allowInsecure", "insecure", "allow_insecure", "skip-cert-verify", "fp", "alpn", "ech", "pbk", "sid":
		default:
			if values[0] != "" {
				return nil, errors.New("unsupported XHTTP share-link query field")
			}
		}
	}
	if e := q.Get("encryption"); e != "" && e != "none" {
		return nil, errors.New("unsupported VLESS encryption in XHTTP share link")
	}
	switch q.Get("security") {
	case "reality":
	case "tls":
		if q.Get("pbk") != "" || q.Get("sid") != "" {
			return nil, errors.New("XHTTP REALITY parameters require REALITY security")
		}
	case "", "none":
		if firstNonEmpty(q.Get("sni"), q.Get("peer"), q.Get("fp"), q.Get("alpn"), q.Get("ech"), q.Get("pbk"), q.Get("sid")) != "" ||
			boolQ(q, "allowInsecure", "insecure", "allow_insecure", "skip-cert-verify") {
			return nil, errors.New("XHTTP TLS parameters require TLS or REALITY security")
		}
	default:
		return nil, errors.New("unsupported XHTTP security in share link")
	}
	tr := &Transport{Type: "xhttp", Host: q.Get("host"), Path: q.Get("path"), Mode: q.Get("mode")}
	if raw := q.Get("extra"); raw != "" {
		var extra map[string]json.RawMessage
		if json.Unmarshal([]byte(raw), &extra) != nil || extra == nil {
			return nil, errors.New("XHTTP extra must be a JSON object")
		}
		for key, value := range extra {
			if key != "headers" {
				return nil, errors.New("unsupported XHTTP extra option (only headers can be imported)")
			}
			if json.Unmarshal(value, &tr.Headers) != nil || tr.Headers == nil {
				return nil, errors.New("XHTTP extra headers must be a string map")
			}
		}
	}
	return tr, nil
}

func xhttpFromClash(p ClashProxy) (*Transport, error) {
	v := p["xhttp-opts"]
	if alias := p["splithttp-opts"]; alias != nil {
		if v != nil {
			return nil, errors.New("conflicting xhttp-opts and splithttp-opts")
		}
		v = alias
	}
	var opts ClashProxy
	switch v := v.(type) {
	case nil:
	case ClashProxy:
		opts = v
	case map[string]any:
		opts = ClashProxy(v)
	default:
		return nil, errors.New("xhttp-opts must be an object")
	}
	tr := &Transport{Type: "xhttp"}
	for key, value := range opts {
		switch key {
		case "host", "path", "mode":
			s, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("xhttp-opts %s must be a string", key)
			}
			switch key {
			case "host":
				tr.Host = s
			case "path":
				tr.Path = s
			case "mode":
				tr.Mode = s
			}
		case "headers":
			switch values := value.(type) {
			case map[string]string:
				tr.Headers = values
			case ClashProxy, map[string]any:
				tr.Headers = make(map[string]string)
				for k, v := range opts.sub("headers") {
					s, ok := v.(string)
					if !ok {
						return nil, errors.New("xhttp-opts headers must be a string map")
					}
					tr.Headers[k] = s
				}
			default:
				return nil, errors.New("xhttp-opts headers must be a string map")
			}
		default:
			return nil, errors.New("unsupported xhttp-opts field (only host, path, mode and headers can be imported)")
		}
	}
	return tr, nil
}
