package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

type handler struct {
	info      sdk.ConnectorInfo
	mu        sync.RWMutex
	bound     map[string]map[string]any
	tokens    map[string]string
	clients   map[string]mqtt.Client
	sessions  map[string]*cameraSession
	reconcile chan struct{}
}
type cameraSession struct {
	mu           sync.Mutex
	client       *ONVIFClient
	subscription *PullSubscription
}

func newHandler(info sdk.ConnectorInfo) *handler {
	return &handler{info: info, bound: map[string]map[string]any{}, tokens: map[string]string{}, clients: map[string]mqtt.Client{}, sessions: map[string]*cameraSession{}, reconcile: make(chan struct{}, 1)}
}
func property(title, typ string) map[string]any { return map[string]any{"title": title, "type": typ} }
func (h *handler) FormConfig(context.Context) (sdk.FormConfig, error) {
	p := map[string]any{
		"mode":     map[string]any{"type": "string", "title": "接入方式", "enum": []string{"onvif", "rtsp"}, "default": "onvif"},
		"endpoint": property("ONVIF 设备服务地址（指定地址接入）", "string"),
		"username": property("摄像头账号", "string"), "password": map[string]any{"type": "string", "title": "摄像头密码", "inputType": "password"},
		"rtsp_uri": property("纯 RTSP 主流地址（不填账号密码）", "string"), "sub_rtsp_uri": property("纯 RTSP 辅流地址（可选）", "string"),
		"events_enabled":      map[string]any{"type": "boolean", "title": "订阅 ONVIF 移动告警", "default": false},
		"discovery_enabled":   map[string]any{"type": "boolean", "title": "已授权在所选局域网接口发现设备", "default": false},
		"discovery_interface": property("发现使用的本机网络接口名称", "string"),
	}
	return sdk.FormConfig{Schema: map[string]any{"type": "object", "title": "ONVIF / RTSP 摄像头接入", "properties": p, "required": []string{"mode"}}}, nil
}
func (h *handler) FormConfigFor(ctx context.Context, r sdk.FormConfigRequest) (sdk.FormConfig, error) {
	if r.FormType == "CFG" {
		return sdk.FormConfig{Schema: map[string]any{"type": "object", "title": "摄像头配置", "properties": map[string]any{"main_profile": property("主流 Profile Token（空则按分辨率选择）", "string"), "sub_profile": property("辅流 Profile Token（可选）", "string")}}}, nil
	}
	return h.FormConfig(ctx)
}
func (h *handler) RawFormDataFor(_ context.Context, r sdk.FormConfigRequest) (any, bool, error) {
	if r.FormType == "VCRT" {
		return map[string]any{}, true, nil
	}
	return nil, false, nil
}
func value(m map[string]any, k string) string { s, _ := m[k].(string); return strings.TrimSpace(s) }

// Credentials are opaque strings; whitespace may be part of a valid password.
func credential(m map[string]any, k string) string { s, _ := m[k].(string); return s }
func flag(m map[string]any, k string) bool         { b, _ := m[k].(bool); return b }
func marshal(v any) string                         { b, _ := json.Marshal(v); return string(b) }
func clone(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}
func deviceNumber(id string) string { return fmt.Sprintf("onvif-%x", sha256.Sum256([]byte(id)))[:30] }

// Public metadata never contains URI userinfo, query parameters or fragments.
func publicURI(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.Host == "" {
		return ""
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	return u.String()
}
func validateRTSP(raw string) error {
	u, e := url.Parse(raw)
	if e != nil || u.Host == "" || (u.Scheme != "rtsp" && u.Scheme != "rtsps") || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("RTSP URI must have rtsp(s) scheme and no embedded credentials or fragment")
	}
	for k := range u.Query() {
		if sensitiveKey(k) {
			return fmt.Errorf("RTSP URI credentials must use separate fields")
		}
	}
	return nil
}
func sensitiveKey(k string) bool {
	k = strings.ToLower(k)
	for _, s := range []string{"pass", "token", "secret", "auth", "key", "user", "credential"} {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}
func validateConfig(cfg map[string]any) error {
	switch value(cfg, "mode") {
	case "rtsp":
		if e := validateRTSP(value(cfg, "rtsp_uri")); e != nil {
			return e
		}
		if s := value(cfg, "sub_rtsp_uri"); s != "" {
			return validateRTSP(s)
		}
		return nil
	case "", "onvif":
		_, e := NewONVIFClient(value(cfg, "endpoint"), credential(cfg, "username"), credential(cfg, "password"))
		return e
	default:
		return fmt.Errorf("mode must be onvif or rtsp")
	}
}
func (h *handler) ListDevices(ctx context.Context, r sdk.DeviceListRequest) (sdk.DeviceListResponse, error) {
	var cfg map[string]any
	if json.Unmarshal([]byte(r.Voucher), &cfg) != nil {
		return sdk.DeviceListResponse{}, fmt.Errorf("invalid access point configuration")
	}
	list := []sdk.DiscoveredDevice{}
	if value(cfg, "endpoint") != "" || value(cfg, "mode") == "rtsp" {
		if e := validateConfig(cfg); e != nil {
			return sdk.DeviceListResponse{}, e
		}
		cfg = clone(cfg)
		cfg["discovery_enabled"] = false
		data, e := inspectCamera(ctx, cfg, nil)
		if e != nil {
			return sdk.DeviceListResponse{}, e
		}
		target := value(cfg, "endpoint")
		if value(cfg, "mode") == "rtsp" {
			target = value(cfg, "rtsp_uri")
		}
		name := value(data, "model")
		if name == "" {
			name = "网络摄像头"
		}
		// Credentials stay in the access-point voucher and never in discovered metadata.
		pc := map[string]any{"endpoint": value(cfg, "endpoint"), "mode": value(cfg, "mode")}
		list = append(list, sdk.DiscoveredDevice{DeviceName: name, DeviceNumber: deviceNumber(target), Description: "ONVIF / RTSP camera", ProtocolConfig: marshal(pc), AdditionalInfo: marshal(data)})
	} else if flag(cfg, "discovery_enabled") {
		devices, e := Discover(ctx, DiscoveryOptions{Enabled: true, Interface: value(cfg, "discovery_interface"), Timeout: 3 * time.Second})
		if e != nil {
			return sdk.DeviceListResponse{}, e
		}
		for _, d := range devices {
			endpoint := d.Endpoint
			identity := d.Address
			if identity == "" {
				identity = endpoint
			}
			list = append(list, sdk.DiscoveredDevice{DeviceName: "ONVIF 摄像头", DeviceNumber: deviceNumber(identity), ProtocolConfig: marshal(map[string]any{"mode": "onvif", "endpoint": endpoint}), Description: "WS-Discovery candidate; authenticate after selection"})
		}
	} else {
		return sdk.DeviceListResponse{}, fmt.Errorf("provide an endpoint / RTSP URI or explicitly enable authorized interface discovery")
	}
	sort.Slice(list, func(i, j int) bool { return list[i].DeviceNumber < list[j].DeviceNumber })
	p, n := r.Page, r.PageSize
	if p < 1 {
		p = 1
	}
	if n < 1 {
		n = 10
	}
	if n > 100 {
		n = 100
	}
	start := (p - 1) * n
	if start > len(list) || start < 0 {
		start = len(list)
	}
	end := start + n
	if end > len(list) {
		end = len(list)
	}
	return sdk.DeviceListResponse{Total: len(list), List: list[start:end]}, nil
}
func (h *handler) OnDeviceAdd(ctx context.Context, r sdk.DeviceAddRequest) error {
	if e := validateConfig(r.DeviceConfig); e != nil {
		return e
	}
	h.remove(ctx, r.DeviceID)
	h.mu.Lock()
	h.bound[r.DeviceID] = clone(r.DeviceConfig)
	h.tokens[r.DeviceID] = r.AccessToken
	h.sessions[r.DeviceID] = &cameraSession{}
	h.mu.Unlock()
	return nil
}
func (h *handler) OnConfigUpdate(ctx context.Context, r sdk.ConfigUpdateRequest) error {
	h.mu.RLock()
	token := h.tokens[r.DeviceID]
	h.mu.RUnlock()
	return h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: r.DeviceID, DeviceConfig: r.DeviceConfig, AccessToken: token})
}
func (h *handler) remove(ctx context.Context, id string) {
	h.mu.Lock()
	s := h.sessions[id]
	c := h.clients[id]
	delete(h.bound, id)
	delete(h.tokens, id)
	delete(h.sessions, id)
	delete(h.clients, id)
	h.mu.Unlock()
	if c != nil {
		c.Disconnect(100)
	}
	if s != nil {
		s.mu.Lock()
		if s.subscription != nil {
			_ = s.subscription.Unsubscribe(ctx)
		}
		s.mu.Unlock()
	}
}
func (h *handler) OnDeviceDelete(ctx context.Context, r sdk.DeviceDeleteRequest) error {
	h.remove(ctx, r.DeviceID)
	return nil
}
func (h *handler) OnEvent(context.Context, sdk.EventNotification) error {
	select {
	case h.reconcile <- struct{}{}:
	default:
	}
	return nil
}
func (h *handler) snapshot() (map[string]map[string]any, map[string]string) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	a := map[string]map[string]any{}
	b := map[string]string{}
	for id, c := range h.bound {
		a[id] = clone(c)
		b[id] = h.tokens[id]
	}
	return a, b
}
func (h *handler) runTelemetry(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			configs, _ := h.snapshot()
			clean, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			for id := range configs {
				h.remove(clean, id)
			}
			cancel()
			return
		case <-t.C:
			h.publishTelemetry(ctx)
		}
	}
}
func (h *handler) publishTelemetry(ctx context.Context) {
	configs, tokens := h.snapshot()
	var wg sync.WaitGroup
	limit := make(chan struct{}, 8)
	for id, cfg := range configs {
		select {
		case limit <- struct{}{}:
		case <-ctx.Done():
			return
		}
		wg.Add(1)
		go func(id string, cfg map[string]any) {
			defer wg.Done()
			defer func() { <-limit }()
			h.mu.RLock()
			s := h.sessions[id]
			h.mu.RUnlock()
			if s == nil {
				return
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			data, e := inspectCamera(ctx, cfg, s)
			if e != nil {
				data = map[string]any{"online": false, "observed_at": time.Now().UTC().Format(time.RFC3339Nano), "connection_error": true, "motion_supported": false, "media_error": false, "event_error": false}
			}
			h.mu.RLock()
			current := h.sessions[id] == s
			h.mu.RUnlock()
			if !current {
				return
			}
			m := h.mqttClient(id, tokens[id])
			if m == nil {
				return
			}
			payload, _ := json.Marshal(data)
			t := m.Publish("devices/telemetry", 0, false, payload)
			if !t.WaitTimeout(3*time.Second) || t.Error() != nil {
				return
			}
			status := "0"
			if data["online"] == true {
				status = "1"
			}
			m.Publish("devices/status/"+id, 0, false, status).WaitTimeout(time.Second)
		}(id, cfg)
	}
	wg.Wait()
}
func (h *handler) mqttClient(id, token string) mqtt.Client {
	h.mu.Lock()
	defer h.mu.Unlock()
	if token == "" || h.tokens[id] != token || h.info.MQTTBroker == "" {
		return nil
	}
	if c := h.clients[id]; c != nil {
		if c.IsConnected() {
			return c
		}
		c.Disconnect(100)
		delete(h.clients, id)
	}
	opts := mqtt.NewClientOptions().AddBroker(h.info.MQTTBroker).SetClientID("onvif-" + id).SetUsername(token).SetConnectTimeout(3 * time.Second).SetAutoReconnect(false)
	c := mqtt.NewClient(opts)
	t := c.Connect()
	if !t.WaitTimeout(4*time.Second) || t.Error() != nil {
		return nil
	}
	h.clients[id] = c
	return c
}
