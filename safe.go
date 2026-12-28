package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func endpoint(raw string) (*url.URL, error) {
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Fragment != "" || u.RawQuery != "" || u.Opaque != "" {
		return nil, errors.New("invalid HTTP endpoint")
	}
	return u, nil
}
func safeClient() (*http.Client, error) {
	raw := strings.TrimSpace(os.Getenv("DEVICE_ALLOWED_CIDRS"))
	if raw == "" {
		if os.Getenv("THINGSPANEL_BACKEND_URL") != "" {
			return nil, errors.New("DEVICE_ALLOWED_CIDRS required")
		}
		raw = "127.0.0.1/32,::1/128"
	}
	var nets []*net.IPNet
	for _, s := range strings.Split(raw, ",") {
		_, n, e := net.ParseCIDR(strings.TrimSpace(s))
		if e != nil {
			return nil, errors.New("invalid allowlist")
		}
		ones, _ := n.Mask.Size()
		if ones == 0 {
			return nil, errors.New("wildcard network forbidden")
		}
		nets = append(nets, n)
	}
	permitted := func(ip net.IP) bool {
		if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() {
			return false
		}
		for _, n := range nets {
			if n.Contains(ip) {
				return true
			}
		}
		return false
	}
	tr := &http.Transport{Proxy: nil, DisableKeepAlives: true, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(addr)
		if e != nil {
			return nil, e
		}
		ips, e := net.DefaultResolver.LookupIP(ctx, "ip", host)
		if e != nil || len(ips) == 0 {
			return nil, errors.New("DNS failed")
		}
		for _, ip := range ips {
			if !permitted(ip) {
				return nil, errors.New("destination outside allowlist")
			}
		}
		return (&net.Dialer{Timeout: 4 * time.Second}).DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
	}, TLSHandshakeTimeout: 4 * time.Second, ResponseHeaderTimeout: 5 * time.Second}
	return &http.Client{Transport: tr, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect forbidden") }}, nil
}
func getJSON(ctx context.Context, c *http.Client, u string, head map[string]string, out any) error {
	r, e := http.NewRequestWithContext(ctx, "GET", u, nil)
	if e != nil {
		return errors.New("invalid request")
	}
	r.Header.Set("Accept", "application/json, application/td+json")
	for k, v := range head {
		r.Header.Set(k, v)
	}
	res, e := c.Do(r)
	if e != nil {
		return errors.New("upstream request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("upstream HTTP %d", res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, 1<<20+1))
	if e != nil || len(b) > 1<<20 {
		return errors.New("upstream response too large")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if e = d.Decode(out); e != nil {
		return errors.New("invalid JSON")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}
func stable(v string) string { h := sha256.Sum256([]byte(v)); return fmt.Sprintf("%x", h[:16]) }
