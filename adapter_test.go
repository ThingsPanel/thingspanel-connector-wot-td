package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReadOnlyTD(t *testing.T) {
	forbidden := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/td", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id":"urn:dev:test","title":"Fixture","properties":{"temp":{"type":"number","unit":"C","forms":[{"href":"/temp","op":"readproperty"}]},"secret":{"type":"string","writeOnly":true,"forms":[{"href":"/forbidden"}]},"wrong":{"type":"number","forms":[{"href":"/forbidden","htv:methodName":"POST"}]},"cross":{"type":"number","forms":[{"href":"http://169.254.169.254/latest/meta-data/"}]},"redirect":{"type":"number","forms":[{"href":"/redirect"}]}}}`))
	})
	mux.HandleFunc("/temp", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("21.5")) })
	mux.HandleFunc("/forbidden", func(w http.ResponseWriter, r *http.Request) { forbidden++ })
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/forbidden", 302) })
	s := httptest.NewServer(mux)
	defer s.Close()
	c, e := newServiceClient(map[string]any{"base_url": s.URL + "/td"})
	if e != nil {
		t.Fatal(e)
	}
	d, e := c.devices(context.Background())
	if e != nil || len(d) != 1 || d[0].Value != json.Number("21.5") || forbidden != 0 {
		t.Fatalf("d=%v e=%v forbidden=%d", d, e, forbidden)
	}
}
func TestSSE(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/td", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id":"urn:fixture","title":"fixture","properties":{"power":{"type":"number","forms":[{"href":"/events","op":"observeproperty","subprotocol":"sse","contentType":"application/json"}]}}}`))
	})
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: 17.25\n\n"))
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	c, e := newServiceClient(map[string]any{"base_url": s.URL + "/td"})
	if e != nil {
		t.Fatal(e)
	}
	d, e := c.devices(context.Background())
	if e != nil || len(d) != 1 || d[0].Value != json.Number("17.25") {
		t.Fatalf("%v %v", d, e)
	}
}
