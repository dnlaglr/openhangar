package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMiddleware(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h := checkHost("127.0.0.1:1234", cors([]string{"http://app"}, authenticate("secret", ok)))

	tests := []struct {
		name       string
		host       string
		method     string
		headers    map[string]string
		wantStatus int
		wantHeader map[string]string
	}{
		{name: "rebound host", host: "evil.example:1234", headers: map[string]string{"Authorization": "Bearer secret"}, wantStatus: http.StatusMisdirectedRequest},
		{name: "cli without origin", headers: map[string]string{"Authorization": "Bearer secret"}, wantStatus: http.StatusOK},
		{name: "missing token", wantStatus: http.StatusUnauthorized},
		{name: "wrong token", headers: map[string]string{"Authorization": "Bearer nope"}, wantStatus: http.StatusUnauthorized},
		{name: "foreign origin", headers: map[string]string{"Origin": "http://evil", "Authorization": "Bearer secret"}, wantStatus: http.StatusForbidden},
		{
			name:       "allowed origin",
			headers:    map[string]string{"Origin": "http://app", "Authorization": "Bearer secret"},
			wantStatus: http.StatusOK,
			wantHeader: map[string]string{"Access-Control-Allow-Origin": "http://app"},
		},
		{
			name:   "preflight skips auth",
			method: http.MethodOptions,
			headers: map[string]string{
				"Origin":                                 "http://app",
				"Access-Control-Request-Method":          "POST",
				"Access-Control-Request-Headers":         "authorization,content-type",
				"Access-Control-Request-Private-Network": "true",
			},
			wantStatus: http.StatusNoContent,
			wantHeader: map[string]string{
				"Access-Control-Allow-Origin":          "http://app",
				"Access-Control-Allow-Headers":         "authorization,content-type",
				"Access-Control-Allow-Private-Network": "true",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			method := tt.method
			if method == "" {
				method = http.MethodPost
			}
			req := httptest.NewRequestWithContext(t.Context(), method, "/", http.NoBody)
			req.Host = "127.0.0.1:1234"
			if tt.host != "" {
				req.Host = tt.host
			}
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			for k, v := range tt.wantHeader {
				if got := rec.Header().Get(k); got != v {
					t.Errorf("%s = %q, want %q", k, got, v)
				}
			}
		})
	}
}
