package model

import "testing"

// placement 归一化：Java 常量、Postman 的 in 值、早期 Go 版写过的 "Query" 都要收敛。
func TestAuthPlacement(t *testing.T) {
	cases := []struct {
		in       string
		query    bool
		normized string
	}{
		{AuthPlaceHeader, false, AuthPlaceHeader},
		{AuthPlaceQuery, true, AuthPlaceQuery},
		{"query", true, AuthPlaceQuery},
		{"Query", true, AuthPlaceQuery},
		{"QUERY PARAMS", true, AuthPlaceQuery},
		{"header", false, AuthPlaceHeader},
		{"", false, AuthPlaceHeader},
		{"unknown", false, AuthPlaceHeader},
	}
	for _, c := range cases {
		if got := IsQueryPlacement(c.in); got != c.query {
			t.Errorf("IsQueryPlacement(%q) = %v, 期望 %v", c.in, got, c.query)
		}
		if got := NormalizePlacement(c.in); got != c.normized {
			t.Errorf("NormalizePlacement(%q) = %q, 期望 %q", c.in, got, c.normized)
		}
	}
}

// 历史/异常写盘值收敛：早期界面写过「无」，Java 版会当成 Inherit，语义是错的。
func TestNormalizeAuthType(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", AuthTypeInherit},
		{"无", AuthTypeNone},
		{"none", AuthTypeNone},
		{"Bearer Token", AuthTypeBearer},
		{"bearer token", AuthTypeBearer},
		{"Digest Auth", AuthTypeDigest},
		{"Inherit auth from parent", AuthTypeInherit},
		{"未知识别不了", AuthTypeInherit},
	}
	for _, c := range cases {
		if got := NormalizeAuthType(c.in); got != c.want {
			t.Errorf("NormalizeAuthType(%q) = %q, 期望 %q", c.in, got, c.want)
		}
	}
}

// 认证类型常量必须与 Java 版枚举字面量一致，任何改动都会破坏工作区 1:1 兼容。
func TestAuthTypeConstants(t *testing.T) {
	want := []string{
		"Inherit auth from parent", "No Auth", "API Key",
		"Basic Auth", "Bearer Token", "Digest Auth",
	}
	if len(AuthTypeValues) != len(want) {
		t.Fatalf("认证类型数量 = %d, 期望 %d", len(AuthTypeValues), len(want))
	}
	for i := range want {
		if AuthTypeValues[i] != want[i] {
			t.Errorf("AuthTypeValues[%d] = %q, 期望 %q", i, AuthTypeValues[i], want[i])
		}
	}
}
