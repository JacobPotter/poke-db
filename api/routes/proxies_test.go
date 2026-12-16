package routes

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestParseTrustedProxies(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want []string
	}{
		{"", nil},
		{" , ", nil},
		{"10.42.0.0/16", []string{"10.42.0.0/16"}},
		{" 10.42.0.0/16 , 192.168.0.215,fd00::/8 ", []string{"10.42.0.0/16", "192.168.0.215", "fd00::/8"}},
	} {
		got, err := ParseTrustedProxies(tc.in)
		if err != nil {
			t.Errorf("ParseTrustedProxies(%q): %v", tc.in, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ParseTrustedProxies(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseTrustedProxiesReportsEveryBadEntry(t *testing.T) {
	_, err := ParseTrustedProxies("10.42.0.0/16, 10.42.0.0/33, envoy, *")
	if err == nil {
		t.Fatal("want an error")
	}
	for _, bad := range []string{`"10.42.0.0/33"`, `"envoy"`, `"*"`} {
		if !strings.Contains(err.Error(), bad) {
			t.Errorf("error %q does not name %s", err, bad)
		}
	}
}

// TestClientIP checks which address the per-IP rate limits see.
func TestClientIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name       string
		trusted    []string
		remoteAddr string
		xff        string
		want       string
	}{
		{
			name:       "no trusted proxies: X-Forwarded-For is ignored",
			remoteAddr: "203.0.113.9:4000",
			xff:        "198.51.100.1",
			want:       "203.0.113.9",
		},
		{
			name:       "from the trusted pod network: Envoy's X-Forwarded-For",
			trusted:    []string{"10.42.0.0/16"},
			remoteAddr: "10.42.0.93:4000",
			xff:        "198.51.100.1",
			want:       "198.51.100.1",
		},
		{
			name:       "spoofed entry before the address Envoy appended is skipped",
			trusted:    []string{"10.42.0.0/16"},
			remoteAddr: "10.42.0.93:4000",
			xff:        "6.6.6.6, 198.51.100.1",
			want:       "198.51.100.1",
		},
		{
			name:       "from outside the trusted range: X-Forwarded-For is ignored",
			trusted:    []string{"10.42.0.0/16"},
			remoteAddr: "203.0.113.9:4000",
			xff:        "198.51.100.1",
			want:       "203.0.113.9",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := SetupRouter(nil, nil, nil, WithTrustedProxies(tc.trusted))
			router.GET("/client-ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })

			req := httptest.NewRequest(http.MethodGet, "/client-ip", nil)
			req.RemoteAddr = tc.remoteAddr
			req.Header.Set("X-Forwarded-For", tc.xff)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if got := rec.Body.String(); got != tc.want {
				t.Errorf("ClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}
