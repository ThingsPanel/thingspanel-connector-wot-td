package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

type serviceClient struct {
	td    *url.URL
	token string
	http  *http.Client
}

func formSchema() map[string]any {
	return map[string]any{"type": "object", "title": "W3C WoT TD HTTP", "properties": map[string]any{"base_url": map[string]any{"type": "string", "title": "Thing Description URL"}, "api_key": map[string]any{"type": "string", "title": "Bearer token (optional)", "inputType": "password"}}, "required": []string{"base_url"}}
}
func newServiceClient(cfg map[string]any) (*serviceClient, error) {
	u, e := endpoint(value(cfg, "base_url"))
	if e != nil {
		return nil, e
	}
	if value(cfg, "api_key") != "" && u.Scheme != "https" {
		return nil, errors.New("Bearer token requires HTTPS")
	}
	h, e := safeClient()
	if e != nil {
		return nil, e
	}
	return &serviceClient{u, value(cfg, "api_key"), h}, nil
}

type tdForm struct {
	Href        string `json:"href"`
	Op          any    `json:"op"`
	ContentType string `json:"contentType"`
	Method      string `json:"htv:methodName"`
	Subprotocol string `json:"subprotocol"`
}
type affordance struct {
	Forms     []tdForm `json:"forms"`
	WriteOnly bool     `json:"writeOnly"`
	Type      string   `json:"type"`
	Unit      string   `json:"unit"`
}
type tdDoc struct {
	ID         string                `json:"id"`
	Title      string                `json:"title"`
	Base       string                `json:"base"`
	Properties map[string]affordance `json:"properties"`
}

var namePattern = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_]{0,63}$")

func operation(v any, want string) bool {
	if v == nil {
		return want == "readproperty"
	}
	switch x := v.(type) {
	case string:
		return x == want
	case []any:
		for _, y := range x {
			if y == want {
				return true
			}
		}
	}
	return false
}
func (c *serviceClient) devices(ctx context.Context) ([]remoteDevice, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	head := map[string]string{}
	if c.token != "" {
		head["Authorization"] = "Bearer " + c.token
	}
	var td tdDoc
	if e := getJSON(ctx, c.http, c.td.String(), head, &td); e != nil {
		return nil, e
	}
	if td.ID == "" || len(td.Properties) > 128 {
		return nil, errors.New("TD requires id and bounded properties")
	}
	base := c.td
	if td.Base != "" {
		u, e := endpoint(td.Base)
		if e != nil || u.Scheme != c.td.Scheme || u.Host != c.td.Host {
			return nil, errors.New("cross-origin TD base")
		}
		base = u
	}
	keys := []string{}
	for k := range td.Properties {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := []remoteDevice{}
	// Read current values first across all properties. SSE is a bounded
	// observation fallback, never a substitute for an immediate read.
	observed := map[string]bool{}
	cutoff := ""
	for _, observe := range []bool{false, true} {
		for _, k := range keys {
			if observed[k] || (cutoff != "" && k > cutoff) {
				continue
			}
			p := td.Properties[k]
			if p.WriteOnly || !namePattern.MatchString(k) {
				continue
			}
			if p.Type != "number" && p.Type != "integer" && p.Type != "boolean" && p.Type != "string" {
				continue
			}
			for _, f := range p.Forms {
				sse := f.Subprotocol == "sse" && operation(f.Op, "observeproperty")
				if sse != observe {
					continue
				}
				if (!sse && (!operation(f.Op, "readproperty") || f.Subprotocol != "")) || (f.Method != "" && f.Method != "GET") || (f.ContentType != "" && f.ContentType != "application/json") {
					continue
				}
				u, e := base.Parse(f.Href)
				if e != nil || f.Href == "" || u.Host != c.td.Host || u.Scheme != c.td.Scheme || u.User != nil || u.Fragment != "" || u.RawQuery != "" || strings.ContainsAny(f.Href, "{}") {
					continue
				}
				var v any
				if sse {
					eventCtx, eventCancel := context.WithTimeout(ctx, 2*time.Second)
					e = firstSSE(eventCtx, c.http, u.String(), head, &v)
					eventCancel()
				} else {
					e = getJSON(ctx, c.http, u.String(), head, &v)
				}
				if e != nil {
					continue
				}
				ok := false
				switch p.Type {
				case "number":
					_, ok = v.(json.Number)
				case "integer":
					if n, t := v.(json.Number); t {
						_, e = n.Int64()
						ok = e == nil
					}
				case "boolean":
					_, ok = v.(bool)
				case "string":
					s, t := v.(string)
					ok = t && len(s) <= 1024
				}
				if !ok {
					continue
				}
				observed[k] = true
				out = append(out, remoteDevice{ID: stable(c.td.String() + "|" + td.ID + "|" + k), Name: td.Title + " / " + k, Type: k, Value: v, Unit: p.Unit, UpdatedAt: time.Now().UTC()})
				break
			}
			if len(out) >= 32 {
				sort.Slice(out, func(i, j int) bool { return out[i].Type < out[j].Type })
				out = out[:32]
				cutoff = out[31].Type
				if !observe {
					break
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Type < out[j].Type })
	return out, nil
}
func telemetry(d *remoteDevice) map[string]any {
	return map[string]any{"value": d.Value, "property": d.Type, "unit": d.Unit, "observed_at": d.UpdatedAt.Format(time.RFC3339Nano)}
}

// Consume at most one complete SSE event per bounded poll, not an unbounded subscription.
func firstSSE(ctx context.Context, c *http.Client, u string, head map[string]string, out *any) error {
	r, e := http.NewRequestWithContext(ctx, "GET", u, nil)
	if e != nil {
		return e
	}
	r.Header.Set("Accept", "text/event-stream")
	for k, v := range head {
		r.Header.Set(k, v)
	}
	resp, e := c.Do(r)
	if e != nil {
		return errors.New("SSE request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		return errors.New("invalid SSE response")
	}
	scanner := bufio.NewScanner(io.LimitReader(resp.Body, 65536))
	var data []string
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" && len(data) > 0 {
			d := json.NewDecoder(bytes.NewBufferString(strings.Join(data, "\n")))
			d.UseNumber()
			if e := d.Decode(out); e != nil {
				return e
			}
			var extra any
			if d.Decode(&extra) != io.EOF {
				return errors.New("SSE trailing data")
			}
			return nil
		}
		if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
	}
	return errors.New("no complete SSE event")
}
