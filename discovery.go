package main

// WS-Discovery 2005/04 multicast Probe per ONVIF Core section 7.
import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"strings"
	"time"

	"golang.org/x/net/ipv4"
)

type DiscoveryOptions struct {
	Enabled   bool
	Interface string
	Timeout   time.Duration
}
type DiscoveredDevice struct {
	Endpoint, Address string
	Scopes            []string
}

func Discover(ctx context.Context, opts DiscoveryOptions) ([]DiscoveredDevice, error) {
	return discoverTo(ctx, opts, &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 3702})
}

// The destination parameter is internal so tests can exercise the complete UDP
// exchange on loopback without emitting a probe onto a physical LAN.
func discoverTo(ctx context.Context, opts DiscoveryOptions, target *net.UDPAddr) ([]DiscoveredDevice, error) {
	if !opts.Enabled {
		return nil, errors.New("discovery requires explicit authorization")
	}
	if opts.Interface == "" || opts.Timeout <= 0 || opts.Timeout > 10*time.Second {
		return nil, errors.New("discovery requires interface and timeout within 10 seconds")
	}
	iface, e := net.InterfaceByName(opts.Interface)
	if e != nil {
		return nil, errors.New("discovery interface unavailable")
	}
	if iface.Flags&net.FlagUp == 0 {
		return nil, errors.New("discovery interface is down")
	}
	addresses, e := iface.Addrs()
	if e != nil {
		return nil, errors.New("discovery interface addresses unavailable")
	}
	var ip net.IP
	for _, address := range addresses {
		v, _, err := net.ParseCIDR(address.String())
		if err == nil && v.To4() != nil {
			ip = v.To4()
			break
		}
	}
	if ip == nil {
		return nil, errors.New("discovery requires IPv4 interface")
	}
	conn, e := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
	if e != nil {
		return nil, errors.New("discovery socket unavailable")
	}
	defer conn.Close()
	// Binding the source address alone does not select the multicast egress.
	// Fail closed if the explicitly authorized interface cannot be applied.
	packet := ipv4.NewPacketConn(conn)
	if e = packet.SetMulticastInterface(iface); e != nil {
		return nil, errors.New("discovery multicast interface unavailable")
	}
	if e = packet.SetMulticastTTL(1); e != nil {
		return nil, errors.New("discovery multicast TTL unavailable")
	}
	nonce := make([]byte, 16)
	if _, e = rand.Read(nonce); e != nil {
		return nil, e
	}
	id := "urn:uuid:" + uuidString(nonce)
	probe := `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:a="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:dn="http://www.onvif.org/ver10/network/wsdl"><s:Header><a:MessageID>` + id + `</a:MessageID><a:To>urn:schemas-xmlsoap-org:ws:2005:04:discovery</a:To><a:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</a:Action></s:Header><s:Body><d:Probe><d:Types>dn:NetworkVideoTransmitter</d:Types></d:Probe></s:Body></s:Envelope>`
	if _, e = conn.WriteToUDP([]byte(probe), target); e != nil {
		return nil, errors.New("discovery probe failed")
	}
	deadline := time.Now().Add(opts.Timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn.SetReadDeadline(deadline)
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-time.After(time.Until(deadline)):
		}
	}()
	seen := map[string]bool{}
	var out []DiscoveredDevice
	buf := make([]byte, 65535)
	for {
		size, source, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			if n, ok := err.(net.Error); ok && n.Timeout() {
				return out, nil
			}
			return out, errors.New("discovery receive failed")
		}
		n, err := parseXML(buf[:size])
		if err != nil || n.value("RelatesTo") != id {
			continue
		}
		for _, match := range n.find("ProbeMatch") {
			for _, endpoint := range strings.Fields(match.value("XAddrs")) {
				u, err := validURL(endpoint, "http", "https")
				if err != nil || seen[endpoint] {
					continue
				} // Discovery cannot authorize endpoints on another host.
				parsed := net.ParseIP(u.Hostname())
				if parsed == nil || !parsed.Equal(source.IP) {
					continue
				}
				seen[endpoint] = true
				out = append(out, DiscoveredDevice{Endpoint: endpoint, Address: match.value("Address"), Scopes: strings.Fields(match.value("Scopes"))})
			}
		}
	}
}
