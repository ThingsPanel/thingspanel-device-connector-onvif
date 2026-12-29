package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ProbeRTSP validates DESCRIBE/SDP (control-plane liveness). Actual frame playback
// must be independently verified through go2rtc; DESCRIBE does not prove media.
func ProbeRTSP(ctx context.Context, raw, user, pass string) error {
	if e := validateRTSP(raw); e != nil {
		return e
	}
	u, _ := url.Parse(raw)
	host := u.Host
	if u.Port() == "" {
		port := "554"
		if u.Scheme == "rtsps" {
			port = "322"
		}
		host = net.JoinHostPort(u.Hostname(), port)
	}
	d := net.Dialer{Timeout: 5 * time.Second}
	var c net.Conn
	var e error
	if u.Scheme == "rtsps" {
		td := tls.Dialer{NetDialer: &d, Config: &tls.Config{ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}}
		c, e = td.DialContext(ctx, "tcp", host)
	} else {
		c, e = d.DialContext(ctx, "tcp", host)
	}
	if e != nil {
		return errors.New("RTSP transport failed")
	}
	defer c.Close()
	deadline := time.Now().Add(8 * time.Second)
	if cd, ok := ctx.Deadline(); ok && cd.Before(deadline) {
		deadline = cd
	}
	_ = c.SetDeadline(deadline)
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			c.Close()
		case <-done:
		}
	}()
	auth := ""
	reader := bufio.NewReader(io.LimitReader(c, 2<<20))
	for seq := 1; seq <= 2; seq++ {
		if _, e = fmt.Fprintf(c, "DESCRIBE %s RTSP/1.0\r\nCSeq: %d\r\nAccept: application/sdp\r\n%s\r\n", raw, seq, auth); e != nil {
			return errors.New("RTSP request failed")
		}
		tp := textproto.NewReader(reader)
		line, e := tp.ReadLine()
		if e != nil {
			return errors.New("RTSP response failed")
		}
		parts := strings.Fields(line)
		if len(parts) < 2 || parts[0] != "RTSP/1.0" {
			return errors.New("invalid RTSP response")
		}
		headers, e := tp.ReadMIMEHeader()
		if e != nil {
			return errors.New("invalid RTSP headers")
		}
		n, _ := strconv.Atoi(headers.Get("Content-Length"))
		if n < 0 || n > 1<<20 {
			return errors.New("RTSP body too large")
		}
		body := make([]byte, n)
		if _, e = io.ReadFull(reader, body); e != nil {
			return errors.New("RTSP body failed")
		}
		if parts[1] == "401" && seq == 1 {
			challenge := headers.Get("WWW-Authenticate")
			if strings.HasPrefix(strings.ToLower(challenge), "basic ") {
				auth = "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass)) + "\r\n"
			} else {
				digest, e := digestAuthorization(challenge, user, pass, "DESCRIBE", raw)
				if e != nil {
					return errors.New("RTSP authentication unsupported")
				}
				auth = "Authorization: " + digest + "\r\n"
			}
			continue
		}
		if parts[1] != "200" {
			return errors.New("RTSP request rejected")
		}
		if !strings.Contains(string(body), "m=video ") {
			return errors.New("RTSP video SDP missing")
		}
		return nil
	}
	return errors.New("RTSP authentication failed")
}
