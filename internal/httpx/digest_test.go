package httpx

import (
	"context"
	"crypto/md5" //nolint:gosec // Digest 规范要求
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"easy-postman-go/internal/model"
)

// RFC 2617 §3.5 的经典向量，作为算法正确性的独立锚点。
func TestDigestResponseRFC2617Vector(t *testing.T) {
	got, err := digestResponse("GET", "/dir/index.html", "MD5",
		"testrealm@host.com", "dcd98b7102dd2f0e8b11d0f600bfb0c093",
		"00000001", "0a4f113b", "auth", "Mufasa", "Circle Of Life")
	if err != nil {
		t.Fatal(err)
	}
	if got != "6629fae49393a05397450978507c4ef1" {
		t.Errorf("response = %q, 期望 6629fae49393a05397450978507c4ef1", got)
	}
}

// 四种算法 + 无 qop：期望值由测试侧用标准库独立重算，不复用生产实现。
func TestDigestResponseAlgorithms(t *testing.T) {
	const (
		realm  = "http-auth@example.org"
		nonce  = "7ypf/xlj9XXwfDPEoM4URrv/xcxhBQThg=="
		cnonce = "f2/wE4q74E6zIJEtWaHKaf5wv/H5QzzpXusqGemxURZJgk="
		nc     = "00000001"
		user   = "Mufasa"
		pass   = "Circle of Life"
		method = "GET"
		uri    = "/dir/index.html"
	)
	for _, tc := range []struct {
		alg, qop string
	}{
		{"MD5", "auth"}, {"MD5-sess", "auth"},
		{"SHA-256", "auth"}, {"SHA-256-sess", "auth"},
		{"MD5", ""}, {"SHA-256", ""},
	} {
		t.Run(tc.alg+"_qop="+tc.qop, func(t *testing.T) {
			got, err := digestResponse(method, uri, tc.alg, realm, nonce, nc, cnonce, tc.qop, user, pass)
			if err != nil {
				t.Fatal(err)
			}
			want := independentDigest(tc.alg, method, uri, realm, nonce, nc, cnonce, tc.qop, user, pass)
			if got != want {
				t.Errorf("response = %q, 期望 %q", got, want)
			}
		})
	}
}

// independentDigest 直接用标准库算，避免与生产实现循环论证。
func independentDigest(alg, method, uri, realm, nonce, nc, cnonce, qop, user, pass string) string {
	h := func(s string) string {
		if strings.HasPrefix(alg, "SHA-256") {
			sum := sha256.Sum256([]byte(s))
			return hex.EncodeToString(sum[:])
		}
		sum := md5.Sum([]byte(s)) //nolint:gosec // 测试向量
		return hex.EncodeToString(sum[:])
	}
	ha1 := h(user + ":" + realm + ":" + pass)
	if strings.HasSuffix(alg, "-sess") {
		ha1 = h(ha1 + ":" + nonce + ":" + cnonce)
	}
	ha2 := h(method + ":" + uri)
	if qop == "auth" {
		return h(ha1 + ":" + nonce + ":" + nc + ":" + cnonce + ":" + qop + ":" + ha2)
	}
	return h(ha1 + ":" + nonce + ":" + ha2)
}

func TestParseAuthParams(t *testing.T) {
	got := parseAuthParams(`realm="test,realm", nonce="abc", qop="auth,auth-int", algorithm=MD5, stale=FALSE, opaque="a\"b"`)
	want := map[string]string{
		"realm": "test,realm", "nonce": "abc", "qop": "auth,auth-int",
		"algorithm": "MD5", "stale": "FALSE", "opaque": `a"b`,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, 期望 %q", k, got[k], v)
		}
	}
	if _, ok := parseDigestChallenge([]string{`Basic realm="x"`, `Digest realm="r", nonce="n"`}); !ok {
		t.Error("混合挑战里应能挑出 Digest")
	}
	if _, ok := parseDigestChallenge([]string{`Basic realm="x"`}); ok {
		t.Error("没有 Digest 挑战时不应误判")
	}
}

// digestServer 第一次返回 401 挑战，第二次独立校验 Authorization 后返回 200。
// 返回快照函数，避免测试读计数时与 handler goroutine 产生数据竞争。
func digestServer(t *testing.T, alg, qop string) (*httptest.Server, func() (int, []string)) {
	t.Helper()
	const (
		realm = "testrealm@host.com"
		nonce = "dcd98b7102dd2f0e8b11d0f600bfb0c093"
		user  = "Mufasa"
		pass  = "Circle Of Life"
	)
	var mu sync.Mutex
	count := 0
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		count++
		bodies = append(bodies, string(body))
		n := count
		mu.Unlock()

		auth := r.Header.Get("Authorization")
		if auth == "" {
			ch := fmt.Sprintf(`Digest realm="%s", nonce="%s", qop="%s", algorithm=%s, opaque="opq", stale=FALSE`,
				realm, nonce, qop, alg)
			w.Header().Set("WWW-Authenticate", ch)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if n != 2 {
			t.Errorf("认证请求应为第 2 次，实际第 %d 次", n)
		}
		p := parseAuthParams(strings.TrimPrefix(auth, "Digest "))
		want := independentDigest(alg, r.Method, r.URL.RequestURI(), realm, nonce,
			p["nc"], p["cnonce"], p["qop"], user, pass)
		if p["response"] != want {
			w.Header().Set("X-Mismatch", "want="+want+" got="+p["response"])
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if p["username"] != user || p["realm"] != realm || p["nonce"] != nonce || p["opaque"] != "opq" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("authenticated"))
	}))
	snap := func() (int, []string) {
		mu.Lock()
		defer mu.Unlock()
		return count, append([]string(nil), bodies...)
	}
	return srv, snap
}

func TestSendDigestChallengeRoundTrip(t *testing.T) {
	for _, tc := range []struct{ alg, qop string }{
		{"MD5", "auth"}, {"MD5-sess", "auth"},
		{"SHA-256", "auth"}, {"SHA-256-sess", "auth"},
		{"MD5", ""}, {"SHA-256", ""},
		{"MD5", "auth,auth-int"}, // qop 列表里取 auth
	} {
		t.Run(tc.alg+"_qop="+tc.qop, func(t *testing.T) {
			srv, snap := digestServer(t, tc.alg, tc.qop)
			defer srv.Close()
			req := &model.Request{
				Method: "POST", URL: srv.URL + "/dir/index.html?a=1",
				AuthType: model.AuthTypeDigest, AuthUser: "Mufasa", AuthPass: "Circle Of Life",
				BodyType: "raw", Body: `{"k":1}`,
			}
			res, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second})
			if err != nil {
				t.Fatalf("Send 失败: %v", err)
			}
			if res.Status != http.StatusOK {
				t.Fatalf("status = %d, 期望 200（挑战重发失败）", res.Status)
			}
			if string(res.Body) != "authenticated" {
				t.Errorf("body = %q", res.Body)
			}
			count, bodies := snap()
			if count != 2 {
				t.Errorf("请求次数 = %d, 期望 2（一次 401 + 一次带认证重发）", count)
			}
			if len(bodies) != 2 || bodies[0] != `{"k":1}` || bodies[1] != `{"k":1}` {
				t.Errorf("body 未正确重放: %v", bodies)
			}
		})
	}
}

// 变量也能用在 Digest 凭据里；未解析的变量不应触发挑战重发。
func TestSendDigestVars(t *testing.T) {
	t.Run("resolved", func(t *testing.T) {
		srv, snap := digestServer(t, "MD5", "auth")
		defer srv.Close()
		req := &model.Request{
			Method: "GET", URL: srv.URL + "/dir/index.html",
			AuthType: model.AuthTypeDigest, AuthUser: "{{u}}", AuthPass: "{{p}}",
		}
		res, err := Send(context.Background(), req,
			map[string]string{"u": "Mufasa", "p": "Circle Of Life"}, Options{Timeout: 5 * time.Second})
		count, _ := snap()
		if err != nil || res.Status != http.StatusOK || count != 2 {
			t.Errorf("变量替换失败: err=%v status=%d count=%d", err, res.Status, count)
		}
	})
	t.Run("unresolved", func(t *testing.T) {
		srv, snap := digestServer(t, "MD5", "auth")
		defer srv.Close()
		req := &model.Request{
			Method: "GET", URL: srv.URL + "/dir/index.html",
			AuthType: model.AuthTypeDigest, AuthUser: "{{missing}}", AuthPass: "p",
		}
		res, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		count, _ := snap()
		if res.Status != http.StatusUnauthorized || count != 1 {
			t.Errorf("未解析变量不应发起第二次请求: status=%d count=%d", res.Status, count)
		}
	})
}

// 服务器不返回 Digest 挑战时不应重发，也不应破坏正常响应。
func TestSendDigestWithoutChallenge(t *testing.T) {
	var mu sync.Mutex
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		count++
		mu.Unlock()
		w.Header().Set("WWW-Authenticate", `Basic realm="x"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	req := &model.Request{Method: "GET", URL: srv.URL, AuthType: model.AuthTypeDigest, AuthUser: "u", AuthPass: "p"}
	res, err := Send(context.Background(), req, nil, Options{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if res.Status != http.StatusUnauthorized || count != 1 {
		t.Errorf("无 Digest 挑战时应原样返回 401 且不重发: status=%d count=%d", res.Status, count)
	}
}

// SSE 走同一个挑战-重发层。
func TestStreamSSEDigest(t *testing.T) {
	var mu sync.Mutex
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		count++
		n := count
		mu.Unlock()
		if n == 1 {
			w.Header().Set("WWW-Authenticate",
				`Digest realm="testrealm@host.com", nonce="dcd98b7102dd2f0e8b11d0f600bfb0c093", qop="auth", algorithm=MD5`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Digest ") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: hi\n\n"))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var events []string
	err := StreamSSE(ctx, &model.Request{
		Method: "GET", URL: srv.URL, AuthType: model.AuthTypeDigest,
		AuthUser: "Mufasa", AuthPass: "Circle Of Life",
	}, nil, Options{}, func(ev SSEEvent) { events = append(events, ev.Data) })
	if err != nil && err != context.Canceled {
		t.Fatalf("StreamSSE 失败: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if count != 2 || len(events) != 1 || events[0] != "hi" {
		t.Errorf("SSE Digest 失败: count=%d events=%v", count, events)
	}
}

// WebSocket 握手不走 http.Client，应明确报错而不是静默无认证。
func TestDialWSRejectsDigest(t *testing.T) {
	_, err := DialWS(context.Background(),
		&model.Request{Method: "GET", URL: "ws://127.0.0.1:1/x", AuthType: model.AuthTypeDigest},
		nil, Options{})
	if err == nil || !strings.Contains(err.Error(), "Digest") {
		t.Errorf("DialWS 应明确拒绝 Digest，实际 err=%v", err)
	}
}
