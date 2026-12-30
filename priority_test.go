package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestImmediateReadBeforeQuietObservation(t *testing.T) {
	var streams atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/td", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id":"urn:fixture","title":"fixture","properties":{
   "aQuiet":{"type":"number","forms":[{"href":"/quiet","op":"observeproperty","subprotocol":"sse"}]},
   "bBoth":{"type":"number","forms":[{"href":"/quiet","op":"observeproperty","subprotocol":"sse"},{"href":"/scalar","op":"readproperty"}]},
   "cRead":{"type":"boolean","forms":[{"href":"/flag"}]}}}`))
	})
	mux.HandleFunc("/quiet", func(w http.ResponseWriter, r *http.Request) {
		streams.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	mux.HandleFunc("/scalar", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("0")) })
	mux.HandleFunc("/flag", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("false")) })
	server := httptest.NewServer(mux)
	defer server.Close()
	c, e := newServiceClient(map[string]any{"base_url": server.URL + "/td"})
	if e != nil {
		t.Fatal(e)
	}
	start := time.Now()
	ds, e := c.devices(context.Background())
	if e != nil || len(ds) != 2 || streams.Load() != 1 {
		t.Fatalf("unexpected samples %v streams=%d error=%v", ds, streams.Load(), e)
	}
	if time.Since(start) > 4*time.Second {
		t.Fatal("quiet stream starved read")
	}
	if ds[0].Type != "bBoth" || ds[0].Value != json.Number("0") || ds[0].ID != stable(server.URL+"/td|urn:fixture|bBoth") || ds[1].Type != "cRead" || ds[1].Value != false {
		t.Fatalf("identity or real zero/false lost: %#v", ds)
	}
}
func TestReadFallbackObservation(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/td", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id":"urn:fixture","title":"fixture","properties":{"p":{"type":"number","forms":[{"href":"/error","op":"readproperty"},{"href":"/events","op":"observeproperty","subprotocol":"sse"}]}}}`))
	})
	mux.HandleFunc("/error", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "missing", 404) })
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
	ds, e := c.devices(context.Background())
	if e != nil || len(ds) != 1 || ds[0].Value != json.Number("17.25") {
		t.Fatalf("fallback lost: %v %v", ds, e)
	}
}

func TestOriginalLexicalAdmissionCap(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/td", func(w http.ResponseWriter, r *http.Request) {
		props := map[string]any{"a": map[string]any{"type": "number", "forms": []map[string]any{{"href": "/event", "op": "observeproperty", "subprotocol": "sse"}}}}
		for n := 0; n < 33; n++ {
			props[fmt.Sprintf("b%02d", n)] = map[string]any{"type": "number", "forms": []map[string]any{{"href": "/value"}}}
		}
		json.NewEncoder(w).Encode(map[string]any{"id": "urn:cap", "properties": props})
	})
	mux.HandleFunc("/value", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("0")) })
	mux.HandleFunc("/event", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: 1\n\n"))
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	c, e := newServiceClient(map[string]any{"base_url": s.URL + "/td"})
	if e != nil {
		t.Fatal(e)
	}
	ds, e := c.devices(context.Background())
	if e != nil || len(ds) != 32 || ds[0].Type != "a" || ds[31].Type != "b30" {
		t.Fatalf("admission cap changed: %v %v", ds, e)
	}
}
