package workspace

import (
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
