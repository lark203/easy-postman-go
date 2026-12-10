package model

import "strings"

// 认证类型常量：与 Java 版 AuthType 枚举的 constant 完全一致，写盘必须存这些值。
// 界面之前用「无」这类本地化文案，会写出 Java 版识别不了的 authType。
const (
	AuthTypeInherit = "Inherit auth from parent"
	AuthTypeNone    = "No Auth"
	AuthTypeAPIKey  = "API Key"
	AuthTypeBasic   = "Basic Auth"
	AuthTypeBearer  = "Bearer Token"
	AuthTypeDigest  = "Digest Auth"
)

// API Key 放置位置：与 Java 版 AuthApiKeyPlacement 枚举的 constant 一致。
const (
	AuthPlaceHeader = "Header"
	AuthPlaceQuery  = "Query Params"
)

// AuthTypeValues 是认证页下拉的顺序，照抄 Java 版 AuthType.values()。
var AuthTypeValues = []string{
	AuthTypeInherit,
	AuthTypeNone,
	AuthTypeAPIKey,
	AuthTypeBasic,
	AuthTypeBearer,
	AuthTypeDigest,
}

// AuthPlaceValues 是 API Key 放置位置下拉的选项。
var AuthPlaceValues = []string{AuthPlaceHeader, AuthPlaceQuery}

// IsQueryPlacement 判断 API Key 是否放在 query。
//
// 除了 Java 常量，还兼容 Postman 的 in=query、以及早期 Go 版写过的 "Query"，
// 避免历史工作区/导出文件读进来被当成 header。
func IsQueryPlacement(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "query", "query params", "queryparams", "query_params":
		return true
	default:
		return false
	}
}

// NormalizePlacement 把任意写法收敛成 Java 常量，保证落盘 1:1。
func NormalizePlacement(s string) string {
	if IsQueryPlacement(s) {
		return AuthPlaceQuery
	}
	return AuthPlaceHeader
}

// NormalizeAuthType 把历史/异常写盘值收敛成 Java 常量。
//
// 早期 Go 版界面用「无」这类本地化文案，写进 collections.json 后 Java 版
// AuthType.fromConstant 会当成 INHERIT，语义就变了。空值与未知值同样按 Java 版
// 的兜底规则归到 Inherit，保证下拉能正确显示且落盘 1:1。
func NormalizeAuthType(s string) string {
	v := strings.TrimSpace(s)
	if v == "" {
		return AuthTypeInherit
	}
	for _, t := range AuthTypeValues {
		if strings.EqualFold(v, t) {
			return t
		}
	}
	switch strings.ToLower(v) {
	case "无", "none", "noauth", "no_auth", "no auth":
		return AuthTypeNone
	}
	return AuthTypeInherit
}
