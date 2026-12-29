package main

import (
	"context"
	"os"
	"testing"
)

// Explicit opt-in for an authorized local go2rtc route. Normal test runs never
// probe the LAN. Credentials, if needed, stay in the environment and test errors
// do not print the endpoint or configuration.
func TestLiveGo2RTCControlPath(t *testing.T) {
	raw := os.Getenv("ONVIF_TEST_RTSP_URI")
	if raw == "" {
		t.Skip("set ONVIF_TEST_RTSP_URI for an authorized live media route")
	}
	cfg := map[string]any{"mode": "rtsp", "rtsp_uri": raw, "username": os.Getenv("ONVIF_TEST_RTSP_USERNAME"), "password": os.Getenv("ONVIF_TEST_RTSP_PASSWORD")}
	if e := validateConfig(cfg); e != nil {
		t.Fatal("invalid live RTSP configuration")
	}
	data, e := inspectCamera(context.Background(), cfg, nil)
	if e != nil {
		t.Fatalf("live RTSP DESCRIBE failed: %v", e)
	}
	if data["online"] != true || data["motion_supported"] != false || data["main_stream_uri"] != publicURI(raw) {
		t.Fatal("live RTSP mapping differs from expected control-path status")
	}
}
