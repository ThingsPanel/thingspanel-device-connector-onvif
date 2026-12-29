package main

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// This fixture contains no credentials and does not read a captured request.
// encoding/xml accepts duplicate namespace declarations, so require attribute
// uniqueness explicitly as XML 1.0 does.
func TestReferenceParameterNamespaceStrictXML(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("Content-Type"), "CreatePullPointSubscriptionRequest") {
			fmt.Fprintf(w, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><CreatePullPointSubscriptionResponse xmlns="http://www.onvif.org/ver10/events/wsdl"><SubscriptionReference><Address xmlns="http://www.w3.org/2005/08/addressing">%s/pull</Address><ReferenceParameters xmlns="http://www.w3.org/2005/08/addressing"><SubscriptionID xmlns="urn:synthetic:test">local-only</SubscriptionID></ReferenceParameters></SubscriptionReference><CurrentTime>2026-12-29T00:00:00Z</CurrentTime><TerminationTime>2026-12-29T00:01:00Z</TerminationTime></CreatePullPointSubscriptionResponse></s:Body></s:Envelope>`, server.URL)
			return
		}
		decoder := xml.NewDecoder(r.Body)
		for {
			token, e := decoder.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				t.Error("outgoing SOAP is malformed")
				w.WriteHeader(400)
				return
			}
			if start, ok := token.(xml.StartElement); ok {
				seen := map[xml.Name]bool{}
				for _, attr := range start.Attr {
					if seen[attr.Name] {
						t.Errorf("outgoing %s has duplicate attribute %s", start.Name.Local, attr.Name.Local)
						w.WriteHeader(400)
						return
					}
					seen[attr.Name] = true
				}
			}
		}
		io.WriteString(w, `<Envelope><PullMessagesResponse/></Envelope>`)
	}))
	defer server.Close()
	c, e := NewONVIFClient(server.URL, "", "")
	if e != nil {
		t.Fatal(e)
	}
	sub, e := c.CreateSubscription(context.Background(), server.URL)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = sub.Pull(context.Background()); e != nil {
		t.Fatal("standards-valid ReferenceParameters must produce valid outgoing SOAP")
	}
}

func TestReferenceParameterInheritedPrefixesAndWSSE(t *testing.T) {
	for _, fixture := range []struct{ name, rootDeclarations, reference string }{
		{"default-namespace", "", `<SubscriptionID xmlns="urn:synthetic:default"><Nested xmlns="urn:synthetic:nested">local-only</Nested></SubscriptionID>`},
		{"inherited-qname-prefixes", ` xmlns:v="urn:synthetic:vendor" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"`, `<v:SubscriptionID xsi:type="v:Handle" xmlns:q="urn:synthetic:qualifier" q:kind="v:Kind"><Nested xmlns="urn:synthetic:nested" q:kind="v:Nested">local-only</Nested></v:SubscriptionID>`},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			var server *httptest.Server
			checked := 0
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.Header.Get("Content-Type"), "CreatePullPointSubscriptionRequest") {
					fmt.Fprintf(w, `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"%s><s:Body><CreatePullPointSubscriptionResponse xmlns="http://www.onvif.org/ver10/events/wsdl"><SubscriptionReference><Address xmlns="http://www.w3.org/2005/08/addressing">%s/pull</Address><ReferenceParameters xmlns="http://www.w3.org/2005/08/addressing">%s</ReferenceParameters></SubscriptionReference><CurrentTime>2026-12-29T00:00:00Z</CurrentTime><TerminationTime>2026-12-29T00:01:00Z</TerminationTime></CreatePullPointSubscriptionResponse></s:Body></s:Envelope>`, fixture.rootDeclarations, server.URL, fixture.reference)
					return
				}
				if e := validateCompleteReferenceSOAP(r.Body); e != nil {
					t.Error(e)
					w.WriteHeader(400)
					return
				}
				checked++
				io.WriteString(w, `<Envelope><CurrentTime>2026-12-29T00:00:00Z</CurrentTime><TerminationTime>2026-12-29T00:01:00Z</TerminationTime></Envelope>`)
			}))
			defer server.Close()
			c, e := NewONVIFClient(server.URL, "local<&user", "synthetic-pass")
			if e != nil {
				t.Fatal(e)
			}
			sub, e := c.CreateSubscription(context.Background(), server.URL)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = sub.Pull(context.Background()); e != nil {
				t.Fatal(e)
			}
			if e = sub.Renew(context.Background()); e != nil {
				t.Fatal(e)
			}
			if e = sub.Unsubscribe(context.Background()); e != nil {
				t.Fatal(e)
			}
			if checked != 3 {
				t.Fatal("not all subscription SOAP operations validated")
			}
		})
	}
}

// encoding/xml permits duplicate attributes and unbound prefixes; enforce the
// XML namespace constraints relevant to this regression on the entire request.
func validateCompleteReferenceSOAP(body io.Reader) error {
	decoder := xml.NewDecoder(body)
	scopes := []map[string]string{{"xml": "http://www.w3.org/XML/1998/namespace"}}
	security, reference, username := 0, 0, 0
	for {
		token, e := decoder.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return fmt.Errorf("malformed outgoing SOAP")
		}
		switch n := token.(type) {
		case xml.StartElement:
			parent := scopes[len(scopes)-1]
			scope := map[string]string{}
			for k, v := range parent {
				scope[k] = v
			}
			seen := map[xml.Name]bool{}
			for _, a := range n.Attr {
				if seen[a.Name] {
					return fmt.Errorf("duplicate outgoing attribute %s on %s", a.Name.Local, n.Name.Local)
				}
				seen[a.Name] = true
				if a.Name.Space == "xmlns" {
					scope[a.Name.Local] = a.Value
				} else if a.Name.Space == "" && a.Name.Local == "xmlns" {
					scope[""] = a.Value
				}
			}
			for _, a := range n.Attr {
				if a.Name.Local == "type" || a.Name.Local == "kind" {
					prefix, _, qualified := strings.Cut(a.Value, ":")
					if qualified && scope[prefix] != "urn:synthetic:vendor" {
						return fmt.Errorf("lost inherited QName namespace")
					}
				}
			}
			if n.Name.Local == "Security" {
				if n.Name.Space != "http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd" {
					return fmt.Errorf("invalid WSSE security namespace")
				}
				security++
			}
			if n.Name.Local == "Username" {
				username++
			}
			if n.Name.Local == "SubscriptionID" {
				reference++
				if n.Name.Space != "urn:synthetic:default" && n.Name.Space != "urn:synthetic:vendor" {
					return fmt.Errorf("lost subscription namespace")
				}
				found := false
				for _, a := range n.Attr {
					if a.Name.Space == "http://www.w3.org/2005/08/addressing" && a.Name.Local == "IsReferenceParameter" && a.Value == "true" {
						found = true
					}
				}
				if !found {
					return fmt.Errorf("lost reference parameter marker")
				}
			}
			if n.Name.Local == "Nested" && n.Name.Space != "urn:synthetic:nested" {
				return fmt.Errorf("lost nested namespace")
			}
			scopes = append(scopes, scope)
		case xml.EndElement:
			scopes = scopes[:len(scopes)-1]
		}
	}
	if security != 1 || reference != 1 || username != 1 {
		return fmt.Errorf("missing complete SOAP security or reference header")
	}
	return nil
}

func TestReferenceParameterPreservesDifferentDefaultNamespace(t *testing.T) {
	for _, source := range []string{
		`<Envelope><ReferenceParameters><p:Ref xmlns="urn:value-default" xmlns:p="urn:element" Kind="SomeType">SomeType</p:Ref></ReferenceParameters></Envelope>`,
		`<Envelope xmlns="urn:value-default" xmlns:p="urn:element"><ReferenceParameters><p:Ref Kind="SomeType">SomeType</p:Ref></ReferenceParameters></Envelope>`,
	} {
		root, e := parseXML([]byte(source))
		if e != nil {
			t.Fatal(e)
		}
		raw, e := marshalReferenceParameters(root)
		if e != nil {
			t.Fatal(e)
		}
		decoder := xml.NewDecoder(strings.NewReader(raw))
		token, e := decoder.Token()
		if e != nil {
			t.Fatal(e)
		}
		element, ok := token.(xml.StartElement)
		if !ok || element.Name.Space != "urn:element" || element.Name.Local != "Ref" {
			t.Fatal("reference element namespace changed")
		}
		defaultNamespace, kind := "", ""
		seen := map[xml.Name]bool{}
		for _, a := range element.Attr {
			if seen[a.Name] {
				t.Fatal("duplicate namespace attribute")
			}
			seen[a.Name] = true
			if a.Name.Space == "" && a.Name.Local == "xmlns" {
				defaultNamespace = a.Value
			}
			if a.Name.Local == "Kind" {
				kind = a.Value
			}
		}
		if defaultNamespace != "urn:value-default" || kind != "SomeType" {
			t.Fatal("unprefixed QName default context changed")
		}
		token, e = decoder.Token()
		if e != nil {
			t.Fatal(e)
		}
		if text, ok := token.(xml.CharData); !ok || string(text) != "SomeType" {
			t.Fatal("QName text changed")
		}
	}
}
