package main

// Independent implementation from ONVIF Core, Media and Events public contracts:
// https://www.onvif.org/specs/core/ONVIF-Core-Specification.pdf
// https://www.onvif.org/ver10/media/wsdl/media.wsdl
// https://www.onvif.org/ver10/events/wsdl/event.wsdl
import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const devNS = "http://www.onvif.org/ver10/device/wsdl"
const mediaNS = "http://www.onvif.org/ver10/media/wsdl"
const eventNS = "http://www.onvif.org/ver10/events/wsdl"

type ONVIFClient struct {
	Endpoint, Username string
	password           string
	HTTP               *http.Client
}
type DeviceInfo struct{ Manufacturer, Model, FirmwareVersion, SerialNumber, HardwareId string }
type ServiceEndpoints struct{ Media, Events string }
type MediaProfile struct {
	Token         string
	Name          string
	Width, Height int
}
type MotionEvent struct {
	Topic     string
	Value     bool
	Time      time.Time
	Operation string
}
type soapReferenceKey struct{}

type PullSubscription struct {
	client              *ONVIFClient
	Address             string
	Expires             time.Time
	ReferenceParameters string
}

func validURL(raw string, schemes ...string) (*url.URL, error) {
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("invalid endpoint")
	}
	ok := false
	for _, s := range schemes {
		ok = ok || u.Scheme == s
	}
	if !ok {
		return nil, errors.New("unsupported endpoint scheme")
	}
	for k := range u.Query() {
		l := strings.ToLower(k)
		if strings.Contains(l, "pass") || strings.Contains(l, "token") || strings.Contains(l, "auth") || strings.Contains(l, "secret") || strings.Contains(l, "user") {
			return nil, errors.New("sensitive endpoint query forbidden")
		}
	}
	return u, nil
}
func NewONVIFClient(endpoint, username, password string) (*ONVIFClient, error) {
	if _, e := validURL(endpoint, "http", "https"); e != nil {
		return nil, e
	}
	return &ONVIFClient{Endpoint: endpoint, Username: username, password: password, HTTP: &http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect forbidden") }}}, nil
}
func esc(s string) string { var b bytes.Buffer; _ = xml.EscapeText(&b, []byte(s)); return b.String() }
func (c *ONVIFClient) allowed(raw string) error {
	a, e := validURL(raw, "http", "https")
	if e != nil {
		return e
	}
	b, _ := url.Parse(c.Endpoint)
	if !strings.EqualFold(a.Hostname(), b.Hostname()) {
		return errors.New("cross-device endpoint forbidden")
	}
	return nil
}
func (c *ONVIFClient) soap(ctx context.Context, endpoint, action, body string) ([]byte, error) {
	if e := c.allowed(endpoint); e != nil {
		return nil, e
	}
	nonce := make([]byte, 20)
	if _, e := rand.Read(nonce); e != nil {
		return nil, errors.New("nonce unavailable")
	}
	created := time.Now().UTC().Format(time.RFC3339Nano)
	h := sha1.New()
	h.Write(nonce)
	h.Write([]byte(created))
	h.Write([]byte(c.password))
	security := ""
	if c.Username != "" {
		security = `<wsse:Security xmlns:wsse="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd" xmlns:wsu="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-utility-1.0.xsd"><wsse:UsernameToken><wsse:Username>` + esc(c.Username) + `</wsse:Username><wsse:Password Type="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-username-token-profile-1.0#PasswordDigest">` + base64.StdEncoding.EncodeToString(h.Sum(nil)) + `</wsse:Password><wsse:Nonce EncodingType="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-soap-message-security-1.0#Base64Binary">` + base64.StdEncoding.EncodeToString(nonce) + `</wsse:Nonce><wsu:Created>` + created + `</wsu:Created></wsse:UsernameToken></wsse:Security>`
	}
	reference, _ := ctx.Value(soapReferenceKey{}).(string)
	payload := `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:a="http://www.w3.org/2005/08/addressing"><s:Header><a:Action s:mustUnderstand="1">` + esc(action) + `</a:Action><a:To s:mustUnderstand="1">` + esc(endpoint) + `</a:To><a:MessageID>urn:uuid:` + uuidString(nonce[:16]) + `</a:MessageID><a:ReplyTo><a:Address>http://www.w3.org/2005/08/addressing/anonymous</a:Address></a:ReplyTo>` + security + reference + `</s:Header><s:Body>` + body + `</s:Body></s:Envelope>`
	auth := ""
	for attempt := 0; attempt < 2; attempt++ {
		req, e := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(payload))
		if e != nil {
			return nil, errors.New("request invalid")
		}
		req.Header.Set("Content-Type", `application/soap+xml; charset=utf-8; action="`+action+`"`)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, e := c.HTTP.Do(req)
		if e != nil {
			return nil, errors.New("ONVIF transport failed")
		}
		data, e := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if e != nil {
			return nil, errors.New("ONVIF response failed")
		}
		if resp.StatusCode == 401 && attempt == 0 {
			auth, e = digestAuthorization(resp.Header.Get("WWW-Authenticate"), c.Username, c.password, "POST", req.URL.RequestURI())
			if e != nil {
				return nil, e
			}
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("ONVIF HTTP status %d", resp.StatusCode)
		}
		if hasElement(data, "Fault") {
			return nil, errors.New("ONVIF SOAP fault")
		}
		return data, nil
	}
	return nil, errors.New("ONVIF authentication failed")
}

var challengeRE = regexp.MustCompile(`([A-Za-z0-9_-]+)=(?:"([^"]*)"|([^, ]+))`)

func digestAuthorization(ch, user, pass, method, uri string) (string, error) {
	if !strings.HasPrefix(strings.ToLower(ch), "digest ") {
		return "", errors.New("unsupported authentication challenge")
	}
	m := map[string]string{}
	for _, p := range challengeRE.FindAllStringSubmatch(ch, -1) {
		m[strings.ToLower(p[1])] = p[2] + p[3]
	}
	algorithm := strings.ToUpper(m["algorithm"])
	if algorithm == "" {
		algorithm = "MD5"
	}
	hash := func(s string) string {
		if strings.HasPrefix(algorithm, "SHA-256") {
			v := sha256.Sum256([]byte(s))
			return hex.EncodeToString(v[:])
		}
		v := md5.Sum([]byte(s))
		return hex.EncodeToString(v[:])
	}
	if algorithm != "MD5" && algorithm != "MD5-SESS" && algorithm != "SHA-256" && algorithm != "SHA-256-SESS" {
		return "", errors.New("unsupported digest algorithm")
	}
	if m["nonce"] == "" || m["realm"] == "" {
		return "", errors.New("invalid digest challenge")
	}
	qop := ""
	for _, q := range strings.Split(m["qop"], ",") {
		if strings.TrimSpace(q) == "auth" {
			qop = "auth"
		}
	}
	if m["qop"] != "" && qop == "" {
		return "", errors.New("unsupported digest qop")
	}
	n := make([]byte, 16)
	if _, e := rand.Read(n); e != nil {
		return "", e
	}
	cn := hex.EncodeToString(n)
	a1 := hash(user + ":" + m["realm"] + ":" + pass)
	if strings.HasSuffix(algorithm, "-SESS") {
		a1 = hash(a1 + ":" + m["nonce"] + ":" + cn)
	}
	a2 := hash(method + ":" + uri)
	response := hash(a1 + ":" + m["nonce"] + ":" + a2)
	if qop != "" {
		response = hash(a1 + ":" + m["nonce"] + ":00000001:" + cn + ":auth:" + a2)
	}
	quote := strconv.Quote
	out := "Digest username=" + quote(user) + ", realm=" + quote(m["realm"]) + ", nonce=" + quote(m["nonce"]) + ", uri=" + quote(uri) + ", response=" + quote(response) + ", algorithm=" + algorithm
	if qop != "" {
		out += ", qop=auth, nc=00000001, cnonce=" + quote(cn)
	} else if strings.HasSuffix(algorithm, "-SESS") {
		out += ", cnonce=" + quote(cn)
	}
	if m["opaque"] != "" {
		out += ", opaque=" + quote(m["opaque"])
	}
	return out, nil
}

type xmlNode struct {
	XMLName  xml.Name
	Attr     []xml.Attr `xml:",any,attr"`
	Text     string     `xml:",chardata"`
	Children []xmlNode  `xml:",any"`
}

func (n xmlNode) find(name string) []xmlNode {
	var out []xmlNode
	if n.XMLName.Local == name {
		out = append(out, n)
	}
	for _, v := range n.Children {
		out = append(out, v.find(name)...)
	}
	return out
}
func (n xmlNode) value(name string) string {
	a := n.find(name)
	if len(a) > 0 {
		return strings.TrimSpace(a[0].Text)
	}
	return ""
}
func (n xmlNode) attr(name string) string {
	for _, a := range n.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}
func parseXML(b []byte) (xmlNode, error) { var n xmlNode; e := xml.Unmarshal(b, &n); return n, e }
func hasElement(b []byte, name string) bool {
	n, e := parseXML(b)
	return e == nil && len(n.find(name)) > 0
}
func (c *ONVIFClient) DeviceInformation(ctx context.Context) (DeviceInfo, error) {
	b, e := c.soap(ctx, c.Endpoint, devNS+"/GetDeviceInformation", `<GetDeviceInformation xmlns="`+devNS+`"/>`)
	if e != nil {
		return DeviceInfo{}, e
	}
	n, e := parseXML(b)
	return DeviceInfo{n.value("Manufacturer"), n.value("Model"), n.value("FirmwareVersion"), n.value("SerialNumber"), n.value("HardwareId")}, e
}
func (c *ONVIFClient) Services(ctx context.Context) (ServiceEndpoints, error) {
	var out ServiceEndpoints
	b, e := c.soap(ctx, c.Endpoint, devNS+"/GetServices", `<GetServices xmlns="`+devNS+`"><IncludeCapability>false</IncludeCapability></GetServices>`)
	if e == nil {
		n, err := parseXML(b)
		if err != nil {
			return out, errors.New("invalid services XML")
		}
		for _, s := range n.find("Service") {
			a := s.value("XAddr")
			if c.allowed(a) != nil {
				continue
			}
			switch s.value("Namespace") {
			case mediaNS:
				out.Media = a
			case eventNS:
				out.Events = a
			}
		}
	}
	if out.Media != "" && out.Events != "" {
		return out, nil
	}
	b, e = c.soap(ctx, c.Endpoint, devNS+"/GetCapabilities", `<GetCapabilities xmlns="`+devNS+`"><Category>All</Category></GetCapabilities>`)
	if e != nil {
		if out.Media != "" {
			return out, nil
		}
		return out, e
	}
	n, e := parseXML(b)
	for _, entry := range []struct {
		name string
		dest *string
	}{{"Media", &out.Media}, {"Events", &out.Events}} {
		for _, s := range n.find(entry.name) {
			a := s.value("XAddr")
			if c.allowed(a) == nil {
				*entry.dest = a
			}
		}
	}
	return out, e
}
func (c *ONVIFClient) Profiles(ctx context.Context, endpoint string) ([]MediaProfile, error) {
	b, e := c.soap(ctx, endpoint, mediaNS+"/GetProfiles", `<GetProfiles xmlns="`+mediaNS+`"/>`)
	if e != nil {
		return nil, e
	}
	n, e := parseXML(b)
	var out []MediaProfile
	for _, p := range n.find("Profiles") {
		w, _ := strconv.Atoi(p.value("Width"))
		h, _ := strconv.Atoi(p.value("Height"))
		out = append(out, MediaProfile{p.attr("token"), p.value("Name"), w, h})
	}
	return out, e
}
func (c *ONVIFClient) StreamURI(ctx context.Context, endpoint, token string) (string, error) {
	b, e := c.soap(ctx, endpoint, mediaNS+"/GetStreamUri", `<GetStreamUri xmlns="`+mediaNS+`"><StreamSetup><Stream xmlns="http://www.onvif.org/ver10/schema">RTP-Unicast</Stream><Transport xmlns="http://www.onvif.org/ver10/schema"><Protocol>RTSP</Protocol></Transport></StreamSetup><ProfileToken>`+esc(token)+`</ProfileToken></GetStreamUri>`)
	if e != nil {
		return "", e
	}
	n, e := parseXML(b)
	if e != nil {
		return "", errors.New("invalid media XML")
	}
	raw := n.value("Uri")
	u, e := validURL(raw, "rtsp", "rtsps")
	if e != nil {
		return "", errors.New("unsafe stream URI")
	}
	base, _ := url.Parse(c.Endpoint)
	if !strings.EqualFold(u.Hostname(), base.Hostname()) {
		return "", errors.New("cross-device stream URI forbidden")
	}
	return raw, nil
}
func uuidString(b []byte) string {
	b = append([]byte(nil), b...)
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	h := hex.EncodeToString(b)
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
func validSubscriptionTimes(n xmlNode) bool {
	a, e := time.Parse(time.RFC3339Nano, n.value("CurrentTime"))
	b, e2 := time.Parse(time.RFC3339Nano, n.value("TerminationTime"))
	return e == nil && e2 == nil && b.After(a)
}

func subscriptionExpiry(n xmlNode) time.Time {
	current, e := time.Parse(time.RFC3339Nano, n.value("CurrentTime"))
	end, e2 := time.Parse(time.RFC3339Nano, n.value("TerminationTime"))
	if e == nil && e2 == nil && end.After(current) {
		return time.Now().Add(end.Sub(current))
	}
	return time.Now().Add(time.Minute)
}

// namespaceScope preserves explicit prefix bindings, including declarations on
// ancestors of ReferenceParameters, because attribute/text values may be QNames.
func namespaceScope(n xmlNode, parent map[string]string) map[string]string {
	scope := make(map[string]string, len(parent))
	for k, v := range parent {
		scope[k] = v
	}
	for _, a := range n.Attr {
		if a.Name.Space == "" && a.Name.Local == "xmlns" {
			scope[""] = a.Value
		} else if a.Name.Space == "xmlns" {
			scope[a.Name.Local] = a.Value
		} else if a.Name.Space == "" && strings.HasPrefix(a.Name.Local, "xmlns:") {
			scope[strings.TrimPrefix(a.Name.Local, "xmlns:")] = a.Value
		}
	}
	return scope
}
func namespaceDeclaration(a xml.Attr) bool {
	return a.Name.Space == "xmlns" || (a.Name.Space == "" && (a.Name.Local == "xmlns" || strings.HasPrefix(a.Name.Local, "xmlns:")))
}

func referencePrefix(scope map[string]string, namespace string) string {
	if namespace == "http://www.w3.org/XML/1998/namespace" {
		return "xml"
	}
	keys := make([]string, 0, len(scope))
	for k := range scope {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k != "" && k != "xml" && k != "xmlns" && scope[k] == namespace {
			return k
		}
	}
	for suffix := 1; ; suffix++ {
		candidate := fmt.Sprintf("refns%d", suffix)
		if _, exists := scope[candidate]; !exists {
			scope[candidate] = namespace
			return candidate
		}
	}
}

// lexicalReferenceNode preserves the original default namespace context. Using
// expanded XMLName.Space together with a retained xmlns attribute would make
// encoding/xml emit duplicate xmlns attributes. Prefix declarations remain
// lexical declarations so QName-valued data retains its original meaning.
func lexicalReferenceNode(n xmlNode, parent map[string]string, reference bool) xmlNode {
	scope := namespaceScope(n, parent)
	elementName := n.XMLName.Local
	if n.XMLName.Space != scope[""] && n.XMLName.Space != "" {
		elementName = referencePrefix(scope, n.XMLName.Space) + ":" + elementName
	}
	attrs := []xml.Attr{{Name: xml.Name{Local: "xmlns"}, Value: scope[""]}}
	var ordinary []xml.Attr
	for _, a := range n.Attr {
		if namespaceDeclaration(a) {
			continue
		}
		if reference && a.Name.Space == "http://www.w3.org/2005/08/addressing" && a.Name.Local == "IsReferenceParameter" {
			continue
		}
		ordinary = append(ordinary, a)
	}
	if reference {
		ordinary = append(ordinary, xml.Attr{Name: xml.Name{Space: "http://www.w3.org/2005/08/addressing", Local: "IsReferenceParameter"}, Value: "true"})
	}
	for i, a := range ordinary {
		if a.Name.Space == "" {
			continue
		}
		prefix := referencePrefix(scope, a.Name.Space)
		ordinary[i].Name = xml.Name{Local: prefix + ":" + a.Name.Local}
	}
	keys := make([]string, 0, len(scope))
	for k := range scope {
		if k != "" && k != "xml" && k != "xmlns" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		attrs = append(attrs, xml.Attr{Name: xml.Name{Local: "xmlns:" + k}, Value: scope[k]})
	}
	attrs = append(attrs, ordinary...)
	out := xmlNode{XMLName: xml.Name{Local: elementName}, Attr: attrs, Text: n.Text}
	for _, child := range n.Children {
		out.Children = append(out.Children, lexicalReferenceNode(child, scope, false))
	}
	return out
}
func marshalReferenceParameters(root xmlNode) (string, error) {
	var result strings.Builder
	var visit func(xmlNode, map[string]string) error
	visit = func(n xmlNode, parent map[string]string) error {
		scope := namespaceScope(n, parent)
		if n.XMLName.Local == "ReferenceParameters" {
			for _, child := range n.Children {
				data, e := xml.Marshal(lexicalReferenceNode(child, scope, true))
				if e != nil {
					return e
				}
				result.Write(data)
			}
			return nil
		}
		for _, child := range n.Children {
			if e := visit(child, scope); e != nil {
				return e
			}
		}
		return nil
	}
	if e := visit(root, nil); e != nil {
		return "", e
	}
	return result.String(), nil
}

func (c *ONVIFClient) CreateSubscription(ctx context.Context, endpoint string) (*PullSubscription, error) {
	b, e := c.soap(ctx, endpoint, eventNS+"/EventPortType/CreatePullPointSubscriptionRequest", `<CreatePullPointSubscription xmlns="`+eventNS+`"><InitialTerminationTime>PT60S</InitialTerminationTime></CreatePullPointSubscription>`)
	if e != nil {
		return nil, e
	}
	n, e := parseXML(b)
	if e != nil {
		return nil, errors.New("invalid subscription XML")
	}
	if !validSubscriptionTimes(n) {
		return nil, errors.New("invalid subscription lifetime")
	}
	a := n.value("Address")
	if e = c.allowed(a); e != nil {
		return nil, e
	}
	refs, err := marshalReferenceParameters(n)
	if err != nil {
		return nil, errors.New("invalid subscription reference parameters")
	}
	return &PullSubscription{client: c, Address: a, Expires: subscriptionExpiry(n), ReferenceParameters: refs}, nil
}
func (s *PullSubscription) Renew(ctx context.Context) error {
	b, e := s.client.soap(context.WithValue(ctx, soapReferenceKey{}, s.ReferenceParameters), s.Address, "http://docs.oasis-open.org/wsn/bw-2/SubscriptionManager/RenewRequest", `<Renew xmlns="http://docs.oasis-open.org/wsn/b-2"><TerminationTime>PT60S</TerminationTime></Renew>`)
	if e != nil {
		return e
	}
	n, e := parseXML(b)
	if e != nil || !validSubscriptionTimes(n) {
		return errors.New("invalid renewed subscription lifetime")
	}
	s.Expires = subscriptionExpiry(n)
	return e
}
func (s *PullSubscription) Unsubscribe(ctx context.Context) error {
	_, e := s.client.soap(context.WithValue(ctx, soapReferenceKey{}, s.ReferenceParameters), s.Address, "http://docs.oasis-open.org/wsn/bw-2/SubscriptionManager/UnsubscribeRequest", `<Unsubscribe xmlns="http://docs.oasis-open.org/wsn/b-2"/>`)
	return e
}
func (s *PullSubscription) Pull(ctx context.Context) ([]MotionEvent, error) {
	b, e := s.client.soap(context.WithValue(ctx, soapReferenceKey{}, s.ReferenceParameters), s.Address, eventNS+"/PullPointSubscription/PullMessagesRequest", `<PullMessages xmlns="`+eventNS+`"><Timeout>PT2S</Timeout><MessageLimit>100</MessageLimit></PullMessages>`)
	if e != nil {
		return nil, e
	}
	n, e := parseXML(b)
	if e != nil {
		return nil, errors.New("invalid events XML")
	}
	var out []MotionEvent
	for _, notification := range n.find("NotificationMessage") {
		topic := notification.value("Topic")
		if !strings.Contains(strings.ToLower(topic), "motion") {
			continue
		}
		for _, m := range notification.find("Message") {
			stamp := m.attr("UtcTime")
			if stamp == "" {
				continue
			}
			utc, err := time.Parse(time.RFC3339Nano, stamp)
			if err != nil {
				continue
			}
			for _, item := range m.find("SimpleItem") {
				name := strings.ToLower(item.attr("Name"))
				if name != "ismotion" && name != "state" && name != "motion" {
					continue
				}
				active, err := strconv.ParseBool(item.attr("Value"))
				if err == nil {
					out = append(out, MotionEvent{topic, active, utc.UTC(), m.attr("PropertyOperation")})
				}
			}
		}
	}
	return out, nil
}
