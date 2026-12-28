package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDestinationAllowlistAndRedirect(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("unauthorized endpoint contacted") }))
	defer s.Close()
	t.Setenv("DEVICE_ALLOWED_CIDRS", "192.0.2.1/32")
	c, e := safeClient()
	if e != nil {
		t.Fatal(e)
	}
	var out any
	if e = getJSON(context.Background(), c, s.URL, nil, &out); e == nil {
		t.Fatal("out of scope destination accepted")
	}
	t.Setenv("DEVICE_ALLOWED_CIDRS", "0.0.0.0/0")
	if _, e = safeClient(); e == nil {
		t.Fatal("wildcard network permitted")
	}
}
