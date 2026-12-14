package cookies

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/storefile"
)

// writeStoreFile 把内容写到运行时文件的新位置（.easypostman/ 下），自动建目录。
func writeStoreFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := storefile.Path(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// parseSetCookies 走标准库解析，覆盖 Max-Age / Expires / Domain / Path 的真实语义。
func parseSetCookies(t *testing.T, headers ...string) []*http.Cookie {
	t.Helper()
	resp := &http.Response{Header: http.Header{}}
	for _, h := range headers {
		resp.Header.Add("Set-Cookie", h)
	}
	return resp.Cookies()
}

func openTest(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func names(t *testing.T, s *Store, u *url.URL) []string {
	t.Helper()
	var out []string
	for _, c := range s.Cookies(u) {
		out = append(out, c.Name)
	}
	return out
}

// 收到 Set-Cookie 后立即写入、按域/路径匹配、重启后仍在。
func TestSetCookiesPersistsAndReload(t *testing.T) {
	s, dir := openTest(t)
	u := mustURL(t, "https://api.example.com/v1/users")
	s.SetCookies(u, parseSetCookies(t,
		"sid=abc; Path=/; Max-Age=3600",
		"theme=dark; Path=/v1; Domain=example.com; Max-Age=3600",
		"secret=1; Path=/v2; Max-Age=3600",
	))
	got := strings.Join(names(t, s, u), ",")
	if !strings.Contains(got, "sid") || !strings.Contains(got, "theme") {
		t.Fatalf("应匹配 sid 与 theme，实际 %q", got)
	}
	if strings.Contains(got, "secret") {
		t.Errorf("/v2 的 Cookie 不应匹配 /v1/users: %q", got)
	}
	// path 更长的先发。
	if list := names(t, s, u); list[0] != "theme" {
		t.Errorf("应按 path 长度降序，实际首位 %q", list)
	}

	raw, err := os.ReadFile(storefile.Path(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "sid") {
		t.Error("落盘文件缺少 sid")
	}
	var arr []Entry
	if err := json.Unmarshal(raw, &arr); err != nil {
		t.Fatalf("落盘不是合法 JSON: %v", err)
	}
	if len(arr) != 3 {
		t.Errorf("落盘条数 = %d，期望 3", len(arr))
	}

	re, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if re.Len() != 3 {
		t.Errorf("重启后条数 = %d", re.Len())
	}
	if got := strings.Join(names(t, re, u), ","); !strings.Contains(got, "sid") {
		t.Errorf("重启后未恢复 Cookie: %q", got)
	}
	if _, err := os.Stat(storefile.Path(dir, FileName+".tmp")); !os.IsNotExist(err) {
		t.Error("写盘后残留 .tmp 文件")
	}
}

// 会话 Cookie（无 Max-Age / Expires）只在内存，不落盘也不跨重启。
func TestSessionCookieNotPersisted(t *testing.T) {
	s, dir := openTest(t)
	u := mustURL(t, "https://x.test/")
	s.SetCookies(u, parseSetCookies(t, "sess=1; Path=/", "keep=2; Path=/; Max-Age=3600"))
	if s.Len() != 2 {
		t.Errorf("内存中应有 2 条，实际 %d", s.Len())
	}
	raw, err := os.ReadFile(storefile.Path(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sess") {
		t.Error("会话 Cookie 不应落盘")
	}
	if !strings.Contains(string(raw), "keep") {
		t.Error("持久 Cookie 应落盘")
	}
	re, _ := Open(dir)
	if re.Len() != 1 || !strings.Contains(strings.Join(names(t, re, u), ","), "keep") {
		t.Errorf("重启后只应剩持久 Cookie，实际 %q", names(t, re, u))
	}
}

// Max-Age 删除、Expires 过去即失效、Max-Age=0 视为删除。
func TestExpiryRules(t *testing.T) {
	s, _ := openTest(t)
	u := mustURL(t, "https://x.test/")
	s.SetCookies(u, parseSetCookies(t, "a=1; Path=/; Max-Age=3600"))
	if s.Len() != 1 {
		t.Fatal("初始未写入")
	}
	s.SetCookies(u, parseSetCookies(t, "a=; Path=/; Max-Age=0"))
	if s.Len() != 0 {
		t.Errorf("Max-Age=0 应删除同名 Cookie，实际 %d 条", s.Len())
	}

	s.SetCookies(u, parseSetCookies(t, "old=1; Path=/; Expires=Wed, 01 Jan 2020 00:00:00 GMT"))
	if s.Len() != 0 {
		t.Errorf("过期 Cookie 不应留在内存，实际 %d 条", s.Len())
	}
	if got := names(t, s, u); len(got) != 0 {
		t.Errorf("过期 Cookie 不应返回: %q", got)
	}

	// 未来 Expires 正常生效，Max-Age 优先。
	s.SetCookies(u, parseSetCookies(t, "future=1; Path=/; Expires="+time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)))
	if got := names(t, s, u); len(got) != 1 || got[0] != "future" {
		t.Errorf("未来过期时间应生效: %q", got)
	}
}

// host-only / Domain / Path / Secure 四类匹配规则。
func TestDomainPathSecureMatch(t *testing.T) {
	s, _ := openTest(t)
	api := mustURL(t, "https://api.example.com/v1/a")
	other := mustURL(t, "https://other.example.com/v1/a")
	root := mustURL(t, "https://example.com/v1/a")
	v2 := mustURL(t, "https://api.example.com/v2/a")
	plain := mustURL(t, "http://api.example.com/v1/a")

	s.SetCookies(api, parseSetCookies(t,
		"host=1; Path=/; Max-Age=3600",
		"wide=1; Path=/; Domain=example.com; Max-Age=3600",
		"narrow=1; Path=/v1; Max-Age=3600",
		"sec=1; Path=/; Secure; Max-Age=3600",
	))

	if got := strings.Join(names(t, s, api), ","); !strings.Contains(got, "host") || !strings.Contains(got, "wide") || !strings.Contains(got, "narrow") || !strings.Contains(got, "sec") {
		t.Errorf("同源 https 应全部命中: %q", got)
	}
	if got := strings.Join(names(t, s, other), ","); strings.Contains(got, "host") || !strings.Contains(got, "wide") {
		t.Errorf("host-only 不应跨主机，Domain 应跨子域: %q", got)
	}
	if got := strings.Join(names(t, s, root), ","); strings.Contains(got, "host") {
		t.Errorf("host-only 不应匹配父域: %q", got)
	}
	if got := strings.Join(names(t, s, v2), ","); strings.Contains(got, "narrow") {
		t.Errorf("/v1 的 Cookie 不应匹配 /v2: %q", got)
	}
	if got := strings.Join(names(t, s, plain), ","); strings.Contains(got, "sec") {
		t.Errorf("Secure Cookie 不应出现在 http 请求: %q", got)
	}
}

// 手工新增 / 覆盖 / 删除 / 清空都要立即生效并落盘。
func TestManualAddDeleteClear(t *testing.T) {
	s, dir := openTest(t)
	u := mustURL(t, "https://x.test/")
	if err := s.Add(Entry{Name: "manual", Value: "v1", Domain: "x.test", Path: "/"}); err != nil {
		t.Fatal(err)
	}
	if got := names(t, s, u); len(got) != 1 || got[0] != "manual" {
		t.Fatalf("新增后未匹配: %q", got)
	}
	// 同名覆盖，不产生重复。
	if err := s.Add(Entry{Name: "manual", Value: "v2", Domain: ".X.TEST", Path: ""}); err != nil {
		t.Fatal(err)
	}
	if s.Len() != 1 {
		t.Errorf("同名覆盖后条数 = %d", s.Len())
	}
	for _, c := range s.Cookies(u) {
		if c.Value != "v2" {
			t.Errorf("值未更新: %q", c.Value)
		}
	}
	if err := s.Add(Entry{Name: "", Domain: "x.test"}); err == nil {
		t.Error("空名称应报错")
	}
	if err := s.Add(Entry{Name: "x", Domain: ""}); err == nil {
		t.Error("空域名应报错")
	}

	ok, err := s.Delete("manual", "x.test", "/")
	if err != nil || !ok {
		t.Fatalf("Delete: ok=%v err=%v", ok, err)
	}
	if s.Len() != 0 {
		t.Errorf("删除后仍有 %d 条", s.Len())
	}

	_ = s.Add(Entry{Name: "a", Value: "1", Domain: "x.test", Path: "/"})
	_ = s.Add(Entry{Name: "b", Value: "2", Domain: "x.test", Path: "/"})
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if s.Len() != 0 {
		t.Errorf("清空后仍有 %d 条", s.Len())
	}
	re, _ := Open(dir)
	if re.Len() != 0 {
		t.Error("清空未落盘")
	}
}

// 文件损坏时回退空列表并另存现场，不阻断启动。
func TestCorruptFileFallback(t *testing.T) {
	dir := t.TempDir()
	writeStoreFile(t, dir, FileName, []byte(`[ 坏掉`))
	s, err := Open(dir)
	if err != nil {
		t.Fatalf("损坏文件不应导致启动失败: %v", err)
	}
	if s.Len() != 0 || s.Warning() == "" {
		t.Errorf("应回退空列表并给出提示: len=%d warn=%q", s.Len(), s.Warning())
	}
	if _, err := os.Stat(storefile.Path(dir, FileName+".corrupt")); err != nil {
		t.Error("原损坏文件未另存")
	}
}

// T3.3：两段式真实请求 —— 首次 Set-Cookie 写回，第二次自动带上 Cookie。
func TestTwoStepRequestUsesJar(t *testing.T) {
	var seen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/set":
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc-123", Path: "/", MaxAge: 3600})
			_, _ = w.Write([]byte("set"))
		case "/check":
			seen = r.Header.Get("Cookie")
			_, _ = w.Write([]byte(seen))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	s, dir := openTest(t)
	opt := httpx.Options{Timeout: 5 * time.Second, FollowRedirects: true, Jar: s}
	first, err := httpx.Send(context.Background(),
		&model.Request{Method: "GET", URL: srv.URL + "/set"}, nil, opt)
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != 200 {
		t.Fatalf("首次请求状态 = %d", first.Status)
	}
	if s.Len() != 1 {
		t.Fatalf("Set-Cookie 未写回 jar，条数 = %d", s.Len())
	}

	second, err := httpx.Send(context.Background(),
		&model.Request{Method: "GET", URL: srv.URL + "/check"}, nil, opt)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seen, "sid=abc-123") {
		t.Errorf("第二次请求未带上 Cookie: %q", seen)
	}
	if !strings.Contains(string(second.Body), "sid=abc-123") {
		t.Errorf("响应体未回显 Cookie: %q", second.Body)
	}

	// 重启后 Cookie 仍在，且仍会被带上。
	re, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	seen = ""
	if _, err := httpx.Send(context.Background(),
		&model.Request{Method: "GET", URL: srv.URL + "/check"}, nil,
		httpx.Options{Timeout: 5 * time.Second, FollowRedirects: true, Jar: re}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(seen, "sid=abc-123") {
		t.Errorf("重启后 Cookie 未恢复: %q", seen)
	}
}

// WebSocket 握手也接入同一个 Jar：首次 Set-Cookie 写回，第二次握手自动带上。
func TestWebSocketJarRoundTrip(t *testing.T) {
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	var mu sync.Mutex
	var seen string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = r.Header.Get("Cookie")
		mu.Unlock()
		// gorilla 的 Upgrade 会接管连接并自行写响应头，
		// 所以 Set-Cookie 必须走 Upgrade 的 responseHeader 参数，而不是 http.SetCookie(w,...)。
		hdr := http.Header{}
		if r.URL.Path == "/set" {
			hdr.Add("Set-Cookie", (&http.Cookie{
				Name: "wsid", Value: "w-1", Path: "/", MaxAge: 3600,
			}).String())
		}
		c, err := up.Upgrade(w, r, hdr)
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.WriteMessage(websocket.TextMessage, []byte("hi"))
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	s, _ := openTest(t)
	opt := httpx.Options{Timeout: 5 * time.Second, Jar: s}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	first, err := httpx.DialWS(ctx, &model.Request{Method: "GET", URL: wsURL + "/set"}, nil, opt)
	if err != nil {
		t.Fatal(err)
	}
	_ = first.Close()
	if s.Len() != 1 {
		t.Fatalf("WS 握手 Set-Cookie 未写回 jar，条数 = %d", s.Len())
	}

	second, err := httpx.DialWS(ctx, &model.Request{Method: "GET", URL: wsURL + "/check"}, nil, opt)
	if err != nil {
		t.Fatal(err)
	}
	_ = second.Close()
	mu.Lock()
	got := seen
	mu.Unlock()
	if !strings.Contains(got, "wsid=w-1") {
		t.Errorf("WS 握手未带上 Cookie: %q", got)
	}
}
