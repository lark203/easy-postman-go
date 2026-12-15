package importer

import "testing"

// Postman file 模式（binary 请求体）导入为 binary，Body 存文件路径。
func TestImportPostmanBinaryBody(t *testing.T) {
	raw := []byte(`{
      "info": {"name": "集合", "schema": "https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
      "item": [{
        "name": "上传",
        "request": {"method": "POST", "url": "https://x.test/u",
          "body": {"mode": "file", "file": {"src": "C:/tmp/a.pdf"}}}
      }]
    }`)
	n, warns, err := ParsePostmanCollection(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 0 {
		t.Errorf("不应有告警: %v", warns)
	}
	if len(n.Children) != 1 || n.Children[0].Data == nil {
		t.Fatalf("请求未解析: %+v", n.Children)
	}
	r := n.Children[0].Data
	if r.BodyType != "binary" || r.Body != "C:/tmp/a.pdf" {
		t.Errorf("binary 导入不对: type=%q body=%q", r.BodyType, r.Body)
	}
}
