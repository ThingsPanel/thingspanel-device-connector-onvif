package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestONVIFProtocolMock(t *testing.T) {
	var calls int
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Content-Type") == "" {
			t.Error("missing soap content type")
		}
		switch {
		case strings.Contains(r.Header.Get("Content-Type"), "GetDeviceInformation"):
			w.Write([]byte(`<Envelope><Body><GetDeviceInformationResponse><Manufacturer>Mock-A</Manufacturer><Model>A1</Model></GetDeviceInformationResponse></Body></Envelope>`))
		case strings.Contains(r.Header.Get("Content-Type"), "GetProfiles"):
			w.Write([]byte(`<Envelope><Profiles token="main"><Name>Main</Name><VideoEncoderConfiguration><Resolution><Width>1920</Width><Height>1080</Height></Resolution></VideoEncoderConfiguration></Profiles><Profiles token="sub"><Name>Sub</Name></Profiles></Envelope>`))
		default:
			w.Write([]byte(`<Envelope><Body/></Envelope>`))
		}
	}))
	defer s.Close()
	c, e := NewONVIFClient(s.URL, "admin", "secret")
	if e != nil {
		t.Fatal(e)
	}
	d, e := c.DeviceInformation(context.Background())
	if e != nil || d.Manufacturer != "Mock-A" {
		t.Fatalf("device: %+v %v", d, e)
	}
	p, e := c.Profiles(context.Background(), s.URL)
	if e != nil || len(p) != 2 || p[0].Width != 1920 {
		t.Fatalf("profiles: %+v %v", p, e)
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}
func TestNoCredentialLeakOrCrossDevice(t *testing.T) {
	for _, raw := range []string{"http://admin:secret@localhost/device", "http://localhost/?password=secret", "http://localhost/?access_token=secret"} {
		if _, e := NewONVIFClient(raw, "", ""); e == nil {
			t.Fatal("accepted unsafe endpoint")
		}
	}
	c, _ := NewONVIFClient("http://localhost/device", "admin", "secret")
	if _, e := c.soap(context.Background(), "http://127.0.0.1/device", "action", "body"); e == nil {
		t.Fatal("accepted cross-device endpoint")
	}
	c.HTTP.Timeout = time.Millisecond
	if _, e := c.DeviceInformation(context.Background()); e == nil || strings.Contains(e.Error(), "secret") {
		t.Fatal("unsafe error")
	}
}
func TestDigestStandardAuthentication(t *testing.T) {
	for _, algorithm := range []string{"MD5", "SHA-256", "MD5-sess", "SHA-256-sess"} {
		h, e := digestAuthorization(`Digest realm="camera", nonce="abc", qop="auth,auth-int", algorithm=`+algorithm, "admin", "password", "POST", "/onvif/device")
		if e != nil || !strings.Contains(h, "response=") || strings.Contains(h, "password") {
			t.Fatalf("digest %s: %v", algorithm, e)
		}
	}
	if _, e := digestAuthorization(`Digest realm="x", nonce="x", qop="auth-int"`, "u", "p", "POST", "/"); e == nil {
		t.Fatal("unsupported qop accepted")
	}
}
func TestMotionTimeSemantics(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<Envelope><NotificationMessage><Topic>tns:RuleEngine/CellMotionDetector/Motion</Topic><Message><Message UtcTime="2026-12-28T12:00:00+08:00" PropertyOperation="Changed"><Data><SimpleItem Name="IsMotion" Value="true"/></Data></Message></Message></NotificationMessage><NotificationMessage><Topic>tns:VideoSource/MotionAlarm</Topic><Message UtcTime="invalid"><SimpleItem Name="State" Value="true"/></Message></NotificationMessage></Envelope>`))
	}))
	defer s.Close()
	c, _ := NewONVIFClient(s.URL, "", "")
	sub := &PullSubscription{client: c, Address: s.URL}
	events, e := sub.Pull(context.Background())
	if e != nil || len(events) != 1 || !events[0].Value || events[0].Time.Hour() != 4 {
		t.Fatalf("events %+v %v", events, e)
	}
}
func TestSubscriptionClockSkew(t *testing.T) {
	n, _ := parseXML([]byte(`<R><CurrentTime>2000-01-01T00:00:00Z</CurrentTime><TerminationTime>2000-01-01T00:01:00Z</TerminationTime></R>`))
	d := time.Until(subscriptionExpiry(n))
	if d < 59*time.Second || d > 61*time.Second {
		t.Fatal(d)
	}
}
func TestDiscoveryRequiresAuthorization(t *testing.T) {
	for _, o := range []DiscoveryOptions{{}, {Enabled: true}, {Enabled: true, Interface: "lo0", Timeout: 11 * time.Second}} {
		if _, e := Discover(context.Background(), o); e == nil {
			t.Fatal("unsafe discovery accepted")
		}
	}
}
func TestSubscriptionLifecycleMock(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		action := r.Header.Get("Content-Type")
		switch {
		case strings.Contains(action, "CreatePullPointSubscriptionRequest"):
			w.Write([]byte(`<Envelope><CreatePullPointSubscriptionResponse><SubscriptionReference><Address>` + server.URL + `/pull</Address></SubscriptionReference><CurrentTime>2020-01-01T00:00:00Z</CurrentTime><TerminationTime>2020-01-01T00:01:00Z</TerminationTime></CreatePullPointSubscriptionResponse></Envelope>`))
		case strings.Contains(action, "RenewRequest"):
			w.Write([]byte(`<Envelope><RenewResponse><CurrentTime>2020-01-01T00:00:00Z</CurrentTime><TerminationTime>2020-01-01T00:02:00Z</TerminationTime></RenewResponse></Envelope>`))
		default:
			w.Write([]byte(`<Envelope/>`))
		}
	}))
	defer server.Close()
	c, _ := NewONVIFClient(server.URL, "", "")
	s, e := c.CreateSubscription(context.Background(), server.URL)
	if e != nil {
		t.Fatal(e)
	}
	if time.Until(s.Expires) < 59*time.Second {
		t.Fatal("subscription expiry")
	}
	if e = s.Renew(context.Background()); e != nil || time.Until(s.Expires) < 119*time.Second {
		t.Fatalf("renew %v", e)
	}
	if e = s.Unsubscribe(context.Background()); e != nil {
		t.Fatal(e)
	}
}
func TestSubscriptionFaultAndUnsafeReference(t *testing.T) {
	for _, body := range []string{`<Envelope><Fault><Reason>secret password</Reason></Fault></Envelope>`, `<Envelope><Address>http://other-device/pull</Address></Envelope>`} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
		c, _ := NewONVIFClient(s.URL, "", "")
		_, e := c.CreateSubscription(context.Background(), s.URL)
		s.Close()
		if e == nil || strings.Contains(e.Error(), "secret") {
			t.Fatalf("subscription response: %v", e)
		}
	}
}
