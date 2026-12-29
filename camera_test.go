package main

import (
	"context"
	"encoding/json"
	mqtt "github.com/eclipse/paho.mqtt.golang"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCameraFullLifecycle(t *testing.T) {
	var server *httptest.Server
	created, pulled, unsub := 0, 0, 0
	renewFail, deviceFail := false, false
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body := string(b)
		action := r.Header.Get("Content-Type")
		reply := "<Envelope/>"
		switch {
		case strings.Contains(action, "GetDeviceInformation"):
			if deviceFail {
				w.WriteHeader(503)
				return
			}
			reply = `<E><Manufacturer>Brand-A</Manufacturer><Model>Dual</Model></E>`
		case strings.Contains(action, "GetServices"):
			reply = `<E><Service><Namespace>` + mediaNS + `</Namespace><XAddr>` + server.URL + `/media</XAddr></Service><Service><Namespace>` + eventNS + `</Namespace><XAddr>` + server.URL + `/events</XAddr></Service></E>`
		case strings.Contains(action, "GetProfiles"):
			reply = `<E><Profiles token="sub"><Name>Sub</Name><Width>640</Width><Height>360</Height></Profiles><Profiles token="main"><Name>Main</Name><Width>1920</Width><Height>1080</Height></Profiles></E>`
		case strings.Contains(action, "GetStreamUri"):
			token := "sub"
			if strings.Contains(body, "<ProfileToken>main</ProfileToken>") {
				token = "main"
			}
			reply = `<E><Uri>rtsp://127.0.0.1/` + token + `?channel=1</Uri></E>`
		case strings.Contains(action, "CreatePullPointSubscriptionRequest"):
			created++
			reply = `<E><SubscriptionReference><Address>` + server.URL + `/pull</Address><ReferenceParameters><SubscriptionID xmlns="urn:camera">opaque-id</SubscriptionID></ReferenceParameters></SubscriptionReference><CurrentTime>2020-01-01T00:00:00Z</CurrentTime><TerminationTime>2020-01-01T00:01:00Z</TerminationTime></E>`
		case strings.Contains(action, "PullMessagesRequest"):
			pulled++
			if !strings.Contains(body, "PT2S") || !strings.Contains(body, "opaque-id") || !strings.Contains(body, "IsReferenceParameter") {
				t.Error("missing bounded pull or subscription reference header")
			}
			reply = `<E><NotificationMessage><Topic>RuleEngine/Motion</Topic><Message UtcTime="2026-12-28T01:02:03Z" PropertyOperation="Changed"><Data><SimpleItem Name="IsMotion" Value="true"/></Data></Message></NotificationMessage></E>`
		case strings.Contains(action, "RenewRequest"):
			if renewFail {
				w.WriteHeader(500)
				return
			}
			reply = `<E><CurrentTime>2020-01-01T00:00:00Z</CurrentTime><TerminationTime>2020-01-01T00:01:00Z</TerminationTime></E>`
		case strings.Contains(action, "UnsubscribeRequest"):
			unsub++
		}
		w.Write([]byte(reply))
	}))
	defer server.Close()
	cfg := map[string]any{"mode": "onvif", "endpoint": server.URL, "events_enabled": true}
	session := &cameraSession{}
	data, e := inspectCamera(context.Background(), cfg, session)
	if e != nil || data["online"] != true || data["motion"] != true || data["main_stream_uri"] != "rtsp://127.0.0.1/main" || data["sub_stream_uri"] != "rtsp://127.0.0.1/sub" {
		t.Fatalf("inspection %+v %v", data, e)
	}
	session.subscription.Expires = time.Now()
	renewFail = true
	data, e = inspectCamera(context.Background(), cfg, session)
	if e != nil || data["event_error"] != true || session.subscription != nil || unsub != 1 {
		t.Fatalf("renew failure %+v %v", data, e)
	}
	current := clone(data)
	renewFail = false
	data, e = inspectCamera(context.Background(), cfg, session)
	if e != nil || created != 2 || pulled != 2 || data["motion_supported"] != true {
		t.Fatal("subscription did not rebuild")
	}
	for k, v := range data {
		current[k] = v
	}
	if current["event_error"] != false || current["media_error"] != false || current["connection_error"] != false {
		t.Fatal("recovered event check retained stale error flags")
	}
	h := newHandler(sdk.ConnectorInfo{MQTTBroker: "tcp://synthetic-unused"})
	if e = h.OnDeviceAdd(context.Background(), sdk.DeviceAddRequest{DeviceID: "cam", DeviceConfig: cfg, AccessToken: "synthetic-device-token"}); e != nil {
		t.Fatal(e)
	}
	recorder := &cameraMQTTRecorder{}
	h.clients["cam"] = recorder
	h.sessions["cam"] = session
	deviceFail = true
	h.publishTelemetry(context.Background())
	if len(recorder.payloads) != 1 {
		t.Fatal("offline telemetry not published")
	}
	offline := recorder.payloads[0]
	if offline["online"] != false || offline["connection_error"] != true || offline["motion_supported"] != false || offline["media_error"] != false || offline["event_error"] != false {
		t.Fatal("offline payload retained misleading error flags")
	}
	for _, key := range []string{"motion", "motion_time", "motion_events"} {
		if _, exists := offline[key]; exists {
			t.Fatal("offline payload invented a motion transition")
		}
	}
	lastMotion, lastTime := current["motion"], current["motion_time"]
	for k, v := range offline {
		current[k] = v
	}
	if current["motion"] != lastMotion || current["motion_time"] != lastTime {
		t.Fatal("offline merge changed last actual motion")
	}
	deviceFail = false
	h.publishTelemetry(context.Background())
	if len(recorder.payloads) != 2 {
		t.Fatal("recovered telemetry missing")
	}
	for k, v := range recorder.payloads[1] {
		current[k] = v
	}
	if current["online"] != true || current["connection_error"] != false || current["media_error"] != false || current["event_error"] != false {
		t.Fatal("recovered telemetry did not clear error flags")
	}
}
func TestBindingUpdateDeleteAndNotification(t *testing.T) {
	h := newHandler(sdk.ConnectorInfo{})
	ctx := context.Background()
	cfg := map[string]any{"mode": "rtsp", "rtsp_uri": "rtsp://127.0.0.1/main"}
	if e := h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: "cam", DeviceConfig: cfg, AccessToken: "device-secret"}); e != nil {
		t.Fatal(e)
	}
	old := h.sessions["cam"]
	cfg["rtsp_uri"] = "rtsp://127.0.0.1/sub"
	if e := h.OnConfigUpdate(ctx, sdk.ConfigUpdateRequest{DeviceID: "cam", DeviceConfig: cfg}); e != nil {
		t.Fatal(e)
	}
	if h.sessions["cam"] == old || h.tokens["cam"] != "device-secret" {
		t.Fatal("update failed to replace session or preserve token")
	}
	if e := h.OnEvent(ctx, sdk.EventNotification{}); e != nil {
		t.Fatal(e)
	}
	select {
	case <-h.reconcile:
	default:
		t.Fatal("notification did not request readback")
	}
	if e := h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: "cam"}); e != nil || len(h.bound) != 0 || len(h.sessions) != 0 || len(h.tokens) != 0 {
		t.Fatal("unbind retained runtime state")
	}
	if got := publicURI("rtsp://admin:secret@127.0.0.1/main?token=secret#secret"); got != "rtsp://127.0.0.1/main" {
		t.Fatal("unsafe public URI")
	}
}
func TestSilentPullCompletesNormally(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "PT2S") {
			t.Error("unbounded pull")
		}
		w.Write([]byte(`<Envelope><PullMessagesResponse/></Envelope>`))
	}))
	defer server.Close()
	c, _ := NewONVIFClient(server.URL, "", "")
	s := &PullSubscription{client: c, Address: server.URL}
	events, e := s.Pull(context.Background())
	if e != nil || len(events) != 0 {
		t.Fatal("silent subscription falsely failed")
	}
}
func TestRestartReconcileReadback(t *testing.T) {
	response := `{"data":[{"voucher":{"mode":"rtsp","rtsp_uri":"rtsp://127.0.0.1/main","username":"camera-user","password":"camera-secret"},"devices":[{"id":"cam","device_number":"camera-01","protocol_config":{},"voucher":{"username":"device-token"}}]}]}`
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/v1/plugin/service/access/list" || r.Header.Get("Authorization") != "Bearer runtime-test" {
			t.Error("wrong platform readback request")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(response))
	}))
	defer server.Close()
	info := sdk.ConnectorInfo{BackendURL: server.URL, RuntimeToken: "runtime-test", ServiceIdentifier: "onvif"}
	platform := sdk.NewPlatformClient(info, server.Client())
	h := newHandler(info)
	if e := reconcileOnce(context.Background(), platform, h); e != nil {
		t.Fatal(e)
	}
	if h.tokens["cam"] != "device-token" || value(h.bound["cam"], "username") != "camera-user" || value(h.bound["cam"], "password") != "camera-secret" {
		t.Fatal("restarted binding mixed camera and platform credentials")
	}
	session := h.sessions["cam"]
	if e := reconcileOnce(context.Background(), platform, h); e != nil || h.sessions["cam"] != session {
		t.Fatal("unchanged readback replaced runtime session")
	}
	response = `{"data":[]}`
	if e := reconcileOnce(context.Background(), platform, h); e != nil || len(h.bound) != 0 {
		t.Fatal("removed platform binding not reconciled")
	}
	if calls != 3 {
		t.Fatal(calls)
	}
}
func TestONVIFThreeBrandStylesSimulated(t *testing.T) {
	for _, style := range []struct {
		name, prefix      string
		fallback, reverse bool
	}{{"style-A", "tt", false, false}, {"style-B", "schema", true, true}, {"style-C", "", false, true}} {
		t.Run(style.name, func(t *testing.T) {
			var server *httptest.Server
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				action := r.Header.Get("Content-Type")
				reply := "<E/>"
				switch {
				case strings.Contains(action, "GetDeviceInformation"):
					reply = "<E><Manufacturer>Simulated style</Manufacturer><Model>Camera</Model></E>"
				case strings.Contains(action, "GetServices"):
					if style.fallback {
						w.WriteHeader(500)
						return
					}
					reply = "<E><Service><Namespace>" + mediaNS + "</Namespace><XAddr>" + server.URL + "</XAddr></Service><Service><Namespace>" + eventNS + "</Namespace><XAddr>" + server.URL + "</XAddr></Service></E>"
				case strings.Contains(action, "GetCapabilities"):
					reply = "<E><Capabilities><Media><XAddr>" + server.URL + "</XAddr></Media></Capabilities></E>"
				case strings.Contains(action, "GetProfiles"):
					p := style.prefix
					tag := func(name string) string {
						if p != "" {
							return p + ":" + name
						}
						return name
					}
					profile := func(token, width, height string) string {
						return "<" + tag("Profiles") + " token=\"" + token + "\"><" + tag("Name") + ">" + token + "</" + tag("Name") + "><" + tag("Width") + ">" + width + "</" + tag("Width") + "><" + tag("Height") + ">" + height + "</" + tag("Height") + "></" + tag("Profiles") + ">"
					}
					a, b := profile("main", "1920", "1080"), profile("sub", "640", "360")
					if style.reverse {
						a, b = b, a
					}
					ns := ""
					if p != "" {
						ns = " xmlns:" + p + "=\"http://www.onvif.org/ver10/schema\""
					}
					reply = "<E" + ns + ">" + a + b + "</E>"
				case strings.Contains(action, "GetStreamUri"):
					body, _ := io.ReadAll(r.Body)
					token := "sub"
					if strings.Contains(string(body), ">main</ProfileToken>") {
						token = "main"
					}
					reply = "<E><Uri>rtsp://127.0.0.1/" + token + "</Uri></E>"
				}
				w.Write([]byte(reply))
			}))
			defer server.Close()
			data, e := inspectCamera(context.Background(), map[string]any{"mode": "onvif", "endpoint": server.URL}, nil)
			if e != nil || data["main_stream_uri"] != "rtsp://127.0.0.1/main" || data["sub_stream_uri"] != "rtsp://127.0.0.1/sub" {
				t.Fatalf("simulated style failed: %+v %v", data, e)
			}
		})
	}
}

// Capture the actual service telemetry publication without opening a broker.
type cameraMQTTRecorder struct {
	mqtt.Client
	payloads []map[string]any
}

func (*cameraMQTTRecorder) IsConnected() bool { return true }
func (c *cameraMQTTRecorder) Publish(topic string, _ byte, _ bool, payload interface{}) mqtt.Token {
	if topic == "devices/telemetry" {
		var data map[string]any
		if b, ok := payload.([]byte); ok {
			_ = json.Unmarshal(b, &data)
		}
		c.payloads = append(c.payloads, data)
	}
	done := make(chan struct{})
	close(done)
	return cameraReadyToken{done}
}

type cameraReadyToken struct{ done chan struct{} }

func (cameraReadyToken) Wait() bool                     { return true }
func (cameraReadyToken) WaitTimeout(time.Duration) bool { return true }
func (cameraReadyToken) Error() error                   { return nil }
func (t cameraReadyToken) Done() <-chan struct{}        { return t.done }
