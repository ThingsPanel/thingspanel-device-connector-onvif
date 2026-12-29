package main

import (
	"bufio"
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func TestRTSPAuthenticationAndRecovery(t *testing.T) {
	for _, mode := range []string{"basic", "digest"} {
		t.Run(mode, func(t *testing.T) {
			listener, e := net.Listen("tcp", "127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			defer listener.Close()
			raw := "rtsp://" + listener.Addr().String() + "/live"
			done := make(chan struct{})
			defer close(done)
			go func() {
				for {
					conn, e := listener.Accept()
					if e != nil {
						return
					}
					go func() {
						defer conn.Close()
						conn.SetDeadline(time.Now().Add(2 * time.Second))
						reader := bufio.NewReader(conn)
						for count := 1; count <= 2; count++ {
							tp := textproto.NewReader(reader)
							line, e := tp.ReadLine()
							if e != nil {
								return
							}
							if !strings.HasPrefix(line, "DESCRIBE ") {
								return
							}
							headers, e := tp.ReadMIMEHeader()
							if e != nil {
								return
							}
							auth := headers.Get("Authorization")
							good := false
							if mode == "basic" {
								good = auth == "Basic dXNlcjpwYXNz"
							} else {
								params := map[string]string{}
								for _, p := range challengeRE.FindAllStringSubmatch(auth, -1) {
									params[p[1]] = p[2] + p[3]
								} // Independently compare standard MD5 response using nonce/cnonce supplied by client.
								good = params["username"] == "user" && params["uri"] == raw && params["response"] == rtspExpectedDigest(params, raw)
							}
							if good {
								sdp := "v=0\r\nm=video 0 RTP/AVP 96\r\n"
								fmt.Fprintf(conn, "RTSP/1.0 200 OK\r\nCSeq: %d\r\nContent-Length: %d\r\n\r\n%s", count, len(sdp), sdp)
								return
							}
							challenge := `Basic realm="camera"`
							if mode == "digest" {
								challenge = `Digest realm="camera", nonce="test-nonce", algorithm=MD5, qop="auth"`
							}
							fmt.Fprintf(conn, "RTSP/1.0 401 Unauthorized\r\nCSeq: %d\r\nWWW-Authenticate: %s\r\nContent-Length: 0\r\n\r\n", count, challenge)
						}
					}()
				}
			}()
			if e := ProbeRTSP(context.Background(), raw, "user", "wrong"); e == nil {
				t.Fatal("wrong password accepted")
			}
			if e := ProbeRTSP(context.Background(), raw, "user", "pass"); e != nil {
				t.Fatal(e)
			}
			listener.Close()
			if e := ProbeRTSP(context.Background(), raw, "user", "pass"); e == nil {
				t.Fatal("offline accepted")
			}
		})
	}
}

func rtspExpectedDigest(p map[string]string, uri string) string {
	h := func(s string) string { v := md5.Sum([]byte(s)); return hex.EncodeToString(v[:]) }
	return h(h("user:camera:pass") + ":test-nonce:" + p["nc"] + ":" + p["cnonce"] + ":auth:" + h("DESCRIBE:"+uri))
}
