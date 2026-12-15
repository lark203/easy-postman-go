// Package history 持久化请求历史到 <workspace>/history.json。
//
// 设计要点：
//   - 原子写（临时文件 + rename），进程崩溃不会留下半个 JSON；
//   - 默认上限 500 条，按时间裁剪最旧；上限 0 表示不限；
//   - 文件损坏时回退空列表并另存现场，绝不让应用启动失败；
//   - 记录完整请求（继承后的最终请求）与响应摘要；请求体/响应体单条按 MaxBodyBytes 截断。
package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"easy-postman-go/internal/model"
	"easy-postman-go/internal/storefile"
)

// FileName 是工作区里的历史文件名。
const FileName = "history.json"

// DefaultCap 是默认历史上限。
const DefaultCap = 500

// KV 是一条请求头（避免与 model.KV 耦合，历史层不依赖领域模型）。
type KV struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// MaxBodyBytes 是单条历史里请求体 / 响应体各自保存的最大字节数，超出截断并置 Truncated 标记。
const MaxBodyBytes = 256 * 1024

// CapBody 把文本截到 MaxBodyBytes 以内（按 UTF-8 边界安全回退），返回结果与是否发生截断。
func CapBody(s string) (string, bool) {
	if len(s) <= MaxBodyBytes {
		return s, false
	}
	b := []byte(s)[:MaxBodyBytes]
	for len(b) > 0 && !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return string(b), true
}

// RespRecord 是历史里保存的响应：状态、响应头、响应体（截断后）与类型。
type RespRecord struct {
	Status      int                 `json:"status"`
	Headers     map[string][]string `json:"headers,omitempty"`
	Body        string              `json:"body,omitempty"`
	ContentType string              `json:"contentType,omitempty"`
	Truncated   bool                `json:"truncated,omitempty"`
}

// Entry 是一条历史记录。Status 为 0 表示发送失败，Error 存错误摘要。
type Entry struct {
	ID              string    `json:"id"`
	Time            time.Time `json:"time"`
	Method          string    `json:"method"`
	URL             string    `json:"url"`
	Status          int       `json:"status"`
	DurationMs      int64     `json:"durationMs"`
	Size            int64     `json:"size"`
	ReqHeaders      []KV      `json:"reqHeaders,omitempty"`
	ReqBody         string    `json:"reqBody,omitempty"`
	RespContentType string    `json:"respContentType,omitempty"`
	Error           string    `json:"error,omitempty"`
	// Request / Response 是完整记录（新版本）；旧记录这两个字段为空，
	// 重放时回退到上面的摘要字段，保证老历史仍可用。
	Request      *model.Request `json:"request,omitempty"`
	ReqTruncated bool           `json:"reqTruncated,omitempty"`
	Response     *RespRecord    `json:"response,omitempty"`
}

// file 是落盘结构。cap 一并持久化，重启后上限不会回退到默认值。
// 顶层用对象而不是裸数组，是为了能带 cap；纯数组写法仍能兼容读入。
type file struct {
	Cap     int     `json:"cap"`
	Entries []Entry `json:"entries"`
}

// Store 是线程安全的历史存储。
type Store struct {
	mu      sync.Mutex
	path    string
	cap     int
	entries []Entry // 恒定按 Time 降序（最新在前）
	warn    string
	seq     uint64
}

// Open 加载历史。文件不存在或损坏都不返回致命错误；损坏时把原文件另存为 .corrupt。
func Open(dir string, defaultCap int) (*Store, error) {
	if defaultCap <= 0 {
		defaultCap = DefaultCap
	}
	s := &Store{path: storefile.Ensure(dir, FileName), cap: defaultCap}

	raw, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, fmt.Errorf("读取 %s 失败: %w", FileName, err)
	}

	var f file
	if err := json.Unmarshal(raw, &f); err != nil {
		// 兼容早期 / 外部工具的纯数组写法。
		var arr []Entry
		if err2 := json.Unmarshal(raw, &arr); err2 == nil {
			f = file{Entries: arr}
		} else {
			bad := s.path + ".corrupt"
			if renErr := os.Rename(s.path, bad); renErr == nil {
				s.warn = fmt.Sprintf("历史文件损坏，已回退为空列表，原文件另存为 %s", filepath.Base(bad))
			} else {
				s.warn = "历史文件损坏，已回退为空列表（原文件未能另存）"
			}
			return s, nil
		}
	}
	s.entries = f.Entries
	if f.Cap > 0 {
		s.cap = f.Cap
	}
	// 防御外部编辑：去重 ID、丢弃零值记录、按时间重新排序。
	s.normalize()
	return s, nil
}

// Warning 返回启动时的非致命提示（如文件损坏）。
func (s *Store) Warning() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.warn
}

// Cap 返回当前上限，0 表示不限。
func (s *Store) Cap() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cap
}

// Len 返回当前记录数。
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.entries)
}

// Path 返回历史文件绝对路径（供界面展示）。
func (s *Store) Path() string { return s.path }

// Append 追加一条并立即原子写盘。条目按时间降序插入，并发调用下顺序仍确定。
func (s *Store) Append(e Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	if e.ID == "" {
		s.seq++
		e.ID = fmt.Sprintf("%d-%d", e.Time.UnixNano(), s.seq)
	}
	// 第一个「比新条目更早」的位置即插入点；时间相同则插在相同项之前（最新在前）。
	i := sort.Search(len(s.entries), func(i int) bool {
		return s.entries[i].Time.Before(e.Time)
	})
	s.entries = append(s.entries, Entry{})
	copy(s.entries[i+1:], s.entries[i:])
	s.entries[i] = e

	s.trim()
	return s.flush()
}

// List 按过滤条件返回一份快照（调用方可自由修改）。
func (s *Store) List(f Filter) []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Entry, 0, len(s.entries))
	for _, e := range s.entries {
		if f.Match(e) {
			out = append(out, e)
		}
	}
	return out
}

// All 返回全部记录的快照。
func (s *Store) All() []Entry { return s.List(Filter{}) }

// Delete 按 ID 删除，返回是否命中。
func (s *Store) Delete(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, e := range s.entries {
		if e.ID == id {
			s.entries = append(s.entries[:i], s.entries[i+1:]...)
			return true, s.flush()
		}
	}
	return false, nil
}

// Clear 清空全部记录。
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = nil
	return s.flush()
}

// SetCap 设置上限（0 = 不限），立即裁剪并写盘，下一次 Append 也按新上限生效。
func (s *Store) SetCap(n int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n < 0 {
		n = 0
	}
	s.cap = n
	s.trim()
	return s.flush()
}

// trim 依赖 entries 已按时间降序；截掉尾部即裁掉最旧。调用方必须持锁。
func (s *Store) trim() {
	if s.cap > 0 && len(s.entries) > s.cap {
		s.entries = s.entries[:s.cap]
	}
}

// normalize 在加载后整理数据。调用方必须持锁（Open 里尚未暴露）。
func (s *Store) normalize() {
	seen := make(map[string]bool, len(s.entries))
	kept := make([]Entry, 0, len(s.entries))
	for _, e := range s.entries {
		if e.ID == "" || seen[e.ID] {
			s.seq++
			e.ID = fmt.Sprintf("%d-%d", e.Time.UnixNano(), s.seq)
		}
		seen[e.ID] = true
		if e.Time.IsZero() {
			continue
		}
		kept = append(kept, e)
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].Time.After(kept[j].Time) })
	s.entries = kept
	s.trim()
}

// flush 原子写盘。调用方必须持锁。
func (s *Store) flush() error {
	f := file{Cap: s.cap, Entries: s.entries}
	if f.Entries == nil {
		f.Entries = []Entry{}
	}
	buf, err := json.MarshalIndent(f, "", "    ")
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

// Filter 是历史页的组合筛选条件；空字符串表示不过滤。
type Filter struct {
	Query  string // URL 子串（忽略大小写）
	Method string // 精确方法名（忽略大小写）
	Status string // "" / 2xx / 3xx / 4xx / 5xx / 失败
}

// Match 判断一条记录是否命中全部条件。
func (f Filter) Match(e Entry) bool {
	if f.Query != "" && !strings.Contains(strings.ToLower(e.URL), strings.ToLower(f.Query)) {
		return false
	}
	if f.Method != "" && !strings.EqualFold(f.Method, e.Method) {
		return false
	}
	switch f.Status {
	case "":
		return true
	case "失败":
		return e.Status <= 0
	case "2xx", "3xx", "4xx", "5xx":
		base := int(f.Status[0]-'0') * 100
		return e.Status >= base && e.Status < base+100
	default:
		return true
	}
}

// StatusOptions 是状态段下拉的固定选项。
var StatusOptions = []string{"全部状态", "2xx", "3xx", "4xx", "5xx", "失败"}

// MethodOptions 是方法下拉的固定选项。
var MethodOptions = []string{"全部方法", "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}

// ToFilter 把下拉文案（含「全部」）转成 Filter。
func ToFilter(query, method, status string) Filter {
	if method == "全部方法" {
		method = ""
	}
	if status == "全部状态" {
		status = ""
	}
	return Filter{Query: strings.TrimSpace(query), Method: method, Status: status}
}
