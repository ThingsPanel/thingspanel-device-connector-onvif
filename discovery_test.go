package main

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestDiscoveryLoopbackProbeAndFiltering(t *testing.T) {
	interfaces, e := net.Interfaces()
	if e != nil {
		t.Fatal(e)
	}
	name := ""
	for _, i := range interfaces {
		if i.Flags&net.FlagLoopback != 0 && i.Flags&net.FlagUp != 0 {
			addrs, _ := i.Addrs()
			for _, a := range addrs {
				ip, _, _ := net.ParseCIDR(a.String())
				if ip.To4() != nil {
					name = i.Name
					break
				}
			}
		}
	}
	if name == "" {
		t.Skip("no IPv4 loopback interface")
	}
	responder, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer responder.Close()
	responder.SetReadDeadline(time.Now().Add(3 * time.Second))
	finished := make(chan error, 1)
	go func() {
		buf := make([]byte, 65535)
		size, source, e := responder.ReadFromUDP(buf)
		if e != nil {
			finished <- e
			return
		}
		probe, e := parseXML(buf[:size])
		if e != nil {
			finished <- e
			return
		}
		id := probe.value("MessageID")
		if !strings.HasPrefix(id, "urn:uuid:") || probe.value("Action") != "http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe" || probe.value("To") != "urn:schemas-xmlsoap-org:ws:2005:04:discovery" || probe.value("Types") != "dn:NetworkVideoTransmitter" {
			finished <- fmt.Errorf("unexpected discovery Probe")
			return
		}
		reply := func(relates, endpoint string) error {
			body := `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:a="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery"><s:Header><a:RelatesTo>` + relates + `</a:RelatesTo></s:Header><s:Body><d:ProbeMatches><d:ProbeMatch><a:EndpointReference><a:Address>urn:uuid:simulated-loopback-camera</a:Address></a:EndpointReference><d:Scopes>onvif://www.onvif.org/type/video_encoder onvif://www.onvif.org/name/Loopback</d:Scopes><d:XAddrs>` + endpoint + `</d:XAddrs></d:ProbeMatch></d:ProbeMatches></s:Body></s:Envelope>`
			_, err := responder.WriteToUDP([]byte(body), source)
			return err
		}
		for _, entry := range []struct{ id, uri string }{{"urn:uuid:unrelated", "http://127.0.0.1/unrelated"}, {id, "http://127.0.0.2/cross-source"}, {id, "http://admin:private@127.0.0.1/credential"}, {id, "http://127.0.0.1/onvif/device_service"}, {id, "http://127.0.0.1/onvif/device_service"}} {
			if e = reply(entry.id, entry.uri); e != nil {
				finished <- e
				return
			}
		}
		finished <- nil
	}()
	devices, e := discoverTo(context.Background(), DiscoveryOptions{Enabled: true, Interface: name, Timeout: 300 * time.Millisecond}, responder.LocalAddr().(*net.UDPAddr))
	if e != nil {
		t.Fatal(e)
	}
	if e = <-finished; e != nil {
		t.Fatal(e)
	}
	if len(devices) != 1 || devices[0].Endpoint != "http://127.0.0.1/onvif/device_service" || devices[0].Address != "urn:uuid:simulated-loopback-camera" || len(devices[0].Scopes) != 2 {
		t.Fatalf("unexpected candidates: %+v", devices)
	}
}
