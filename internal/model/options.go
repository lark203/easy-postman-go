package model

// RequestOptions 是单个请求的自定义发送选项。
// Request.RequestOptions 为 nil 时表示跟随全局请求设置；非 nil 时使用这里的覆盖值。
type RequestOptions struct {
	FollowRedirects bool   `json:"followRedirects"`
	VerifyTLS       bool   `json:"verifyTLS"`
	TimeoutSec      int    `json:"timeoutSec,omitempty"`
	Proxy           string `json:"proxy,omitempty"`
}
