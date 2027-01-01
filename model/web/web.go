/**
 * Copyright (c) 2024-2025 Su Yang (soulteary)
 *
 * This source code is licensed under the MIT license found in the
 * LICENSE file in the root directory of this source tree.
 */

package web

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/pelletier/go-toml/v2"
	"github.com/ugorji/go/codec"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/soulteary/ip-helper/model/define"
	"github.com/soulteary/ip-helper/model/fn"
	ipInfo "github.com/soulteary/ip-helper/model/ip-info"
	"github.com/soulteary/ip-helper/model/page"
	"github.com/soulteary/ip-helper/model/response"
)

func GetClientIP(r *http.Request, ip string, ipdb *ipInfo.IPDB) (resultIP string, resultDBInfo []string, err error) {
	if ip == "" {
		info, exists := RequestInfo(r)
		if !exists {
			return resultIP, resultDBInfo, fmt.Errorf("IP info not found")
		}
		ip = info.RealIP
	}
	return ip, ipdb.FindByIPIP(ip), nil
}

func Response(w http.ResponseWriter, r *http.Request, config *define.Config, ipdb *ipInfo.IPDB, ip string, template []byte) {
	var err error
	if config.Debug {
		template, err = fn.HTTPGet(fmt.Sprintf("http://localhost:%s/index.template.html", config.Port))
		if err != nil {
			http.Error(w, "读取模板文件失败", http.StatusInternalServerError)
			return
		}
	}

	ipAddr, dbInfo, err := GetClientIP(r, ip, ipdb)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}

	userAgent := r.Header.Get("User-Agent")
	if fn.IsDownloadTool(userAgent) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write(response.RenderJSON(ipAddr, dbInfo))
	} else {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(response.RenderHTML(config, r.URL.Path, template, ipAddr, dbInfo))
	}
}

func writeJSON(w http.ResponseWriter, status int, data map[string]string) {
	body, _ := json.Marshal(data)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	w.Write(body)
}

type IPForm struct {
	IP string
}

func postedIP(r *http.Request) string {
	var form IPForm
	var err error
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch contentType {
	case "application/json":
		err = json.NewDecoder(r.Body).Decode(&form)
	case "application/xml", "text/xml":
		err = xml.NewDecoder(r.Body).Decode(&form)
	case "application/x-yaml", "application/yaml":
		err = yaml.NewDecoder(r.Body).Decode(&form)
	case "application/toml":
		err = toml.NewDecoder(r.Body).Decode(&form)
	case "application/msgpack", "application/x-msgpack":
		err = codec.NewDecoder(r.Body, &codec.MsgpackHandle{}).Decode(&form)
	case "application/bson":
		var raw []byte
		raw, err = io.ReadAll(r.Body)
		if err == nil {
			err = bson.Unmarshal(raw, &form)
		}
	case "application/x-protobuf":
		// IPForm is not a protobuf message. Preserve the client IP fallback.
	case "multipart/form-data":
		err = r.ParseMultipartForm(32 << 20)
		if err == nil {
			if values := r.MultipartForm.Value["ip"]; len(values) > 0 {
				form.IP = values[0]
			}
		}
	default:
		err = r.ParseForm()
		form.IP = r.Form.Get("ip")
	}
	if err != nil || !fn.IsValidIPAddress(form.IP) {
		info, _ := RequestInfo(r)
		return info.RealIP
	}
	return form.IP
}

func ipRoute(p string) bool {
	suffix, ok := strings.CutPrefix(p, "/ip/")
	return ok && suffix != "" && !strings.Contains(suffix, "/")
}

func NewHandler(config *define.Config, ipdb *ipInfo.IPDB) http.Handler {
	template := []byte(page.Template)
	if config.Debug {
		os.WriteFile("./public/index.template.html", template, 0644)
	}
	api := AuthMiddleware(config, IPAnalyzerMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case r.Method == http.MethodGet && p == "/":
			Response(w, r, config, ipdb, "", template)
		case r.Method == http.MethodPost && p == "/":
			http.Redirect(w, r, "/ip/"+postedIP(r), http.StatusFound)
		case r.Method == http.MethodGet && p == "/ip":
			info, _ := RequestInfo(r)
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write([]byte(info.ClientIP))
		case r.Method == http.MethodGet && ipRoute(p):
			Response(w, r, config, ipdb, strings.TrimPrefix(p, "/ip/"), template)
		default:
			notFound(w, r)
		}
	})))
	public := os.DirFS("./public")
	files := http.FileServerFS(public)
	cached := CacheMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := path.Clean(strings.TrimPrefix(r.URL.Path, "/"))
		entry, err := fs.Stat(public, name)
		if err == nil && entry.IsDir() {
			_, err = fs.Stat(public, path.Join(name, "index.html"))
		}
		if err == nil && !strings.Contains(name, "..") && !strings.Contains(name, "\\") {
			files.ServeHTTP(w, r)
			return
		}
		api.ServeHTTP(w, r)
	}))
	return middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Method == http.MethodGet && p == "/health" {
			writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "domain": config.Domain})
			return
		}
		if target, ok := strings.CutSuffix(p, "/"); ok {
			getRoute := target == "/health" || target == "/" || target == "/ip" || ipRoute(target)
			if r.Method == http.MethodGet && getRoute || r.Method == http.MethodPost && target == "/" {
				redirectSlash(w, r, target)
				return
			}
		}
		cached.ServeHTTP(w, r)
	}))
}

func Server(config *define.Config, ipdb *ipInfo.IPDB) {
	log.Printf("WEB 启动服务器于 %s\n", config.Port)
	if err := http.ListenAndServe(":"+config.Port, NewHandler(config, ipdb)); err != nil {
		log.Fatalf("WEB 服务器启动失败: %v", err)
	}
}
