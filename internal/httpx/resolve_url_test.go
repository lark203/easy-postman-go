package httpx

import (
	"strings"
	"testing"

	"easy-postman-go/internal/model"
)

// ResolveURL 供网络日志/历史展示：必须完成变量替换与参数合并。
func TestResolveURL(t *testing.T) {
	req := &model.Request{
		Method: "GET", URL: "{{baseUrl}}/get",
		Params: []model.KV{{Enabled: true, Key: "q", Value: "{{term}}"}},
	}
	scope := map[string]string{"baseUrl": "https://api.example.com", "term": "go"}
	got, err := ResolveURL(req, scope)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "https://api.example.com/get") {
		t.Errorf("URL 未替换变量: %q", got)
	}
	if !strings.Contains(got, "q=go") {
		t.Errorf("查询参数未合并: %q", got)
	}
	if strings.Contains(got, "{{") {
		t.Errorf("结果仍含模板: %q", got)
	}
}
