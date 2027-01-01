/**
 * Copyright (c) 2024-2025 Su Yang (soulteary)
 *
 * This source code is licensed under the MIT license found in the
 * LICENSE file in the root directory of this source tree.
 */

package ipInfo

import (
	"net"
	"net/http"
	"strings"

	"github.com/soulteary/ip-helper/model/fn"
)

type Info struct {
	ClientIP     string `json:"client_ip"`
	ProxyIP      string `json:"proxy_ip,omitempty"`
	IsProxy      bool   `json:"is_proxy"`
	ForwardedFor string `json:"forwarded_for,omitempty"`
	RealIP       string `json:"real_ip"`
}

func AnalyzeRequestData(r *http.Request) Info {
	var ipInfo Info

	ipInfo.ClientIP = clientIP(r)

	forwardedFor := r.Header.Get("X-Forwarded-For")
	if forwardedFor != "" {
		ipInfo.ForwardedFor = forwardedFor
		ips := strings.Split(forwardedFor, ",")
		if len(ips) > 0 {
			ipInfo.RealIP = strings.TrimSpace(ips[0])
			if len(ips) > 1 {
				ipInfo.IsProxy = true
				ipInfo.ProxyIP = strings.TrimSpace(ips[len(ips)-1])
			}
		}
	} else {
		ipInfo.RealIP = ipInfo.ClientIP
	}

	xRealIP := r.Header.Get("X-Real-IP")
	if xRealIP != "" && xRealIP != ipInfo.RealIP {
		ipInfo.IsProxy = true
		ipInfo.ProxyIP = ipInfo.ClientIP
		ipInfo.RealIP = xRealIP
	}

	if fn.IsPrivateIP(ipInfo.ClientIP) {
		ipInfo.IsProxy = true
	}
	return ipInfo
}

// Preserve the existing proxy order. Each forwarded address must parse
// before the leftmost address can be used as the client IP.
func clientIP(r *http.Request) string {
	host, _, _ := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	peer := net.ParseIP(host)
	if peer == nil {
		return ""
	}
	for _, header := range []string{"X-Forwarded-For", "X-Real-IP"} {
		values := strings.Join(r.Header.Values(header), ",")
		if values == "" {
			continue
		}
		ips := strings.Split(values, ",")
		valid := true
		for _, ip := range ips {
			if net.ParseIP(strings.TrimSpace(ip)) == nil {
				valid = false
				break
			}
		}
		if valid {
			return strings.TrimSpace(ips[0])
		}
	}
	return peer.String()
}
