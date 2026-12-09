package script

import (
	"strings"
	"testing"
	"time"
)

func vars(m map[string]string) *Context { return &Context{Vars: m} }

func TestPostScriptAssertions(t *testing.T) {
	ctx := &Context{
		Vars:     map[string]string{},
		Response: &Response{Status: 200, Body: `{"name":"laker","count":3}`},
	}
	src := `
var body = pm.response.json();
pm.test('status is 200', function () { pm.response.to.have.status(200); });
pm.test('name matches', function () { pm.expect(body.name).to.equal('laker'); });
pm.test('count above 1', function () { pm.expect(body.count).to.be.above(1); });
pm.test('deliberately fails', function () { pm.expect(1).to.equal(2); });
`
	res, err := Goja{}.Run(PhaseTests, src, ctx)
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if len(res) != 4 {
		t.Fatalf("断言数 = %d, 期望 4", len(res))
	}
	want := []bool{true, true, true, false}
	for i, a := range res {
		if a.Passed != want[i] {
			t.Errorf("第 %d 条断言 %q: passed=%v, 期望 %v (%s)", i, a.Name, a.Passed, want[i], a.Message)
		}
	}
}

func TestPreRequestVariables(t *testing.T) {
	ctx := vars(map[string]string{"baseUrl": "http://a"})
	src := `
pm.environment.set('token', 'abc');
pm.variables.set('id', '42');
console.log('base', pm.environment.get('baseUrl'));
`
	if _, err := (Goja{}).Run(PhasePreRequest, src, ctx); err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if ctx.Vars["token"] != "abc" || ctx.Vars["id"] != "42" {
		t.Errorf("变量未写入: %v", ctx.Vars)
	}
	if len(ctx.Logs) != 1 || !strings.Contains(ctx.Logs[0], "base http://a") {
		t.Errorf("console.log 未收集: %v", ctx.Logs)
	}
}

func TestSyntaxErrorReported(t *testing.T) {
	_, err := Goja{}.Run(PhaseTests, `pm.test('x', function () {`, vars(nil))
	if err == nil {
		t.Fatal("语法错误应返回错误")
	}
}

func TestTimeoutInterrupts(t *testing.T) {
	start := time.Now()
	_, err := Goja{Timeout: 150 * time.Millisecond}.Run(PhaseTests, `while (true) {}`, vars(nil))
	if err == nil {
		t.Fatal("死循环应被中断并返回错误")
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("中断耗时过长: %s", time.Since(start))
	}
}

func TestNoopEngine(t *testing.T) {
	if _, err := (Noop{}).Run(PhaseTests, "pm.test('x', function(){})", vars(nil)); err != nil {
		t.Fatalf("Noop 不应报错: %v", err)
	}
}
