/**
 * Copyright (c) 2024-2025 Su Yang (soulteary)
 *
 * This source code is licensed under the MIT license found in the
 * LICENSE file in the root directory of this source tree.
 */

package web

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/soulteary/ip-helper/model/define"
	ipInfo "github.com/soulteary/ip-helper/model/ip-info"
)

func AuthMiddleware(config *define.Config, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if config.Token != "" {
			token := r.URL.Query().Get("token")
			if token == "" {
				token = r.Header.Get("X-Token")
			}
			if token != config.Token {
				if acceptsGzip(r) {
					w.Header().Del("ETag")
				}
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "无效的认证令牌"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type requestInfoKey struct{}

func RequestInfo(r *http.Request) (ipInfo.Info, bool) {
	info, ok := r.Context().Value(requestInfoKey{}).(ipInfo.Info)
	return info, ok
}

func IPAnalyzerMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), requestInfoKey{}, ipInfo.AnalyzeRequestData(r))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func CacheMiddleware(next http.Handler) http.Handler {
	etag := fmt.Sprintf("W/%032x", time.Now().UnixNano())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, max-age=86400")
		w.Header().Set("ETag", etag)
		next.ServeHTTP(w, r)
	})
}
