package view

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"easy-postman-go/internal/model"
)

// 请求头 / 请求体页签有数据时显示小绿点，且覆盖全部请求体类型
// （raw JSON、raw 文本、form-data、x-www-form-urlencoded）。
func TestRequestTabDotsForHeadersAndBody(t *testing.T) {
	app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "GET", URL: "https://x.test/a"})
	tab := app.Cur()

	hasDot := func(label string) bool {
		_, ok := ui.NewTester(app.View, 1000, 640).Find(label)
		return ok
	}

	if hasDot("绿点:请求头") || hasDot("绿点:请求体") {
		t.Error("空请求不应显示绿点")
	}

	// 请求头：有任何非空的键/值就算有数据（不要求 enabled）。
	tab.Headers = []model.KV{{Key: "X-A", Value: "1"}}
	if !hasDot("绿点:请求头") {
		t.Error("请求头有数据应显示绿点")
	}
	tab.Headers = []model.KV{{Enabled: true, Key: "  ", Value: " "}}
	if hasDot("绿点:请求头") {
		t.Error("空白请求头不应算有数据")
	}

	bodyCases := []struct {
		name string
		prep func()
	}{
		{"raw JSON", func() { tab.BodyType = "raw"; tab.Body = `{"a":1}` }},
		{"raw 文本", func() { tab.BodyType = "raw"; tab.Body = "hello" }},
		{"form-data", func() {
			tab.BodyType = "form-data"
			tab.FormData = []model.KV{{Key: "f", Value: "v"}}
		}},
		{"urlencoded", func() {
			tab.BodyType = "x-www-form-urlencoded"
			tab.Urlencoded = []model.KV{{Key: "a", Value: "b"}}
		}},
	}
	for _, c := range bodyCases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			tab.BodyType, tab.Body, tab.FormData, tab.Urlencoded = "none", "", nil, nil
			c.prep()
			if !hasDot("绿点:请求体") {
				t.Errorf("%s 应显示请求体绿点", c.name)
			}
		})
	}

	tab.BodyType = "form-data"
	tab.FormData = nil
	if hasDot("绿点:请求体") {
		t.Error("form-data 为空不应显示请求体绿点")
	}
}
