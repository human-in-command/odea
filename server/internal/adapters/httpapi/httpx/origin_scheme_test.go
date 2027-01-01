package httpx

import "testing"

func TestOriginServedOverPlainHTTP(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		origin string
		want   bool
	}{
		{"no origin header", "", false},
		{"https domain", "https://odea.example.com", false},
		{"plain http domain", "http://odea.example.com", true},
		{"plain http domain with port", "http://odea.example.com:7820", true},
		{"plain http LAN address", "http://203.0.113.10:7820", true},
		{"localhost stays allowed", "http://localhost:7820", false},
		{"IPv4 loopback stays allowed", "http://127.0.0.1:7820", false},
		{"IPv6 loopback stays allowed", "http://[::1]:7820", false},
		{"opaque null origin", "null", false},
		{"unparseable origin", "://bad", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := OriginServedOverPlainHTTP(tc.origin); got != tc.want {
				t.Fatalf("OriginServedOverPlainHTTP(%q) = %v, want %v", tc.origin, got, tc.want)
			}
		})
	}
}
