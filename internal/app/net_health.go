package app

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"
)

// Every request of the app and of its plugins goes through the default
// transport. A pooled HTTP/2 connection that dies under it, as the computer
// sleeps or a proxy or VPN switches, was handed out to every request after,
// all of them failing until a restart: lyrics as 纯音乐, comments, hearts
// and the sign-in code with them (#545, #514). Pinged when it says nothing
// for a while, a dead one is dropped and the next request dials anew.
//
// A package that clones the transport as it is initialized, as the
// framework's does, leaves an empty HTTP2 there: it is filled in, which the
// connections dialed from then on take.
func init() {
	t, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return
	}
	if t.HTTP2 == nil {
		t.HTTP2 = &http.HTTP2Config{}
	}
	if t.HTTP2.SendPingTimeout == 0 {
		t.HTTP2.SendPingTimeout, t.HTTP2.PingTimeout = 15*time.Second, 5*time.Second
	}
}

// netTrouble says in a few words what kept a request from the network, for
// the listener to act on, or "" when it is not known.
func netTrouble(err error) string {
	var dns *net.DNSError
	var cert x509.UnknownAuthorityError
	var host x509.HostnameError
	var op *net.OpError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &cert), errors.As(err, &host):
		return "证书校验失败，可能是代理或抓包软件"
	case errors.As(err, &dns):
		return "域名解析失败"
	case errors.Is(err, context.DeadlineExceeded):
		return "连接超时"
	case errors.As(err, &op) && op.Op == "dial":
		return "连不上服务器，可能是代理没开"
	}
	if t, ok := err.(interface{ Timeout() bool }); ok && t.Timeout() {
		return "连接超时"
	}
	// A plugin's error comes as its text only.
	switch msg := strings.ToLower(err.Error()); {
	case strings.Contains(msg, "x509") || strings.Contains(msg, "certificate"):
		return "证书校验失败，可能是代理或抓包软件"
	case strings.Contains(msg, "no such host"):
		return "域名解析失败"
	case strings.Contains(msg, "timeout") || strings.Contains(msg, "timed out"):
		return "连接超时"
	case strings.Contains(msg, "connection refused") || strings.Contains(msg, "actively refused"):
		return "连不上服务器，可能是代理没开"
	}
	return ""
}
