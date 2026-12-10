package workspace

import (
	"strings"
	"testing"

	"easy-postman-go/internal/model"
)

// 根集合(Bearer) → 文件夹(Inherit) → 请求(Inherit)，并保留 id 与变量。
func inheritFixture() (*Workspace, *model.Request, *model.Node, *model.Node) {
	req := &model.Request{ID: "r-inherit", Name: "r1", Method: "GET", URL: "https://x"}
	folder := &model.Node{
		Type: "group", ID: "g-folder", Name: "文件夹", AuthType: model.AuthTypeInherit,
		Variables: []model.KV{{Enabled: true, Key: "tenant", Value: "inner"}},
	}
	root := &model.Node{
		Type: "group", ID: "g-root", Name: "根集合",
		AuthType: model.AuthTypeBearer, AuthToken: "parent-token",
		Variables: []model.KV{
			{Enabled: true, Key: "tenant", Value: "outer"},
			{Enabled: true, Key: "region", Value: "cn"},
			{Enabled: false, Key: "disabled", Value: "no"},
		},
		Children: []*model.Node{folder},
	}
	folder.Children = []*model.Node{{Type: "request", ID: "n-req", Name: "r1", Data: req}}
	return &Workspace{Collections: []*model.Node{root}}, req, folder, root
}

func TestParentChainOrder(t *testing.T) {
	ws, req, _, _ := inheritFixture()
	chain, found := ws.ParentChain(req.ID)
	if !found || len(chain) != 2 {
		t.Fatalf("父链 = %v (found=%v), 期望 2 个祖先", chain, found)
	}
	if chain[0].Name != "根集合" || chain[1].Name != "文件夹" {
		t.Errorf("父链顺序应为外层→内层, 实际 %s → %s", chain[0].Name, chain[1].Name)
	}
	if _, found := ws.ParentChain("nope"); found {
		t.Error("不存在的请求 ID 不应找到父链")
	}
	if _, found := ws.ParentChain(""); found {
		t.Error("空 ID 不应找到父链")
	}
}

func TestResolveInheritedAuth(t *testing.T) {
	t.Run("外层 Bearer", func(t *testing.T) {
		ws, req, _, _ := inheritFixture()
		cfg, found := ws.ResolveInheritedAuth(req.ID)
		if !found || cfg == nil {
			t.Fatalf("应解析到 Bearer: cfg=%+v found=%v", cfg, found)
		}
		if cfg.Type != model.AuthTypeBearer || cfg.Token != "parent-token" {
			t.Errorf("继承值不对: %+v", cfg)
		}
	})

	t.Run("内层覆盖外层", func(t *testing.T) {
		ws, req, folder, _ := inheritFixture()
		folder.AuthType = model.AuthTypeAPIKey
		folder.AuthKeyName, folder.AuthKeyValue = "X-Api", "inner-key"
		folder.AuthKeyPlace = model.AuthPlaceQuery
		cfg, found := ws.ResolveInheritedAuth(req.ID)
		if !found || cfg == nil || cfg.Type != model.AuthTypeAPIKey || cfg.KeyValue != "inner-key" {
			t.Errorf("应取内层 API Key: %+v", cfg)
		}
	})

	t.Run("No Auth 短路", func(t *testing.T) {
		ws, req, folder, _ := inheritFixture()
		folder.AuthType = model.AuthTypeNone
		cfg, found := ws.ResolveInheritedAuth(req.ID)
		if !found || cfg == nil || cfg.Type != model.AuthTypeNone || cfg.Token != "" {
			t.Errorf("父级显式 No Auth 应短路且不再往外找 Bearer: %+v", cfg)
		}
	})

	t.Run("父级全未配置", func(t *testing.T) {
		ws, req, _, root := inheritFixture()
		root.AuthType = model.AuthTypeInherit
		cfg, found := ws.ResolveInheritedAuth(req.ID)
		if !found || cfg != nil {
			t.Errorf("父链全 Inherit 时应返回 nil 且 found=true: cfg=%+v found=%v", cfg, found)
		}
	})

	t.Run("请求不在树里", func(t *testing.T) {
		ws, _, _, _ := inheritFixture()
		if _, found := ws.ResolveInheritedAuth("unknown"); found {
			t.Error("不在树里的请求应返回 found=false")
		}
	})
}

func TestAuthConfigApplyTo(t *testing.T) {
	cfg := &AuthConfig{Type: model.AuthTypeDigest, User: "u", Pass: "p"}
	r := &model.Request{ID: "x", Method: "GET", URL: "https://x", Headers: []model.KV{{Key: "A", Value: "1"}}}
	cfg.ApplyTo(r)
	if r.AuthType != model.AuthTypeDigest || r.AuthUser != "u" || r.AuthPass != "p" {
		t.Errorf("认证字段未写入: %+v", r)
	}
	if r.ID != "x" || r.URL != "https://x" || len(r.Headers) != 1 {
		t.Error("ApplyTo 不应改动非认证字段")
	}
}

func TestCollectionVariablesInnerWins(t *testing.T) {
	ws, req, folder, _ := inheritFixture()
	folder.Variables = append(folder.Variables, model.KV{Enabled: true, Key: "region", Value: "inner-region"})
	got := ws.CollectionVariables(req.ID)
	if got["tenant"] != "inner" || got["region"] != "inner-region" || got["disabled"] != "" {
		t.Errorf("集合变量应内层覆盖外层且跳过 disabled: %v", got)
	}
	if len(ws.CollectionVariables("unknown")) != 0 {
		t.Error("不存在的请求不应返回集合变量")
	}
}

// assertOrder 断言各片段在合并串里按给定顺序出现。
func assertOrder(t *testing.T, s string, parts ...string) {
	t.Helper()
	prev := -1
	for _, p := range parts {
		i := strings.Index(s, p)
		if i < 0 {
			t.Fatalf("缺少片段 %q，实际内容：\n%s", p, s)
		}
		if i <= prev {
			t.Fatalf("片段顺序不对（%q 应在前一个之后），实际内容：\n%s", p, s)
		}
		prev = i
	}
}

func TestMergeHeaders(t *testing.T) {
	group := []model.KV{
		{Enabled: true, Key: "X-Common", Value: "outer"},
		{Enabled: true, Key: "X-Group", Value: "g"},
	}
	request := []model.KV{
		{Enabled: true, Key: "x-common", Value: "inner"}, // 大小写不同，应覆盖同名
		{Enabled: true, Key: "X-Req", Value: "r"},
		{Enabled: true, Key: "  ", Value: "skip"}, // 空 key 跳过
		{Enabled: false, Key: "X-Off", Value: "off"},
	}
	got := MergeHeaders(group, request)
	if len(got) != 4 {
		t.Fatalf("合并后应有 4 行（跳过空 key、保留禁用行），实际 %d: %+v", len(got), got)
	}
	// LinkedHashMap 语义：首位置保留，但整行被请求级替换（key 也变成小写写法）。
	if got[0].Key != "x-common" || got[0].Value != "inner" {
		t.Errorf("请求级同名应覆盖 group 值: %+v", got[0])
	}
	if got[1].Key != "X-Group" || got[1].Value != "g" {
		t.Errorf("group 独有头应保留: %+v", got[1])
	}
	if got[2].Key != "X-Req" || got[2].Value != "r" {
		t.Errorf("请求独有头应保留: %+v", got[2])
	}
	if got[3].Key != "X-Off" || got[3].Enabled {
		t.Errorf("禁用行应保留占位（发送时由 httpx 过滤），got[3]=%+v", got[3])
	}

	// Java 版：无 group headers 时原样返回、不去重。
	dup := []model.KV{{Key: "A", Value: "1"}, {Key: "A", Value: "2"}}
	if only := MergeHeaders(nil, dup); len(only) != 2 || only[0].Value != "1" || only[1].Value != "2" {
		t.Errorf("无 group 头时应原样返回: %+v", only)
	}
	if empty := MergeHeaders(nil, nil); len(empty) != 0 {
		t.Errorf("两边都空应返回 nil: %+v", empty)
	}
}

func TestMergeScripts(t *testing.T) {
	if got := MergeScripts(nil); got != "" {
		t.Errorf("空段应返回空串: %q", got)
	}
	if got := MergeScripts([]ScriptPart{{Source: "x", Content: "  "}, {Source: "y", Content: "single"}}); got != "single" {
		t.Errorf("单段应直接返回原文、不加注释: %q", got)
	}
	want := "// === A ===\n\na\n\n// === B ===\n\nb"
	if got := MergeScripts([]ScriptPart{{Source: "A", Content: "a"}, {Source: "B", Content: "b"}}); got != want {
		t.Errorf("多段拼接格式不对:\n got=%q\nwant=%q", got, want)
	}
}

func TestResolveScriptsOrder(t *testing.T) {
	ws, req, folder, root := inheritFixture()
	root.Prescript, root.Postscript = "ROOT_PRE", "ROOT_POST"
	folder.Prescript, folder.Postscript = "FOLDER_PRE", "FOLDER_POST"
	req.Prescript, req.Postscript = "REQ_PRE", "REQ_POST"
	chain, found := ws.ParentChain(req.ID)
	if !found {
		t.Fatal("应找到父链")
	}
	pre, post := ws.ResolveScripts(chain, req.Prescript, req.Postscript)
	assertOrder(t, pre, "ROOT_PRE", "FOLDER_PRE", "REQ_PRE")
	assertOrder(t, post, "REQ_POST", "FOLDER_POST", "ROOT_POST")
	if !strings.Contains(pre, "// === 根集合 PreScript ===") || !strings.Contains(post, "// === 文件夹 PostScript ===") {
		t.Errorf("多段脚本应带来源注释:\npre=%s\npost=%s", pre, post)
	}
}

func TestApplyInheritance(t *testing.T) {
	ws, req, folder, root := inheritFixture()
	root.Headers = []model.KV{{Enabled: true, Key: "X-Root", Value: "r"}}
	root.Prescript, root.Postscript = "ROOT_PRE", "ROOT_POST"
	folder.Headers = []model.KV{{Enabled: true, Key: "X-Folder", Value: "f"}}
	req.AuthType = model.AuthTypeInherit
	req.Headers = []model.KV{{Enabled: true, Key: "X-Req", Value: "q"}}
	req.Prescript, req.Postscript = "REQ_PRE", "REQ_POST"

	cp, info := ws.ApplyInheritance(req.ID, req)
	if !info.ChainFound || !info.AuthConfigured {
		t.Fatalf("继承信息不对: %+v", info)
	}
	if cp.AuthType != model.AuthTypeBearer || cp.AuthToken != "parent-token" {
		t.Errorf("应继承根集合 Bearer: %+v", cp)
	}
	if len(cp.Headers) != 3 {
		t.Errorf("应合并两层 group headers + 请求头，实际 %d: %+v", len(cp.Headers), cp.Headers)
	}
	assertOrder(t, cp.Prescript, "ROOT_PRE", "REQ_PRE")
	assertOrder(t, cp.Postscript, "REQ_POST", "ROOT_POST")

	// 副本语义：原对象（编辑态）绝不能被改写。
	if req.AuthType != model.AuthTypeInherit || req.AuthToken != "" {
		t.Error("编辑态 authType 不能被固化为父级认证")
	}
	if len(req.Headers) != 1 || req.Prescript != "REQ_PRE" || req.Postscript != "REQ_POST" {
		t.Error("编辑态 headers / 脚本不能被注入父链内容")
	}
	cp.Headers[0].Value = "changed"
	if req.Headers[0].Value != "q" {
		t.Error("副本与编辑态不应共享 headers 底层数组")
	}

	// 显式认证不被父链覆盖。
	explicit := &model.Request{ID: req.ID, AuthType: model.AuthTypeAPIKey, AuthKeyName: "K", AuthKeyValue: "V"}
	if cp2, _ := ws.ApplyInheritance(req.ID, explicit); cp2.AuthType != model.AuthTypeAPIKey {
		t.Errorf("显式认证应保留: %+v", cp2)
	}

	// 不在树里的临时请求：按无认证、不注入父链内容。
	orphan := &model.Request{ID: "orphan", AuthType: model.AuthTypeInherit,
		Headers: []model.KV{{Key: "A", Value: "1"}}, Prescript: "ONLY"}
	cp3, info3 := ws.ApplyInheritance("orphan", orphan)
	if info3.ChainFound || info3.AuthConfigured {
		t.Errorf("孤儿请求不应有父链: %+v", info3)
	}
	if cp3.AuthType != model.AuthTypeNone || len(cp3.Headers) != 1 || cp3.Prescript != "ONLY" {
		t.Errorf("孤儿请求只应把 Inherit 收敛成 No Auth: %+v", cp3)
	}
	if orphan.AuthType != model.AuthTypeInherit {
		t.Error("孤儿请求的编辑态也不应被改写")
	}
}
