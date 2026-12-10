package importer

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"easy-postman-go/internal/model"
)

// ---- HAR 1.2 结构（只声明用得到的字段） ----

type harFile struct {
	Log struct {
		Entries []harEntry `json:"entries"`
	} `json:"log"`
}

type harEntry struct {
	Request harRequest `json:"request"`
}

type harKV struct {
	Name        string `json:"name"`
	Value       string `json:"value"`
	FileName    string `json:"fileName"`
	ContentType string `json:"contentType"`
}

type harRequest struct {
	Method      string       `json:"method"`
	URL         string       `json:"url"`
	Headers     []harKV      `json:"headers"`
	QueryString []harKV      `json:"queryString"`
	PostData    *harPostData `json:"postData"`
}

type harPostData struct {
	MimeType string  `json:"mimeType"`
	Text     string  `json:"text"`
	Params   []harKV `json:"params"`
}

// ParseHAR 把浏览器导出的 .har 转成按 host 分组的请求集合。
// 无法转成 HTTP 请求的条目记入 warnings 并跳过，不中断整个导入。
func ParseHAR(raw []byte) (*model.Node, []string, error) {
	var f harFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, nil, fmt.Errorf("解析 HAR 失败: %w", err)
	}
	if len(f.Log.Entries) == 0 {
		return nil, nil, errors.New("HAR 里没有 entries")
	}

	root := &model.Node{Type: "group", ID: NewID(), Name: "HAR 导入"}
	var warns []string
	byHost := map[string]*model.Node{}

	for i, e := range f.Log.Entries {
		r, ok := convertHARRequest(e.Request, &warns, i)
		if !ok {
			continue
		}
		host := hostOf(r.URL)
		g := byHost[host]
		if g == nil {
			g = &model.Node{Type: "group", ID: NewID(), Name: host}
			byHost[host] = g
			root.Children = append(root.Children, g) // 保持 HAR 里的出现顺序
		}
		g.Children = append(g.Children, &model.Node{Type: "request", Name: r.Name, Data: r})
	}
	if len(root.Children) == 0 {
		return nil, warns, errors.New("HAR 里没有可用的 HTTP 请求")
	}
	return root, warns, nil
}

func convertHARRequest(hr harRequest, warns *[]string, idx int) (*model.Request, bool) {
	rawURL := strings.TrimSpace(hr.URL)
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" {
		*warns = append(*warns, fmt.Sprintf("跳过第 %d 条：URL 无效 %q", idx+1, hr.URL))
		return nil, false
	}
	if !strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https") {
		*warns = append(*warns, fmt.Sprintf("跳过第 %d 条：非 HTTP 请求 %q", idx+1, hr.URL))
		return nil, false
	}

	r := &model.Request{
		ID: NewID(), Name: harName(u),
		Method: strings.ToUpper(strings.TrimSpace(hr.Method)), URL: hr.URL, BodyType: "none",
	}
	if r.Method == "" {
		r.Method = "GET"
	}
	for _, h := range hr.Headers {
		if h.Name == "" || strings.HasPrefix(h.Name, ":") {
			continue // HTTP/2 伪头部（:method 等）不是真正的请求头
		}
		r.Headers = append(r.Headers, model.KV{Enabled: true, Key: h.Name, Value: h.Value})
	}
	for _, q := range hr.QueryString {
		if q.Name != "" {
			r.Params = append(r.Params, model.KV{Enabled: true, Key: q.Name, Value: q.Value})
		}
	}
	if hr.PostData != nil {
		applyHARPostData(r, hr.PostData, warns, idx)
	}
	return r, true
}

func applyHARPostData(r *model.Request, pd *harPostData, warns *[]string, idx int) {
	mime := strings.ToLower(strings.TrimSpace(strings.Split(pd.MimeType, ";")[0]))
	switch {
	case strings.Contains(mime, "x-www-form-urlencoded"):
		r.BodyType = "x-www-form-urlencoded"
		if len(pd.Params) > 0 {
			for _, p := range pd.Params {
				r.Urlencoded = append(r.Urlencoded, model.KV{Enabled: true, Key: p.Name, Value: p.Value})
			}
		} else if pd.Text != "" {
			r.Urlencoded = parseForm(pd.Text)
		}
	case strings.Contains(mime, "multipart/form-data"):
		r.BodyType = "form-data"
		for _, p := range pd.Params {
			kv := model.KV{Enabled: true, Key: p.Name, Value: p.Value, Type: "Text"}
			if p.FileName != "" {
				kv.Type, kv.Value = "File", p.FileName
			}
			r.FormData = append(r.FormData, kv)
		}
	case pd.Text != "":
		r.BodyType, r.Body = "raw", pd.Text
	case len(pd.Params) > 0:
		// mimeType 缺失但有 params：按表单处理，避免整条请求体丢失。
		r.BodyType = "x-www-form-urlencoded"
		for _, p := range pd.Params {
			r.Urlencoded = append(r.Urlencoded, model.KV{Enabled: true, Key: p.Name, Value: p.Value})
		}
	default:
		*warns = append(*warns, fmt.Sprintf("第 %d 条有 postData 但没有可用内容，已按 none 处理", idx+1))
	}
}

func hostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "其他"
	}
	return u.Host
}

func harName(u *url.URL) string {
	p := strings.Trim(u.Path, "/")
	if p == "" {
		return u.Host
	}
	parts := strings.Split(p, "/")
	if last := parts[len(parts)-1]; last != "" {
		return last
	}
	return u.Host
}
