package exporter

import (
	"strings"
	"testing"

	"easy-postman-go/internal/model"
)

// binary 请求体导出为 Postman file 模式 + cURL --data-binary，不再告警丢弃。
func TestExportBinaryBody(t *testing.T) {
	r := &model.Request{
		ID: "r1", Name: "上传", Method: "POST", URL: "https://x.test/u",
		BodyType: "binary", Body: "C:/tmp/a.pdf",
	}
	var warns []string
	b := bodyOf(r, &warns)
	if b == nil || b.Mode != "file" || b.File == nil || b.File.Src != r.Body {
		t.Errorf("Postman binary body 映射不对: %+v", b)
	}
	if len(warns) != 0 {
		t.Errorf("binary 不应产生告警: %v", warns)
	}
	if c := Curl(r); !strings.Contains(c, "--data-binary") || !strings.Contains(c, "@C:/tmp/a.pdf") {
		t.Errorf("cURL 未带上二进制文件: %s", c)
	}
}
