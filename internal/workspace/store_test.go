package workspace

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"easy-postman-go/internal/model"
)

const sampleCollections = `[
    {
        "type": "group",
        "id": "g1",
        "name": "组",
        "children": [
            {
                "type": "request",
                "data": {"id": "r1", "name": "请求", "method": "GET", "url": "{{baseUrl}}/x"}
            }
        ]
    }
]`

const sampleEnvironments = `[
    {
        "id": "e1",
        "name": "Dev",
        "active": true,
        "variableList": [
            {"enabled": true, "key": "baseUrl", "value": "http://localhost:8080"},
            {"enabled": false, "key": "token", "value": "should-be-ignored"}
        ]
    }
]`

func TestOpenAndActiveVariables(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, collectionsFile), []byte(sampleCollections), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, environmentsFile), []byte(sampleEnvironments), 0o644); err != nil {
		t.Fatal(err)
	}

	ws, err := Open(dir)
	if err != nil {
		t.Fatalf("Open 失败: %v", err)
	}
	if len(ws.Collections) != 1 {
		t.Fatalf("集合数 = %d, 期望 1", len(ws.Collections))
	}
	if req := ws.FirstRequest(); req == nil || req.ID != "r1" {
		t.Fatalf("FirstRequest = %+v, 期望 r1", req)
	}
	if got := ws.FindRequest("r1"); got == nil || got.URL != "{{baseUrl}}/x" {
		t.Fatalf("FindRequest 未命中")
	}

	vars := ws.ActiveVariables()
	if vars["baseUrl"] != "http://localhost:8080" {
		t.Errorf("baseUrl = %q", vars["baseUrl"])
	}
	if _, ok := vars["token"]; ok {
		t.Error("未启用的变量不应进入变量表")
	}
}

func TestOpenMissingCollections(t *testing.T) {
	if _, err := Open(t.TempDir()); err == nil {
		t.Fatal("缺少 collections.json 时应报错")
	}
}

func TestOpenWithoutEnvironments(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, collectionsFile), []byte(sampleCollections), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := Open(dir)
	if err != nil {
		t.Fatalf("environments.json 缺失时应允许打开: %v", err)
	}
	if len(ws.ActiveVariables()) != 0 {
		t.Error("无环境时变量表应为空")
	}
}

func TestSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, collectionsFile), []byte(sampleCollections), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ws.FindRequest("r1").Name = "改名"
	if err := ws.Save(); err != nil {
		t.Fatalf("Save 失败: %v", err)
	}

	again, err := Open(dir)
	if err != nil {
		t.Fatalf("重新打开失败: %v", err)
	}
	if got := again.FindRequest("r1"); got == nil || got.Name != "改名" {
		t.Fatalf("改动未落盘: %+v", got)
	}
	// 不留临时文件
	if _, err := os.Stat(filepath.Join(dir, collectionsFile+".tmp")); !os.IsNotExist(err) {
		t.Error("写盘后不应残留 .tmp 文件")
	}
}

// 与原版 1:1：五个固定列表字段即使为空也要写成 []（不能省略或写成 null），
// KV 的 description 是固定字段不能省略。Java 版会直接遍历这些列表，null 会 NPE。
func TestSaveKeepsJavaFields(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, collectionsFile), []byte(`[]`), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	ws.Collections = []*model.Node{{
		Type: "request",
		Data: &model.Request{
			ID: "r1", Name: "请求", Method: "GET", URL: "https://x",
			Headers: []model.KV{{Enabled: true, Key: "Accept", Value: "*/*"}},
		},
	}}
	ws.Environments = []model.Environment{{ID: "e1", Name: "空变量环境"}}
	if err := ws.Save(); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, collectionsFile))
	if err != nil {
		t.Fatal(err)
	}
	var root []map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	data := root[0]["data"].(map[string]any)
	for _, key := range []string{"paramsList", "pathVariablesList", "headersList", "formDataList", "urlencodedList"} {
		v, ok := data[key]
		if !ok || v == nil {
			t.Errorf("字段 %s 缺失或为 null", key)
			continue
		}
		if _, ok := v.([]any); !ok {
			t.Errorf("字段 %s 不是数组: %T", key, v)
		}
	}
	h := data["headersList"].([]any)[0].(map[string]any)
	if _, ok := h["description"]; !ok {
		t.Error("KV 的 description 固定字段被省略")
	}

	envRaw, err := os.ReadFile(filepath.Join(dir, environmentsFile))
	if err != nil {
		t.Fatal(err)
	}
	var envs []map[string]any
	if err := json.Unmarshal(envRaw, &envs); err != nil {
		t.Fatal(err)
	}
	if v, ok := envs[0]["variableList"]; !ok || v == nil {
		t.Error("环境的 variableList 缺失或为 null")
	}
}
