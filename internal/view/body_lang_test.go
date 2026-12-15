package view

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"easy-postman-go/internal/model"
)

// 请求体语言（BodyLang）保存后不丢失；body 类型与内容同样保留。
func TestBodyLangPersists(t *testing.T) {
	app := New(tempWS(t))
	r := &model.Request{ID: "r1", Name: "r1", Method: "POST", URL: "https://x.test/a", BodyType: "raw", Body: "<a/>"}
	app.ws.Collections = []*model.Node{{Type: "group", ID: "g1", Name: "集合",
		Children: []*model.Node{{Type: "request", Data: r}}}}
	app.OpenRequest(r)
	tab := app.Cur()
	tab.BodyType = "raw"
	tab.BodyLang = "XML"
	tab.Body = "<root><a/></root>"
	if err := app.Save(); err != nil {
		t.Fatal(err)
	}

	ws := reopenWS(t, app)
	app2 := New(ws)
	r2 := ws.FindRequest("r1")
	if r2 == nil {
		t.Fatal("保存后找不到请求")
	}
	app2.OpenRequest(r2)
	got := app2.Cur()
	if got.BodyLang != "XML" {
		t.Errorf("BodyLang 未持久化: %q", got.BodyLang)
	}
	if got.BodyType != "raw" || got.Body != "<root><a/></root>" {
		t.Errorf("请求体未持久化: type=%q body=%q", got.BodyType, got.Body)
	}
}

// 五种请求体都要能实际发出去（Content-Type 与 body 内容正确）。
func TestRequestBodyTypesSend(t *testing.T) {
	var gotCT, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cases := []struct {
		name   string
		prep   func(tab *OpenTab)
		wantCT string
		want   string
	}{
		{"raw JSON", func(tab *OpenTab) {
			tab.BodyType, tab.BodyLang, tab.Body = "raw", "JSON", `{"a":1}`
		}, "application/json", `{"a":1}`},
		{"raw Text", func(tab *OpenTab) {
			tab.BodyType, tab.BodyLang, tab.Body = "raw", "Text", "hello"
		}, "text/plain", "hello"},
		{"raw XML", func(tab *OpenTab) {
			tab.BodyType, tab.BodyLang, tab.Body = "raw", "XML", "<a/>"
		}, "application/xml", "<a/>"},
		{"form-data", func(tab *OpenTab) {
			tab.BodyType, tab.FormData = "form-data", []model.KV{{Enabled: true, Key: "f", Value: "v"}}
		}, "multipart/form-data", `name="f"`},
		{"x-www-form-urlencoded", func(tab *OpenTab) {
			tab.BodyType, tab.Urlencoded = "x-www-form-urlencoded", []model.KV{{Enabled: true, Key: "a", Value: "b"}}
		}, "application/x-www-form-urlencoded", "a=b"},
	}
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			app := appWithTab(t, &model.Request{ID: "r1", Name: "r1", Method: "POST", URL: "https://x.test/a"})
			tab := app.Cur()
			tab.URL = srv.URL + "/body"
			tab.Headers = nil
			c.prep(tab)
			gotCT, gotBody = "", ""
			app.send(tab)
			waitSendDone(t, app)
			if !strings.Contains(gotCT, c.wantCT) {
				t.Errorf("Content-Type = %q, want %q", gotCT, c.wantCT)
			}
			if !strings.Contains(gotBody, c.want) {
				t.Errorf("body = %q, want 含 %q", gotBody, c.want)
			}
		})
	}
}
