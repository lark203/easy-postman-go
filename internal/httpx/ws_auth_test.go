package httpx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"easy-postman-go/internal/model"
)

// WebSocket 握手也应注入与 HTTP / SSE 相同的认证信息。
func TestDialWSAuth(t *testing.T) {
	cases := []struct {
		name       string
		req        *model.Request
		scope      map[string]string
		wantHeader string
		wantValue  string
		wantQuery  string
	}{
		{
			name: "Bearer",
			req: &model.Request{
				Method: "GET", URL: "/ws", AuthType: model.AuthTypeBearer, AuthToken: "{{token}}",
			},
			scope:      map[string]string{"token": "secret"},
			wantHeader: "Authorization", wantValue: "Bearer secret",
		},
		{
			name: "APIKeyHeader",
			req: &model.Request{
				Method: "GET", URL: "/ws", AuthType: model.AuthTypeAPIKey,
				AuthKeyName: "X-API-Key", AuthKeyValue: "k-1", AuthKeyPlace: model.AuthPlaceHeader,
			},
			wantHeader: "X-API-Key", wantValue: "k-1",
		},
		{
			name: "APIKeyQuery",
			req: &model.Request{
				Method: "GET", URL: "/ws", AuthType: model.AuthTypeAPIKey,
				AuthKeyName: "api_key", AuthKeyValue: "{{key}}", AuthKeyPlace: model.AuthPlaceQuery,
			},
			scope:     map[string]string{"key": "k-2"},
			wantQuery: "k-2",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			type captured struct {
				header http.Header
				query  string
			}
			got := make(chan captured, 1)
			up := websocket.Upgrader{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				got <- captured{header: r.Header.Clone(), query: r.URL.Query().Get("api_key")}
				conn, err := up.Upgrade(w, r, nil)
				if err != nil {
					return
				}
				_ = conn.Close()
			}))
			defer srv.Close()

			req := *c.req
			req.URL = srv.URL + c.req.URL
			conn, err := DialWS(context.Background(), &req, c.scope, Options{Timeout: 3 * time.Second})
			if err != nil {
				t.Fatalf("DialWS 失败: %v", err)
			}
			_ = conn.Close()
			select {
			case cap := <-got:
				if c.wantHeader != "" && cap.header.Get(c.wantHeader) != c.wantValue {
					t.Errorf("%s = %q, 期望 %q", c.wantHeader, cap.header.Get(c.wantHeader), c.wantValue)
				}
				if c.wantQuery != "" && cap.query != c.wantQuery {
					t.Errorf("api_key query = %q, 期望 %q", cap.query, c.wantQuery)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("超时：服务端未收到握手请求")
			}
		})
	}
}
