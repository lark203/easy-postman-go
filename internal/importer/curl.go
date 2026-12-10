package importer

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"easy-postman-go/internal/model"
)

// ParseCurl 把一条 curl 命令解析成请求。
//
// 先按 shell 规则切词（单/双引号、反斜杠转义、行尾 \ 续行、$'...' ANSI-C 引号），
// 再按选项表逐项解析。无法识别或当前不支持的选项一律记入 warnings，不静默丢弃。
func ParseCurl(text string) (*model.Request, []string, error) {
	tokens, err := curlTokens(text)
	if err != nil {
		return nil, nil, err
	}
	if len(tokens) == 0 {
		return nil, nil, errors.New("空的 curl 命令")
	}

	var warns []string
	o := &curlParts{}
	i := 0
	// 首个 token 可以是 curl / curl.exe / 完整路径，跳过。
	if strings.HasPrefix(strings.ToLower(tokens[0]), "curl") ||
		strings.Contains(strings.ToLower(tokens[0]), "/curl") {
		i = 1
	}

	for ; i < len(tokens); i++ {
		tk := tokens[i]
		if !strings.HasPrefix(tk, "-") || tk == "-" {
			if o.url == "" {
				o.url = tk
			} else {
				warns = append(warns, "忽略多余的位置参数："+tk)
			}
			continue
		}

		name, inline, hasInline := strings.Cut(tk, "=")
		need := func() string {
			if hasInline {
				return inline
			}
			if i+1 < len(tokens) {
				i++
				return tokens[i]
			}
			warns = append(warns, "选项 "+name+" 缺少参数")
			return ""
		}

		switch name {
		case "-X", "--request":
			o.method = strings.ToUpper(strings.TrimSpace(need()))
		case "--url":
			o.url = need()
		case "-H", "--header":
			o.headers = append(o.headers, need())
		case "--data-raw", "--data-binary":
			o.dataRaw = append(o.dataRaw, need())
		case "-d", "--data", "--data-ascii":
			o.data = append(o.data, need())
		case "--data-urlencode":
			o.urlencode = append(o.urlencode, need())
		case "-F", "--form":
			o.form = append(o.form, need())
		case "-u", "--user":
			o.user = need()
		case "--digest":
			o.digest = true
		case "-A", "--user-agent":
			o.headers = append(o.headers, "User-Agent: "+need())
		case "-e", "--referer":
			o.headers = append(o.headers, "Referer: "+need())
		case "-b", "--cookie":
			o.headers = append(o.headers, "Cookie: "+need())
		case "-x", "--proxy":
			warns = append(warns, "忽略代理选项 "+name+"（当前发送使用系统代理设置）")
			_ = need() // 必须消费参数，否则代理地址会被误当成 URL
		case "-k", "--insecure":
			warns = append(warns, "忽略 "+name+"（当前客户端统一按系统 CA 校验证书）")
		case "-L", "--location", "--compressed", "-s", "--silent", "-v", "--verbose":
			// 跟随重定向、压缩、静默/详细模式：当前行为已覆盖或不改变请求语义。
		case "-I", "--head":
			o.head = true
		case "-o", "--output", "--connect-timeout", "--max-time", "--retry":
			_ = need() // 与请求内容无关，直接消费参数
		default:
			warns = append(warns, "忽略未知选项："+name)
			// 未知选项可能带参数：若下一个 token 不是选项，一并跳过，避免被误当 URL。
			if !hasInline && i+1 < len(tokens) && !strings.HasPrefix(tokens[i+1], "-") {
				i++
			}
		}
	}

	if o.url == "" {
		return nil, warns, errors.New("curl 命令里没有 URL")
	}
	r := o.request(&warns)
	if r.Name == "" {
		r.Name = "cURL 请求"
	}
	if r.ID == "" {
		r.ID = NewID()
	}
	return r, warns, nil
}

type curlParts struct {
	method, url, user string
	headers           []string
	dataRaw           []string // --data-raw / --data-binary：原始文本，不做 form 猜测
	data              []string // -d / --data / --data-ascii
	urlencode         []string // --data-urlencode
	form              []string // -F / --form
	head              bool
	digest            bool // --digest：与 -u 组合表示 Digest Auth
}

func (o *curlParts) request(warns *[]string) *model.Request {
	r := &model.Request{Method: o.method, URL: o.url, BodyType: "none"}
	if r.Method == "" {
		if len(o.dataRaw)+len(o.data)+len(o.urlencode)+len(o.form) > 0 {
			r.Method = "POST" // curl 提供 data/form 时默认 POST
		} else {
			r.Method = "GET"
		}
	}
	if o.head {
		r.Method = "HEAD"
	}

	var contentType string
	for _, h := range o.headers {
		k, v := cutHeader(h)
		if k == "" {
			*warns = append(*warns, "无法解析的请求头："+h)
			continue
		}
		if strings.EqualFold(k, "Content-Type") {
			contentType = strings.TrimSpace(v)
		}
		if strings.EqualFold(k, "Authorization") && strings.HasPrefix(strings.ToLower(v), "bearer ") {
			// 归到认证字段，不再重复塞进 headers（导出端也据此生成同一条 -H）。
			r.AuthType = model.AuthTypeBearer
			r.AuthToken = strings.TrimSpace(v[len("bearer "):])
			continue
		}
		r.Headers = append(r.Headers, model.KV{Enabled: true, Key: k, Value: v})
	}
	if o.user != "" {
		u, p, _ := strings.Cut(o.user, ":")
		if o.digest {
			r.AuthType, r.AuthUser, r.AuthPass = model.AuthTypeDigest, u, p
		} else {
			r.AuthType, r.AuthUser, r.AuthPass = model.AuthTypeBasic, u, p
		}
	}

	switch {
	case len(o.form) > 0:
		r.BodyType = "form-data"
		for _, f := range o.form {
			k, v := cutKV(f)
			if k == "" {
				continue
			}
			if strings.HasPrefix(v, "@") {
				r.FormData = append(r.FormData, model.KV{Enabled: true, Key: k, Value: v[1:], Type: "File"})
			} else {
				r.FormData = append(r.FormData, model.KV{Enabled: true, Key: k, Value: v, Type: "Text"})
			}
		}
	case len(o.urlencode) > 0:
		r.BodyType = "x-www-form-urlencoded"
		for _, f := range o.urlencode {
			k, v := cutKV(f)
			if k == "" {
				continue
			}
			// 导出端对键/值做了 QueryEscape，这里解回来；手写命令未编码也不受影响。
			if dk, err := url.QueryUnescape(k); err == nil {
				k = dk
			}
			if dv, err := url.QueryUnescape(v); err == nil {
				v = dv
			}
			r.Urlencoded = append(r.Urlencoded, model.KV{Enabled: true, Key: k, Value: v})
		}
	case len(o.dataRaw) > 0:
		r.BodyType = "raw"
		r.Body = strings.Join(o.dataRaw, "&")
	case len(o.data) > 0:
		joined := strings.Join(o.data, "&")
		switch {
		case contentType != "" && !strings.EqualFold(contentType, "application/x-www-form-urlencoded"):
			// 显式声明了 JSON / XML 等：按原始文本处理。
			r.BodyType, r.Body = "raw", joined
		case looksFormEncoded(joined):
			r.BodyType = "x-www-form-urlencoded"
			r.Urlencoded = parseForm(joined)
		default:
			r.BodyType, r.Body = "raw", joined
		}
	}
	return r
}

func cutHeader(s string) (string, string) {
	k, v, ok := strings.Cut(s, ":")
	if !ok {
		return "", ""
	}
	return strings.TrimSpace(k), strings.TrimSpace(v)
}

func cutKV(s string) (string, string) {
	k, v, _ := strings.Cut(s, "=")
	return strings.TrimSpace(k), v
}

// looksFormEncoded 判断 -d 的内容是不是 a=1&b=2 这类表单串。
func looksFormEncoded(s string) bool {
	if s == "" || !strings.Contains(s, "=") {
		return false
	}
	trimmed := strings.TrimSpace(s)
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") || strings.ContainsAny(trimmed, "\r\n") {
		return false
	}
	_, err := url.ParseQuery(s)
	return err == nil
}

func parseForm(s string) []model.KV {
	var out []model.KV
	for _, part := range strings.Split(s, "&") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		if dk, err := url.QueryUnescape(k); err == nil {
			k = dk
		}
		if dv, err := url.QueryUnescape(v); err == nil {
			v = dv
		}
		if k != "" {
			out = append(out, model.KV{Enabled: true, Key: k, Value: v})
		}
	}
	return out
}

// curlTokens 按 shell 规则切词：引号、反斜杠转义、行尾 \ 续行、$'...' ANSI-C 引号。
func curlTokens(s string) ([]string, error) {
	var (
		tokens  []string
		buf     strings.Builder
		inTok   bool
		quote   byte // 0 / '\'' / '"'
		ansi    bool // $'...' 内的 ANSI-C 转义
		escaped bool
	)
	flush := func() {
		if inTok {
			tokens = append(tokens, buf.String())
			buf.Reset()
			inTok = false
		}
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]

		if escaped {
			// ANSI-C 引号里按 \n / \t / \\ 等解析；普通上下文只做字面转义。
			if ansi {
				switch ch {
				case 'n':
					buf.WriteByte('\n')
				case 't':
					buf.WriteByte('\t')
				case 'r':
					buf.WriteByte('\r')
				case '0':
					buf.WriteByte(0)
				default:
					buf.WriteByte(ch)
				}
			} else {
				buf.WriteByte(ch)
			}
			escaped = false
			inTok = true
			continue
		}
		// 引号内：除 ANSI-C 引号里的反斜杠外一律按字面写入。
		// shell 的单引号里 \ 不是转义符，不能吃掉后面的字符。
		if quote != 0 && !(ansi && ch == '\\') {
			if ch == quote {
				if ansi && quote == '\'' {
					ansi = false
				}
				quote = 0
				continue
			}
			buf.WriteByte(ch)
			continue
		}
		if ch == '\\' {
			// 行尾反斜杠 = 续行：吃掉换行与后续缩进，不结束当前 token。
			if i+1 < len(s) && (s[i+1] == '\n' || s[i+1] == '\r') {
				i++
				for i+1 < len(s) && (s[i+1] == ' ' || s[i+1] == '\t' || s[i+1] == '\n' || s[i+1] == '\r') {
					i++
				}
				continue
			}
			escaped = true
			inTok = true
			continue
		}
		if ch == '$' && i+1 < len(s) && s[i+1] == '\'' {
			i++
			quote = '\''
			ansi = true
			inTok = true
			continue
		}
		if ch == '\'' || ch == '"' {
			quote = ch
			inTok = true
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			flush()
			continue
		}
		buf.WriteByte(ch)
		inTok = true
	}
	if quote != 0 {
		return nil, fmt.Errorf("curl 命令引号未闭合")
	}
	if escaped {
		buf.WriteByte('\\')
		inTok = true
	}
	flush()
	return tokens, nil
}
