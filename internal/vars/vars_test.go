package vars

import "testing"

func TestResolve(t *testing.T) {
	scope := map[string]string{"baseUrl": "http://a", "id": "7"}
	cases := map[string]string{
		"{{baseUrl}}/users/{{id}}": "http://a/users/7",
		"{{ baseUrl }}":            "http://a",
		"{{missing}}":              "{{missing}}", // 找不到保留原文
		"no placeholder":           "no placeholder",
		"{{baseUrl}}":              "http://a",
	}
	for in, want := range cases {
		if got := Resolve(in, scope); got != want {
			t.Errorf("Resolve(%q) = %q, 期望 %q", in, got, want)
		}
	}
}

func TestResolveEmptyScope(t *testing.T) {
	if got := Resolve("{{a}}", nil); got != "{{a}}" {
		t.Errorf("空变量表应原样返回，实际 %q", got)
	}
}
