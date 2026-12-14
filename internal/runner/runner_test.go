package runner

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
	"easy-postman-go/internal/storefile"
	"easy-postman-go/internal/workspace"
)

// 构造带父集合的工作区：全局/环境/集合三层同名变量，父集合带 headers 与脚本。
func fixture(t *testing.T) (*workspace.Workspace, *model.Request, *model.Node) {
	t.Helper()
	dir := t.TempDir()
	globalsJSON := `[{"enabled":true,"key":"shared","value":"global"},` +
		`{"enabled":true,"key":"gOnly","value":"G"},` +
		`{"enabled":false,"key":"off","value":"no"}]`
	globalsPath := storefile.Path(dir, "globals.json")
	if err := os.MkdirAll(filepath.Dir(globalsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(globalsPath, []byte(globalsJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	req := &model.Request{ID: "r1", Name: "子请求", Method: "GET",
		URL: "https://x/{{suffix}}", AuthType: model.AuthTypeInherit,
		Headers: []model.KV{{Enabled: true, Key: "X-Req", Value: "req"}}}
	root := &model.Node{
		Type: "group", ID: "g1", Name: "父集合",
		AuthType: model.AuthTypeBearer, AuthToken: "parent-token",
		Headers:   []model.KV{{Enabled: true, Key: "X-Group", Value: "group"}},
		Prescript: `console.log('GROUP_PRE'); pm.variables.set('suffix','pre');`,
		Postscript: `console.log('GROUP_POST'); pm.test('group assert', function () { ` +
			`pm.expect(pm.response.code).to.equal(200); });`,
		Variables: []model.KV{
			{Enabled: true, Key: "shared", Value: "collection"},
			{Enabled: true, Key: "cOnly", Value: "C"},
		},
		Children: []*model.Node{{Type: "request", Name: "子请求", Data: req}},
	}
	ws := &workspace.Workspace{
		Dir:         dir,
		Collections: []*model.Node{root},
		Environments: []model.Environment{{
			ID: "e1", Name: "测试环境", Active: true,
			Variables: []model.KV{
				{Enabled: true, Key: "shared", Value: "environment"},
				{Enabled: true, Key: "eOnly", Value: "E"},
			},
		}},
	}
	return ws, req, root
}

func TestScopePriority(t *testing.T) {
	ws, req, _ := fixture(t)
	scope, logs := Scope(ws, req.ID)
	if scope["shared"] != "collection" {
		t.Errorf("同名变量应取集合值，实际 %q", scope["shared"])
	}
	if scope["gOnly"] != "G" || scope["eOnly"] != "E" || scope["cOnly"] != "C" {
		t.Errorf("三层变量应全部可见: %v", scope)
	}
	if _, ok := scope["off"]; ok {
		t.Error("禁用的全局变量不应参与替换")
	}
	if len(logs) != 0 {
		t.Errorf("正常加载不应有警告: %v", logs)
	}

	// 不在树里的请求：只有全局+环境，没有集合变量。
	orphan, _ := Scope(ws, "unknown")
	if orphan["shared"] != "environment" || orphan["cOnly"] != "" {
		t.Errorf("孤儿请求作用域不对: %v", orphan)
	}
}

func TestScopeCorruptGlobals(t *testing.T) {
	ws, req, _ := fixture(t)
	brokenPath := storefile.Path(ws.Dir, "globals.json")
	if err := os.MkdirAll(filepath.Dir(brokenPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(brokenPath, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	scope, logs := Scope(ws, req.ID)
	if scope["shared"] != "collection" {
		t.Errorf("globals 损坏不应影响其它层: %v", scope)
	}
	if len(logs) == 0 || !strings.Contains(strings.Join(logs, "\n"), "损坏") {
		t.Errorf("损坏应给出警告: %v", logs)
	}
	if _, err := os.Stat(brokenPath + ".corrupt"); err != nil {
		t.Error("损坏文件应另存 .corrupt")
	}
}

func TestPrepareAppliesInheritanceAndPreScript(t *testing.T) {
	ws, req, _ := fixture(t)
	prepared, scope, logs := Prepare(ws, req)
	if prepared.AuthType != model.AuthTypeBearer || prepared.AuthToken != "parent-token" {
		t.Errorf("应继承父集合 Bearer: %+v", prepared)
	}
	if len(prepared.Headers) != 2 {
		t.Errorf("应合并 group headers + 请求头，实际 %+v", prepared.Headers)
	}
	if !strings.Contains(prepared.Prescript, "GROUP_PRE") {
		t.Errorf("合并后的前置脚本应含父集合脚本: %q", prepared.Prescript)
	}
	if scope["suffix"] != "pre" {
		t.Errorf("前置脚本应写入变量: %v", scope)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "console: GROUP_PRE") {
		t.Errorf("前置脚本日志缺失: %v", logs)
	}
	// 编辑态 / 工作区对象不被改写。
	if req.AuthType != model.AuthTypeInherit || len(req.Headers) != 1 || req.Prescript != "" {
		t.Errorf("原请求被改写: %+v", req)
	}

	// 后置脚本断言（父集合脚本 + 请求级脚本顺序）。
	req.Postscript = `console.log('REQ_POST'); pm.test('req assert', function () { pm.expect(pm.response.code).to.equal(200); });`
	prepared2, _, _ := Prepare(ws, req)
	assertions, postLogs := Finish(prepared2, scope, &httpx.Result{
		Status: 200, Headers: http.Header{}, Body: []byte(`{"ok":true}`),
	})
	if len(assertions) != 2 || !assertions[0].Passed || !assertions[1].Passed {
		t.Fatalf("应收集 2 条通过的断言: %+v", assertions)
	}
	if assertions[0].Name != "req assert" || assertions[1].Name != "group assert" {
		t.Errorf("断言顺序应为请求级→父级: %+v", assertions)
	}
	joined := strings.Join(postLogs, "\n")
	if strings.Index(joined, "REQ_POST") > strings.Index(joined, "GROUP_POST") {
		t.Errorf("后置脚本执行顺序不对: %s", joined)
	}
}

func TestPrepareOrphanAndNilWorkspace(t *testing.T) {
	ws, _, _ := fixture(t)
	orphan := &model.Request{ID: "orphan", AuthType: model.AuthTypeInherit, Method: "GET", URL: "https://x"}
	prepared, _, logs := Prepare(ws, orphan)
	if prepared.AuthType != model.AuthTypeNone {
		t.Errorf("孤儿请求的 Inherit 应收敛为 No Auth: %q", prepared.AuthType)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "未找到父级集合") {
		t.Errorf("孤儿请求应给出提示: %v", logs)
	}

	// CLI -send 场景：没有工作区对象时也不应 panic。
	raw := &model.Request{Method: "GET", URL: "https://x"}
	prepared2, scope2, _ := Prepare(nil, raw)
	if prepared2 == nil || prepared2.URL != "https://x" || len(scope2) != 0 {
		t.Errorf("nil workspace 场景异常: %+v %v", prepared2, scope2)
	}
	if prepared3, _, _ := Prepare(ws, nil); prepared3 != nil {
		t.Error("nil 请求应返回 nil 副本")
	}
}
