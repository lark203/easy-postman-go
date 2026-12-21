package view

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"easy-postman-go/internal/httpx"
	"easy-postman-go/internal/model"
)

// Page 是左侧导航栏的页面。
type Page int

const (
	PageCollections Page = iota
	PageEnvironments
	PageFunctional
	PagePerformance
	PageHistory
	PageWorkspaces
	PageToolkit
)

// pageNav 是导航栏的顺序与文案，和原版一致。
var pageNav = []struct {
	Page  Page
	Label string
	Icon  *ui.SVG
}{
	{PageCollections, "集合", iconGrid},
	{PageEnvironments, "环境", iconGlobe},
	{PageWorkspaces, "工作区", iconFolder},
	{PageFunctional, "功能测试", iconFlask},
	{PagePerformance, "性能测试", iconGauge},
	{PageHistory, "历史", iconClock},
	{PageToolkit, "工具集", iconToolbox},
}

// TestResult 是一条断言结果。
type TestResult struct {
	Name    string
	Passed  bool
	Message string
}

// HistoryEntry 是历史记录的一条。
type HistoryEntry struct {
	Time     time.Time
	Method   string
	URL      string
	Status   int
	Duration time.Duration
	Size     int
}

// OpenTab 是一个打开的请求标签，持有该请求的全部编辑状态。
type OpenTab struct {
	Req *model.Request

	Title  string
	Method string
	URL    string

	Params  []model.KV
	Headers []model.KV
	// FormData 与 Urlencoded 是两种请求体各自的字段行（与原版一致，互不共用）。
	FormData   []model.KV
	Urlencoded []model.KV
	// PathVariables 是 URL 里的 :name 占位变量（原版 pathVariablesList）。
	PathVariables []model.KV
	// Doc 是「文档」页的 Markdown 描述。
	Doc string

	BodyType string // none / raw / form-data / x-www-form-urlencoded
	BodyLang string // json / text
	Body     string

	AuthType  string
	AuthToken string
	AuthUser  string
	AuthPass  string
	// API Key 认证（原版 authApiKey*）：放在 header 或 query
	AuthKeyName  string
	AuthKeyValue string
	AuthKeyPlace string

	Prescript  string
	Postscript string

	// 页签
	Tab       int // 请求区页签：文档/参数/授权/请求头/请求体/脚本/设置
	ScriptTab int
	RespTab   int

	// 请求设置
	Protocol        string
	FollowRedirects bool
	VerifyTLS       bool
	TimeoutSec      string
	Proxy           string
	// reqCustom 为 true 时使用本标签自己的上述请求设置；false（默认）跟随设置中的全局请求设置。
	reqCustom bool
	// CookieJar 控制本请求是否使用持久化 Cookie Jar（默认开启，对应 Java 版 cookieJarEnabled）。
	CookieJar bool
	// Crypto 是请求体加密 / 响应体解密配置，随请求一起保存。
	Crypto model.CryptoConfig

	// 响应
	Sending bool
	// sendCancel 取消当前进行中的请求；发送结束后由 finishSend 清理。
	sendCancel context.CancelFunc
	// sendCtx 是当前请求的上下文；SSE 交互 POST 等附属操作复用它，标签关闭时一并取消。
	sendCtx context.Context
	// Canceled 表示当前/最近一次请求被用户取消（区别于超时与网络失败）。
	Canceled bool
	// sendSeq 每次发送递增，异步交互回调据此丢弃上一次请求的迟到结果。
	sendSeq  uint64
	sendDone chan struct{}
	// wsConn 是当前活动的 WebSocket 连接，供交互输入框持续发送消息；发送结束或取消后清空。
	wsConn *httpx.WSConn
	// streamStarted 是当前流式请求的开始时间，用于交互发送时更新响应耗时。
	streamStarted time.Time
	// streamInput / streamInputMsg 是 SSE / WebSocket 交互输入框的内容与发送状态。
	streamInput    string
	streamInputMsg string
	Resp           *httpx.Result
	RespErr        string
	Tests          []TestResult
	Log            []string
	// RespLang 是响应体的显示语言，WrapBody 控制自动换行。
	RespLang string
	WrapBody bool

	// editingURL / urlFocus 控制地址栏在「变量标签」与「输入框」之间切换。
	editingURL bool
	urlFocus   bool

	// savedJSON 是上次保存时的快照，用来判断标签是否有未保存改动。
	savedJSON string

	// 编辑器状态（保留光标与滚动位置）
	BodyState *editor.State
	DocState  *editor.State
	PreState  *editor.State
	PostState *editor.State
	RespState *editor.State
}

// finishSend 标记请求完成并通知等待方；真实窗口与 headless 测试都只在这里
// 统一收尾，保证测试看到 done 时响应、日志与历史已经完整写入。
func (t *OpenTab) finishSend() {
	if !t.Sending {
		return
	}
	t.Sending = false
	t.wsConn = nil
	t.sendCtx = nil
	if t.sendCancel != nil {
		t.sendCancel()
		t.sendCancel = nil
	}
	if t.sendDone != nil {
		close(t.sendDone)
	}
}

func newTab(r *model.Request) *OpenTab {
	method := r.Method
	if method == "" {
		method = "GET"
	}
	t := &OpenTab{
		Req:           r,
		Title:         r.Name,
		Method:        method,
		URL:           r.URL,
		Doc:           r.Desc,
		Params:        append([]model.KV(nil), r.Params...),
		Headers:       append([]model.KV(nil), r.Headers...),
		FormData:      append([]model.KV(nil), r.FormData...),
		Urlencoded:    append([]model.KV(nil), r.Urlencoded...),
		PathVariables: append([]model.KV(nil), r.PathVariables...),
		BodyType:      r.BodyType,
		BodyLang:      normalizeBodyLang(r.BodyLang),
		Body:          r.Body,
		// 打开时把历史/异常写盘值收敛到 Java 常量：早期界面写过「无」这类
		// 本地化文案，原版会当成 Inherit，语义是错的。
		AuthType:        model.NormalizeAuthType(r.AuthType),
		AuthToken:       r.AuthToken,
		AuthUser:        r.AuthUser,
		AuthPass:        r.AuthPass,
		AuthKeyName:     r.AuthKeyName,
		AuthKeyValue:    r.AuthKeyValue,
		AuthKeyPlace:    model.NormalizePlacement(r.AuthKeyPlace),
		Prescript:       r.Prescript,
		Postscript:      r.Postscript,
		Protocol:        protocolOf(r.Protocol),
		FollowRedirects: true,
		VerifyTLS:       true,
		TimeoutSec:      "30",
		CookieJar:       true,
		Crypto:          cryptoValue(r.Crypto),
		RespTab:         0,
		RespLang:        "JSON",
	}
	t.applyRequestOptions(r)
	// Java 版 cookieJarEnabled 缺省视为开启；显式 false 才关闭。
	if r.CookieJarEnabled != nil {
		t.CookieJar = *r.CookieJarEnabled
	}
	if t.Title == "" {
		t.Title = "未命名请求"
	}
	if t.BodyType == "" {
		if t.Body != "" {
			t.BodyType = "raw"
		} else {
			t.BodyType = "none"
		}
	}
	t.markSaved()
	return t
}

// refreshRequestFields 用集合树里的最新请求刷新已打开标签，同时保留响应、页签位置
// 等界面状态；请求级发送选项也按最新模型同步。用于 Git 同步后免重启刷新数据。
func (t *OpenTab) refreshRequestFields(r *model.Request) {
	if t == nil || r == nil {
		return
	}
	fresh := newTab(r)
	t.Req = r
	t.Title = fresh.Title
	t.Method = fresh.Method
	t.URL = fresh.URL
	t.Params = fresh.Params
	t.Headers = fresh.Headers
	t.FormData = fresh.FormData
	t.Urlencoded = fresh.Urlencoded
	t.PathVariables = fresh.PathVariables
	t.Doc = fresh.Doc
	t.BodyType = fresh.BodyType
	t.BodyLang = fresh.BodyLang
	t.Body = fresh.Body
	t.AuthType = fresh.AuthType
	t.AuthToken = fresh.AuthToken
	t.AuthUser = fresh.AuthUser
	t.AuthPass = fresh.AuthPass
	t.AuthKeyName = fresh.AuthKeyName
	t.AuthKeyValue = fresh.AuthKeyValue
	t.AuthKeyPlace = fresh.AuthKeyPlace
	t.Prescript = fresh.Prescript
	t.Postscript = fresh.Postscript
	t.Protocol = fresh.Protocol
	t.CookieJar = fresh.CookieJar
	t.Crypto = fresh.Crypto
	t.applyRequestOptions(r)
	t.savedJSON = fresh.savedJSON
	// 请求内容变了，丢弃旧的编辑器缓冲区，让界面显示最新文本。
	t.BodyState = nil
	t.DocState = nil
	t.PreState = nil
	t.PostState = nil
}

// cryptoValue 把请求里的加解密配置收敛为界面可用值，并补齐默认算法和编码。
func cryptoValue(p *model.CryptoConfig) model.CryptoConfig {
	if p == nil {
		return model.CryptoConfig{}.NormalizeCrypto()
	}
	return p.NormalizeCrypto()
}

// cryptoValuePtr 只在用户启用了加密 / 解密或填写了密钥参数时写回请求模型，
// 避免给所有普通请求都写出一个空的 crypto 字段。
func cryptoValuePtr(c model.CryptoConfig) *model.CryptoConfig {
	cfg := c.NormalizeCrypto()
	if !cfg.EncryptRequest && !cfg.DecryptResponse &&
		strings.TrimSpace(cfg.Key) == "" && strings.TrimSpace(cfg.IV) == "" &&
		cfg.Mode == model.CryptoModeAESCBC && cfg.Encoding == model.CryptoEncodingBase64 {
		return nil
	}
	return &cfg
}

// applyRequestOptions 把请求模型里的自定义发送选项同步到标签。
// RequestOptions 为空表示跟随全局请求设置。
func (t *OpenTab) applyRequestOptions(r *model.Request) {
	if t == nil {
		return
	}
	t.reqCustom = false
	t.FollowRedirects = true
	t.VerifyTLS = true
	t.TimeoutSec = "30"
	t.Proxy = ""
	if r == nil || r.RequestOptions == nil {
		return
	}
	opts := r.RequestOptions
	t.reqCustom = true
	t.FollowRedirects = opts.FollowRedirects
	t.VerifyTLS = opts.VerifyTLS
	t.Proxy = strings.TrimSpace(opts.Proxy)
	if opts.TimeoutSec > 0 {
		t.TimeoutSec = itoa(opts.TimeoutSec)
	}
}

// requestOptions 返回写回请求模型的自定义发送选项；跟随全局时返回 nil。
func (t *OpenTab) requestOptions() *model.RequestOptions {
	if t == nil || !t.reqCustom {
		return nil
	}
	return &model.RequestOptions{
		FollowRedirects: t.FollowRedirects,
		VerifyTLS:       t.VerifyTLS,
		TimeoutSec:      timeoutSecValue(t.TimeoutSec),
		Proxy:           strings.TrimSpace(t.Proxy),
	}
}

// protocolOf 收敛协议名；旧数据没有 protocol 字段时默认 HTTP。
func protocolOf(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "sse":
		return "SSE"
	case "websocket", "ws", "wss":
		return "WebSocket"
	default:
		return "HTTP"
	}
}

// normalizeBodyLang 把请求体语言收敛到界面选项（JSON / Text / XML / HTML）。
// 旧数据没有 bodyLang 字段时回退 JSON，避免下拉框值与选项对不上。
func normalizeBodyLang(lang string) string {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "text":
		return "Text"
	case "xml":
		return "XML"
	case "html":
		return "HTML"
	default:
		return "JSON"
	}
}

// snapshotOf 把请求序列化成可比对的字符串。
func snapshotOf(r *model.Request) string {
	buf, err := json.Marshal(r)
	if err != nil {
		return ""
	}
	return string(buf)
}

// isDirty 判断标签相对上次保存是否有改动。
func (t *OpenTab) isDirty() bool { return snapshotOf(t.modelRequest()) != t.savedJSON }

// Dirty 供界面与测试使用。
func (t *OpenTab) Dirty() bool { return t.isDirty() }

// markSaved 记下当前内容为「已保存」。
func (t *OpenTab) markSaved() { t.savedJSON = snapshotOf(t.modelRequest()) }

// model 把编辑状态收回领域模型，用于保存到工作区。
func (t *OpenTab) modelRequest() *model.Request {
	jar := t.CookieJar
	// 协议与协议相关的原始字段必须原样回写：否则保存 SSE / WebSocket 请求后
	// 会被重置为默认 HTTP，标签页恢复也会丢失协议选择。
	return &model.Request{
		ID:             t.Req.ID,
		Name:           t.Title,
		Desc:           t.docText(),
		Method:         t.Method,
		URL:            t.URL,
		Protocol:       t.Protocol,
		HTTPVer:        t.Req.HTTPVer,
		ProxyPolicy:    t.Req.ProxyPolicy,
		RequestOptions: t.requestOptions(),
		Crypto:         cryptoValuePtr(t.Crypto),
		Headers:        append([]model.KV(nil), t.Headers...),
		Params:         append([]model.KV(nil), t.Params...),
		PathVariables:  append([]model.KV(nil), t.PathVariables...),
		FormData:       append([]model.KV(nil), t.FormData...),
		Urlencoded:     append([]model.KV(nil), t.Urlencoded...),
		BodyType:       t.BodyType,
		BodyLang:       t.BodyLang,
		Body:           t.bodyText(),
		AuthType:       t.AuthType,
		AuthToken:      t.AuthToken,
		AuthUser:       t.AuthUser,
		AuthPass:       t.AuthPass,
		AuthKeyName:    t.AuthKeyName,
		AuthKeyValue:   t.AuthKeyValue,
		AuthKeyPlace:   t.AuthKeyPlace,
		Prescript:      t.preScriptText(),
		Postscript:     t.postScriptText(),
		// 编辑保存时不要把原版附带的响应快照丢掉；Cookie 开关按当前编辑值写回。
		Response:         t.Req.Response,
		CookieJarEnabled: &jar,
	}
}

// docText 返回「文档」页的文本：优先取编辑器缓冲区。
func (t *OpenTab) docText() string {
	if t.DocState != nil && t.DocState.Buffer != nil {
		return t.DocState.Buffer.String()
	}
	return t.Doc
}

// bodyText 优先取编辑器缓冲区：用户可能还没触发保存就发请求。
func (t *OpenTab) bodyText() string {
	if t.BodyState != nil && t.BodyState.Buffer != nil {
		return t.BodyState.Buffer.String()
	}
	return t.Body
}

func (t *OpenTab) preScriptText() string {
	if t.PreState != nil && t.PreState.Buffer != nil {
		return t.PreState.Buffer.String()
	}
	return t.Prescript
}

// PostScript 返回后置脚本文本（供测试与面板使用）。
func (t *OpenTab) PostScript() string { return t.postScriptText() }

func (t *OpenTab) postScriptText() string {
	if t.PostState != nil && t.PostState.Buffer != nil {
		return t.PostState.Buffer.String()
	}
	return t.Postscript
}

// writeBack 把编辑器里的改动写回工作区的请求节点。
func (t *OpenTab) writeBack() {
	if t.Req == nil {
		return
	}
	m := t.modelRequest()
	*t.Req = *m
}

// invalidateResponseEditor 丢弃旧响应编辑器，让下一次绘制重建（语法高亮随内容走）。
func (t *OpenTab) invalidateResponseEditor() { t.RespState = nil }
