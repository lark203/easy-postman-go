package exporter

import (
	"net/url"
	"strings"

	"easy-postman-go/internal/model"
)

// Curl 把请求导出成一条可直接在 shell 执行的 curl 命令（单行）。
//
// 几点取舍（curl 本身没有对应概念，导出时做无损优先的映射）：
//   - 启用的 query 参数合并进 URL；cURL 里没有独立的「Params 表格」
//   - disabled 的行不导出
//   - x-www-form-urlencoded 用 --data-urlencode 逐项输出，避免因补 Content-Type
//     而让「导出→再导入」多出一个请求头
//   - Bearer / Basic / API Key 分别映射为 -H / -u / -H 或 URL query
func Curl(r *model.Request) string {
	if r == nil {
		return ""
	}
	parts := []string{"curl", "-X", methodOf(r.Method)}

	// URL：先补 API Key(query)，再补启用的 query 参数。
	u := r.URL
	if strings.EqualFold(r.AuthType, model.AuthTypeAPIKey) &&
		model.IsQueryPlacement(r.AuthKeyPlace) && r.AuthKeyName != "" {
		u = addQuery(u, r.AuthKeyName, r.AuthKeyValue)
	}
	for _, kv := range r.Params {
		if kv.Enabled && kv.Key != "" {
			u = addQuery(u, kv.Key, kv.Value)
		}
	}
	parts = append(parts, shellQuote(u))

	// 请求头：跳过会被认证字段重新生成的 Authorization，避免重复。
	for _, h := range r.Headers {
		if !h.Enabled || h.Key == "" {
			continue
		}
		if strings.EqualFold(h.Key, "Authorization") &&
			(strings.EqualFold(r.AuthType, model.AuthTypeBearer) ||
				strings.EqualFold(r.AuthType, model.AuthTypeDigest)) {
			continue
		}
		parts = append(parts, "-H", shellQuote(h.Key+": "+h.Value))
	}

	switch r.AuthType {
	case model.AuthTypeBasic:
		parts = append(parts, "-u", shellQuote(r.AuthUser+":"+r.AuthPass))
	case model.AuthTypeDigest:
		parts = append(parts, "--digest", "-u", shellQuote(r.AuthUser+":"+r.AuthPass))
	case model.AuthTypeBearer:
		parts = append(parts, "-H", shellQuote("Authorization: Bearer "+r.AuthToken))
	case model.AuthTypeAPIKey:
		if !model.IsQueryPlacement(r.AuthKeyPlace) && r.AuthKeyName != "" {
			parts = append(parts, "-H", shellQuote(r.AuthKeyName+": "+r.AuthKeyValue))
		}
	}

	switch r.BodyType {
	case "raw":
		parts = append(parts, "--data-raw", shellQuote(r.Body))
	case "x-www-form-urlencoded":
		for _, kv := range r.Urlencoded {
			if !kv.Enabled || kv.Key == "" {
				continue
			}
			parts = append(parts, "--data-urlencode",
				shellQuote(url.QueryEscape(kv.Key)+"="+url.QueryEscape(kv.Value)))
		}
	case "form-data":
		for _, kv := range r.FormData {
			if !kv.Enabled || kv.Key == "" {
				continue
			}
			v := kv.Value
			if strings.EqualFold(kv.Type, "File") {
				v = "@" + v
			}
			parts = append(parts, "-F", shellQuote(kv.Key+"="+v))
		}
	case "binary":
		if r.Body != "" {
			parts = append(parts, "--data-binary", shellQuote("@"+r.Body))
		}
	}

	return strings.Join(parts, " ")
}

func addQuery(raw, key, value string) string {
	sep := "?"
	if strings.Contains(raw, "?") {
		sep = "&"
	}
	return raw + sep + url.QueryEscape(key) + "=" + url.QueryEscape(value)
}

// shellQuote 用单引号包裹，并把内部单引号替换成 '\”。
// 中文、空格、双引号、$、反斜杠在单引号内都是字面量，不需要额外转义。
func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
