package web

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/soulteary/ip-helper/model/define"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestForms(t *testing.T) {
	h := NewHandler(&define.Config{}, nil)
	data, err := bson.Marshal(map[string]string{"ip": "1.2.3.4"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ ct, body string }{
		{"application/json", `{"ip":"1.2.3.4"}`},
		{"application/xml", `<form><IP>1.2.3.4</IP></form>`},
		{"application/yaml", "ip: 1.2.3.4"},
		{"application/toml", `ip = "1.2.3.4"`},
		{"application/x-msgpack", "\x81\xa2ip\xa71.2.3.4"},
		{"application/msgpack", "\x81\xa2IP\xa71.2.3.4"},
		{"application/bson", string(data)},
		{"application/x-www-form-urlencoded", "ip=1.2.3.4"},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", tc.ct)
		h.ServeHTTP(w, req)
		want := "/ip/1.2.3.4"
		// MessagePack uses an exact, case-sensitive field name.
		if tc.ct == "application/x-msgpack" {
			want = "/ip/192.0.2.1"
		}
		if w.Code != 302 || w.Header().Get("Location") != want {
			t.Errorf("%s: %d location %q, want %s", tc.ct, w.Code, w.Header().Get("Location"), want)
		}
	}
}

func TestWebRoutes(t *testing.T) {
	t.Chdir("../..")
	h := NewHandler(&define.Config{Token: "valid", Domain: "example.com"}, nil)
	for _, tc := range []struct {
		path, token string
		status      int
		body        string
	}{
		{"/health", "", 200, `{"domain":"example.com","status":"ok"}`},
		{"/ip", "", 401, `{"error":"无效的认证令牌"}`},
		{"/ip?token=invalid", "valid", 401, `{"error":"无效的认证令牌"}`},
		{"/ip?token=valid", "", 200, "5.6.7.8"},
		{"/ip", "valid", 200, "5.6.7.8"},
		{"/ip/", "", 301, ""},
		{"/ip/1.2.3.4/extra", "valid", 404, "404 page not found"},
		{"/robots.txt", "", 200, ""},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", tc.path, nil)
		req.Header.Set("X-Forwarded-For", "5.6.7.8, 1.2.3.4")
		req.Header.Set("X-Token", tc.token)
		h.ServeHTTP(w, req)
		if w.Code != tc.status || tc.body != "" && w.Body.String() != tc.body {
			t.Errorf("%s %d %q", tc.path, w.Code, w.Body.String())
		}
	}
}
