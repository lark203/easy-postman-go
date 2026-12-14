// Package cookies 实现可持久化的 http.CookieJar，落盘到 <workspace>/cookies.json。
//
// 与标准库 net/http/cookiejar 的差别：条目可导出、可手工增删改、可持久化；
// 语义按 RFC 6265 子集实现（domain / path / Secure / Expires / Max-Age）。
// 会话 Cookie（没有 Max-Age 也没有 Expires）只留在内存，不写盘。
package cookies

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"easy-postman-go/internal/storefile"
)

// FileName 是工作区里的 Cookie 文件名。
const FileName = "cookies.json"

// Entry 是一条 Cookie。Session 为 true 的条目只在内存，不落盘。
type Entry struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain"`
	Path     string    `json:"path"`
	Expires  time.Time `json:"expires,omitempty"`
	Secure   bool      `json:"secure,omitempty"`
	HTTPOnly bool      `json:"httpOnly,omitempty"`
	HostOnly bool      `json:"hostOnly,omitempty"`
	Session  bool      `json:"-"`
	Created  time.Time `json:"created"`
}

// Store 是线程安全、可持久化的 CookieJar。
type Store struct {
	mu      sync.Mutex
	path    string
	entries []Entry
	warn    string
}

// Open 加载 cookies.json。缺失或损坏都不阻断启动，损坏时另存现场。
func Open(dir string) (*Store, error) {
	s := &Store{path: storefile.Ensure(dir, FileName)}
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, fmt.Errorf("读取 %s 失败: %w", FileName, err)
	}
	var arr []Entry
	if err := json.Unmarshal(raw, &arr); err != nil {
		bad := s.path + ".corrupt"
		if renErr := os.Rename(s.path, bad); renErr == nil {
			s.warn = fmt.Sprintf("Cookie 文件损坏，已回退为空列表，原文件另存为 %s", filepath.Base(bad))
		} else {
			s.warn = "Cookie 文件损坏，已回退为空列表（原文件未能另存）"
		}
		return s, nil
	}
	for i := range arr {
		if arr[i].Path == "" {
			arr[i].Path = "/"
		}
		if arr[i].Created.IsZero() {
			arr[i].Created = time.Now()
		}
		arr[i].Domain = normalizeDomain(arr[i].Domain)
	}
	s.entries = arr
	s.dropExpired(time.Now())
	return s, nil
}

// Warning 返回启动时的非致命提示。
func (s *Store) Warning() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.warn
}

// Path 返回 Cookie 文件绝对路径。
func (s *Store) Path() string { return s.path }

// Len 返回当前内存中的条目数（含会话 Cookie）。
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropExpired(time.Now())
	return len(s.entries)
}

// All 返回全部未过期条目的快照（含会话 Cookie），供管理器展示。
func (s *Store) All() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropExpired(time.Now())
	out := make([]Entry, len(s.entries))
	copy(out, s.entries)
	return out
}

// SetCookies 实现 http.CookieJar：处理响应里的 Set-Cookie 并立即落盘。
func (s *Store) SetCookies(u *url.URL, list []*http.Cookie) {
	if u == nil {
		return
	}
	now := time.Now()
	host := strings.ToLower(u.Hostname())

	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropExpired(now)
	changed := false
	for _, c := range list {
		if c == nil || c.Name == "" {
			continue
		}
		domain := normalizeDomain(c.Domain)
		hostOnly := false
		if domain == "" {
			domain = host
			hostOnly = true
		} else if !domainOK(host, domain) {
			// 拒绝给别的域设置 Cookie（防止越域写入）。
			continue
		}
		path := c.Path
		if path == "" || !strings.HasPrefix(path, "/") {
			path = defaultPath(u.Path)
		}

		e := Entry{
			Name: c.Name, Value: c.Value, Domain: domain, Path: path,
			Secure: c.Secure, HTTPOnly: c.HttpOnly, HostOnly: hostOnly, Created: now,
		}
		expired := false
		switch {
		case c.MaxAge < 0:
			expired = true
		case c.MaxAge > 0:
			e.Expires = now.Add(time.Duration(c.MaxAge) * time.Second)
		case !c.Expires.IsZero():
			e.Expires = c.Expires
			expired = !e.Expires.After(now)
		default:
			// 既无 Max-Age 也无 Expires：会话 Cookie，仅内存。
			e.Session = true
		}

		s.remove(domain, path, c.Name)
		changed = true
		if !expired {
			s.entries = append(s.entries, e)
		}
	}
	if changed {
		_ = s.flush()
	}
}

// Cookies 实现 http.CookieJar：返回匹配当前 URL 且未过期的 Cookie。
func (s *Store) Cookies(u *url.URL) []*http.Cookie {
	if u == nil {
		return nil
	}
	now := time.Now()
	host := strings.ToLower(u.Hostname())
	scheme := strings.ToLower(u.Scheme)
	reqPath := u.Path
	if reqPath == "" {
		reqPath = "/"
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropExpired(now)

	var matched []Entry
	for _, e := range s.entries {
		if e.Secure && scheme != "https" && scheme != "wss" {
			continue
		}
		if e.HostOnly {
			if host != e.Domain {
				continue
			}
		} else if !domainOK(host, e.Domain) {
			continue
		}
		if !pathMatch(reqPath, e.Path) {
			continue
		}
		matched = append(matched, e)
	}
	// RFC 6265：path 更长的先发，同长度按创建时间升序。
	sort.SliceStable(matched, func(i, j int) bool {
		if len(matched[i].Path) != len(matched[j].Path) {
			return len(matched[i].Path) > len(matched[j].Path)
		}
		return matched[i].Created.Before(matched[j].Created)
	})
	out := make([]*http.Cookie, 0, len(matched))
	for _, e := range matched {
		out = append(out, &http.Cookie{Name: e.Name, Value: e.Value})
	}
	return out
}

// Add 手工新增 / 覆盖一条 Cookie（同 domain+path+name 视为同一条）。
func (s *Store) Add(e Entry) error {
	if strings.TrimSpace(e.Name) == "" {
		return errors.New("Cookie 名称不能为空")
	}
	e.Name = strings.TrimSpace(e.Name)
	e.Domain = normalizeDomain(e.Domain)
	if e.Domain == "" {
		return errors.New("Cookie 域名不能为空")
	}
	if e.Path == "" || !strings.HasPrefix(e.Path, "/") {
		e.Path = "/" + strings.TrimPrefix(e.Path, "/")
	}
	if e.Created.IsZero() {
		e.Created = time.Now()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropExpired(time.Now())
	s.remove(e.Domain, e.Path, e.Name)
	s.entries = append(s.entries, e)
	return s.flush()
}

// Delete 按 domain+path+name 删除，返回是否命中。
func (s *Store) Delete(name, domain, path string) (bool, error) {
	domain = normalizeDomain(domain)
	if path == "" {
		path = "/"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	before := len(s.entries)
	s.remove(domain, path, name)
	if len(s.entries) == before {
		return false, nil
	}
	return true, s.flush()
}

// Clear 清空全部 Cookie（含会话 Cookie）。
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = nil
	return s.flush()
}

// remove 删除同名同域同路径的条目。调用方必须持锁。
func (s *Store) remove(domain, path, name string) {
	kept := s.entries[:0]
	for _, e := range s.entries {
		if e.Domain == domain && e.Path == path && e.Name == name {
			continue
		}
		kept = append(kept, e)
	}
	s.entries = kept
}

// dropExpired 从内存移除过期条目。调用方必须持锁；不单独写盘，
// 下一次 SetCookies / Add / Delete 的 flush 会把清理结果一起落盘。
func (s *Store) dropExpired(now time.Time) bool {
	kept := s.entries[:0]
	changed := false
	for _, e := range s.entries {
		if !e.Expires.IsZero() && !e.Expires.After(now) {
			changed = true
			continue
		}
		kept = append(kept, e)
	}
	s.entries = kept
	return changed
}

// flush 原子写盘，跳过会话 Cookie。调用方必须持锁。
func (s *Store) flush() error {
	arr := make([]Entry, 0, len(s.entries))
	for _, e := range s.entries {
		if !e.Session {
			arr = append(arr, e)
		}
	}
	buf, err := json.MarshalIndent(arr, "", "    ")
	if err != nil {
		return err
	}
	buf = append(buf, '\n')
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, buf, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func normalizeDomain(d string) string {
	d = strings.ToLower(strings.TrimSpace(d))
	d = strings.TrimPrefix(d, ".")
	// 容忍用户直接粘了完整 URL。
	if i := strings.Index(d, "://"); i >= 0 {
		d = d[i+3:]
	}
	if i := strings.IndexAny(d, "/:"); i >= 0 {
		d = d[:i]
	}
	return strings.TrimPrefix(d, ".")
}

// domainOK 判断 host 是否落在 domain 范围内（含 host-only 的等值情况）。
func domainOK(host, domain string) bool {
	host = strings.ToLower(host)
	domain = strings.ToLower(domain)
	if host == domain {
		return true
	}
	// 单标签域（如 "com"）不允许跨主机设置。
	if !strings.Contains(domain, ".") {
		return false
	}
	return strings.HasSuffix(host, "."+domain)
}

// defaultPath 是 RFC 6265 的 default-path。
func defaultPath(p string) string {
	if p == "" || !strings.HasPrefix(p, "/") {
		return "/"
	}
	if i := strings.LastIndex(p, "/"); i > 0 {
		return p[:i]
	}
	return "/"
}

func pathMatch(reqPath, cookiePath string) bool {
	if reqPath == cookiePath {
		return true
	}
	if !strings.HasPrefix(reqPath, cookiePath) {
		return false
	}
	if strings.HasSuffix(cookiePath, "/") {
		return true
	}
	return len(reqPath) > len(cookiePath) && reqPath[len(cookiePath)] == '/'
}
