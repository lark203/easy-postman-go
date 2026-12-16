// Package script 实现 Postman 常用子集的脚本运行时。
//
// 支持：pm.environment / pm.variables / pm.globals 的 get / set / unset，
// pm.response（code / status / text / json）与 pm.response.to.have.status，
// pm.crypto（AES-CBC / AES-ECB / AES-GCM 加解密），
// pm.test、pm.expect（equal / eql / above / below / include / true）、console.log。
//
// 不支持（明确报错或忽略）：async / await、ES Module、require、Chai 的全量断言链、
// pm.sendRequest。这是与 Java 版 GraalJS（ES2023 全量）的已知差距。
package script

import (
	"fmt"
	"strings"
	"time"

	"github.com/dop251/goja"

	"easy-postman-go/internal/cryptox"
	"easy-postman-go/internal/model"
)

// Goja 是纯 Go 的脚本引擎。
type Goja struct {
	Timeout time.Duration // 单次脚本执行上限，0 用默认 3 秒
}

// prelude 定义 pm / console 的 JavaScript 侧行为；宿主能力由 Go 注入。
const prelude = `
var __mk = function (v) {
  var fail = function (msg) { throw new Error(msg); };
  var show = function (x) { try { return JSON.stringify(x); } catch (e) { return String(x); } };
  var api = {
    equal: function (x) { if (v != x) fail("expected " + show(v) + " to equal " + show(x)); },
    eql:   function (x) { if (show(v) !== show(x)) fail("expected " + show(v) + " to eql " + show(x)); },
    above: function (x) { if (!(v > x)) fail("expected " + show(v) + " to be above " + show(x)); },
    below: function (x) { if (!(v < x)) fail("expected " + show(v) + " to be below " + show(x)); },
    include: function (x) { if (String(v).indexOf(x) < 0) fail("expected " + show(v) + " to include " + show(x)); },
    true:  function () { if (v !== true) fail("expected " + show(v) + " to be true"); }
  };
  api.be = api;
  api.is = api;
  api.and = { to: api, be: api };
  return { to: api, be: api, is: api };
};

var pm = {
  environment: {
    get: function (k) { return __get(k); },
    set: function (k, v) { __set(k, String(v)); },
    unset: function (k) { __set(k, ""); }
  },
  variables: { get: function (k) { return __get(k); }, set: function (k, v) { __set(k, String(v)); } },
  globals:   { get: function (k) { return __get(k); }, set: function (k, v) { __set(k, String(v)); } },
  expect: function (v) { return __mk(v); },
  test: function (name, fn) { __test(String(name), fn); },
  crypto: {
    encrypt: function (text, key, iv, mode, encoding) {
      return __cryptoCall(true, mode || 'AES-CBC', text, key, iv, encoding);
    },
    decrypt: function (text, key, iv, mode, encoding) {
      return __cryptoCall(false, mode || 'AES-CBC', text, key, iv, encoding);
    },
    aesCbcEncrypt: function (text, key, iv, encoding) {
      return __cryptoCall(true, 'AES-CBC', text, key, iv, encoding);
    },
    aesCbcDecrypt: function (text, key, iv, encoding) {
      return __cryptoCall(false, 'AES-CBC', text, key, iv, encoding);
    },
    aesEcbEncrypt: function (text, key, encoding) {
      return __cryptoCall(true, 'AES-ECB', text, key, '', encoding);
    },
    aesEcbDecrypt: function (text, key, encoding) {
      return __cryptoCall(false, 'AES-ECB', text, key, '', encoding);
    },
    aesGcmEncrypt: function (text, key, iv, encoding) {
      return __cryptoCall(true, 'AES-GCM', text, key, iv, encoding);
    },
    aesGcmDecrypt: function (text, key, iv, encoding) {
      return __cryptoCall(false, 'AES-GCM', text, key, iv, encoding);
    }
  }
};

var __cryptoCall = function (encrypt, mode, text, key, iv, encoding) {
  var fn = encrypt ? __cryptoEncrypt : __cryptoDecrypt;
  return fn(String(mode), String(encoding || 'Base64'), String(text), String(key || ''), String(iv || ''));
};

var console = {
  log: function () { __log(Array.prototype.slice.call(arguments).join(" ")); },
  warn: function () { __log(Array.prototype.slice.call(arguments).join(" ")); },
  error: function () { __log(Array.prototype.slice.call(arguments).join(" ")); }
};
`

// responsePrelude 只在后置脚本里存在 pm.response。
const responsePrelude = `
pm.response = {
  code: __status,
  status: __statusText,
  text: function () { return __body; },
  json: function () { return JSON.parse(__body); },
  to: { have: { status: function (c) { if (__status !== c) { throw new Error("expected status " + c + ", got " + __status); } } } }
};
`

// Run 执行一段脚本。
func (g Goja) Run(phase Phase, source string, ctx *Context) ([]Assertion, error) {
	if strings.TrimSpace(source) == "" {
		return nil, nil
	}
	if ctx == nil {
		ctx = &Context{Vars: map[string]string{}}
	}
	if ctx.Vars == nil {
		ctx.Vars = map[string]string{}
	}

	vm := goja.New()
	var assertions []Assertion

	_ = vm.Set("__get", func(k string) string { return ctx.Vars[k] })
	_ = vm.Set("__set", func(k, v string) { ctx.Vars[k] = v })
	_ = vm.Set("__log", func(msg string) { ctx.Logs = append(ctx.Logs, msg) })
	_ = vm.Set("__test", func(name string, fn goja.Callable) {
		if fn == nil {
			assertions = append(assertions, Assertion{Name: name, Passed: false, Message: "断言缺少函数体"})
			return
		}
		_, err := fn(goja.Undefined())
		if err != nil {
			assertions = append(assertions, Assertion{Name: name, Passed: false, Message: err.Error()})
			return
		}
		assertions = append(assertions, Assertion{Name: name, Passed: true})
	})
	_ = vm.Set("__cryptoEncrypt", func(mode, encoding, text, key, iv string) (string, error) {
		out, err := cryptox.Encrypt([]byte(text), key, iv, model.CryptoConfig{Mode: mode, Encoding: encoding})
		return string(out), err
	})
	_ = vm.Set("__cryptoDecrypt", func(mode, encoding, text, key, iv string) (string, error) {
		out, err := cryptox.Decrypt([]byte(text), key, iv, model.CryptoConfig{Mode: mode, Encoding: encoding})
		return string(out), err
	})

	status, statusText, body := 0, "", ""
	if ctx.Response != nil {
		status = ctx.Response.Status
		statusText = fmt.Sprintf("%d", ctx.Response.Status)
		body = ctx.Response.Body
	}
	_ = vm.Set("__status", status)
	_ = vm.Set("__statusText", statusText)
	_ = vm.Set("__body", body)

	timeout := g.Timeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	timer := time.AfterFunc(timeout, func() { vm.Interrupt("脚本执行超时") })
	defer timer.Stop()

	program := prelude
	if ctx.Response != nil {
		program += responsePrelude
	}
	if _, err := vm.RunString(program + "\n" + source); err != nil {
		// 超时同样以错误返回，调用方统一展示。
		return assertions, fmt.Errorf("脚本执行失败: %w", err)
	}
	return assertions, nil
}
