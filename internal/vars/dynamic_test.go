package vars

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDynamicValueFormats(t *testing.T) {
	checks := []struct {
		key   string
		valid func(string) bool
		desc  string
	}{
		{"$timestamp", func(v string) bool {
			n, err := strconv.ParseInt(v, 10, 64)
			return err == nil && n > 1_600_000_000 && n < 4_000_000_000
		}, "秒级时间戳"},
		{"$isoTimestamp", func(v string) bool {
			_, err := time.Parse(time.RFC3339, v)
			return err == nil
		}, "RFC3339 时间"},
		{"$uuid", func(v string) bool {
			return regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(v)
		}, "UUID v4"},
		{"$randomInt", func(v string) bool {
			n, err := strconv.Atoi(v)
			return err == nil && n >= 0 && n <= 1000
		}, "0~1000 随机整数"},
		{"$randomString", func(v string) bool {
			if len(v) != 10 {
				return false
			}
			for _, r := range v {
				if !strings.ContainsRune(alnum, r) {
					return false
				}
			}
			return true
		}, "10 位字母数字"},
		{"$guid", func(v string) bool { return len(v) == 36 }, "别名 $guid"},
		{"$randomUUID", func(v string) bool { return len(v) == 36 }, "别名 $randomUUID"},
		{"$randomAlphaNumeric", func(v string) bool { return len(v) == 10 }, "别名 $randomAlphaNumeric"},
		{"$randomBoolean", func(v string) bool { return v == "true" || v == "false" }, "随机布尔"},
		{"$randomTF", func(v string) bool { return v == "T" || v == "F" }, "随机 T/F"},
	}
	for _, c := range checks {
		t.Run(c.key, func(t *testing.T) {
			v, ok := DynamicValue(c.key)
			if !ok || !c.valid(v) {
				t.Errorf("%s 生成值 %q 不符合 %s", c.key, v, c.desc)
			}
			if !IsDynamic(c.key) {
				t.Errorf("IsDynamic(%q) 应为 true", c.key)
			}
		})
	}
}

// scope 为空时动态变量仍要生效（旧实现因 len(scope)==0 直接短路，会漏掉）。
func TestResolveDynamicWithEmptyScope(t *testing.T) {
	got := Resolve("/t?ts={{$timestamp}}", nil)
	if strings.Contains(got, "{{") {
		t.Errorf("动态变量未被替换: %q", got)
	}
	if !regexp.MustCompile(`^/t\?ts=\d{10}$`).MatchString(got) {
		t.Errorf("timestamp 格式不对: %q", got)
	}
}

// 用户显式定义的同名变量优先于内置函数。
func TestResolveScopeWinsOverDynamic(t *testing.T) {
	got := Resolve("{{$timestamp}}-{{baseUrl}}", map[string]string{"$timestamp": "fixed", "baseUrl": "http://a"})
	if got != "fixed-http://a" {
		t.Errorf("scope 应优先于动态变量: %q", got)
	}
}

func TestResolveUnknownDynamicKept(t *testing.T) {
	for _, key := range []string{"$nope", "unknown", "{{"} {
		in := "{{" + key + "}}"
		if got := Resolve(in, nil); got != in {
			t.Errorf("未识别占位符应原样保留: %q -> %q", in, got)
		}
		if IsDynamic(key) {
			t.Errorf("IsDynamic(%q) 应为 false", key)
		}
	}
}

// 同一条命令里的多个动态变量分别生成，而不是共用同一个结果。
func TestResolveMultipleDynamic(t *testing.T) {
	got := Resolve("{{$randomString}}/{{$randomString}}", nil)
	parts := strings.Split(got, "/")
	if len(parts) != 2 || len(parts[0]) != 10 || len(parts[1]) != 10 {
		t.Fatalf("替换结果不对: %q", got)
	}
	if parts[0] == parts[1] {
		t.Error("两次动态变量不应完全相同（随机碰撞概率极低）")
	}
}
