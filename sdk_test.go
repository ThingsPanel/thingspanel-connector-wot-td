package main

import (
	"context"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSDKEntryAndLifecycle(t *testing.T) {
	info := sdk.ConnectorInfo{ServiceIdentifier: "test", InstanceID: "fixture"}
	h := newHandler(info)
	server := sdk.NewServer(info, h)
	for _, path := range []string{"/health", "/api/v1/form/config", "/api/v1/form/config?form_type=VCRT", "/api/v1/form/config?form_type=CFG"} {
		r := httptest.NewRecorder()
		server.ServeHTTP(r, httptest.NewRequest(http.MethodGet, path, nil))
		if r.Code != 200 {
			t.Fatalf("%s %d", path, r.Code)
		}
	}
	ctx := context.Background()
	h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "fixture", AccessToken: "token", DeviceConfig: map[string]any{"remote_id": "one"}})
	c, tok := h.snapshot()
	if c["fixture"]["remote_id"] != "one" || tok["fixture"] != "token" {
		t.Fatal("add")
	}
	h.OnConfigUpdate(ctx, sdk.ConfigUpdateRequest{DeviceID: "fixture", DeviceConfig: map[string]any{"remote_id": "two"}})
	c, _ = h.snapshot()
	if c["fixture"]["remote_id"] != "two" {
		t.Fatal("update")
	}
	h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: "fixture"})
	c, tok = h.snapshot()
	if len(c) != 0 || len(tok) != 0 {
		t.Fatal("delete")
	}
}
