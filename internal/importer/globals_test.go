package importer

import "testing"

func TestParseVariableFiles(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{
			name: "Postman globals",
			raw: `{"id":"g1","name":"Globals","values":[
				{"key":"token","value":"abc","enabled":true,"type":"default"},
				{"key":"off","value":"x","enabled":false,"type":"secret"}
			],"_postman_variable_scope":"globals"}`,
		},
		{
			name: "EasyPostman globals array",
			raw: `[{"enabled":true,"key":"token","value":"abc","description":""},
				{"enabled":false,"key":"off","value":"x","description":""}]`,
		},
		{
			name: "EasyPostman globals object",
			raw: `{"variables":[
				{"enabled":true,"key":"token","value":"abc","description":""},
				{"enabled":false,"key":"off","value":"x","description":""}
			]}`,
		},
		{
			name: "旧版原生全局变量导出",
			raw: `[{"id":"globals","name":"全局变量","active":false,"variableList":[
				{"enabled":true,"key":"token","value":"abc","description":""},
				{"enabled":false,"key":"off","value":"x","description":""}
			]}]`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := Parse([]byte(c.raw))
			if err != nil {
				t.Fatalf("解析失败: %v", err)
			}
			if len(res.Globals) != 2 || len(res.Environments) != 0 || len(res.Collections) != 0 {
				t.Fatalf("应识别为全局变量: %+v", res)
			}
			if res.Globals[0].Key != "token" || res.Globals[0].Value != "abc" || !res.Globals[0].Enabled {
				t.Errorf("第 1 个变量不对: %+v", res.Globals[0])
			}
			if res.Globals[1].Key != "off" || res.Globals[1].Enabled {
				t.Errorf("第 2 个变量不对: %+v", res.Globals[1])
			}
		})
	}
}

func TestParseNormalEnvironmentNotGlobals(t *testing.T) {
	envs, err := Parse([]byte(`[{"id":"e1","name":"Dev","active":false,"variableList":[
		{"enabled":true,"key":"baseUrl","value":"https://dev"}]}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(envs.Environments) != 1 || len(envs.Globals) != 0 {
		t.Errorf("普通环境不应识别为全局变量: %+v", envs)
	}
}

func TestParseEasyGlobalsEmpty(t *testing.T) {
	if _, err := ParseEasyGlobals([]byte(`[]`)); err == nil {
		t.Error("空变量文件应报错")
	}
}
