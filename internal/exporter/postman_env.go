package exporter

import (
	"encoding/json"
	"strings"

	"easy-postman-go/internal/model"
)

// pmEnvValue 是 Postman 环境里的一个变量。
type pmEnvValue struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	Enabled bool   `json:"enabled"`
	Type    string `json:"type"`
}

// pmEnvironment 是 Postman 环境导出结构（附加 scope 字段便于 Postman 识别）。
type pmEnvironment struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Values []pmEnvValue `json:"values"`
	Scope  string       `json:"_postman_variable_scope"`
}

// Environment 把单个环境导出为 Postman 环境 JSON。
func Environment(e model.Environment) ([]byte, error) {
	return environmentJSON(e, "environment")
}

// environmentJSON 按 Postman 环境/全局变量结构导出变量集合。
// scope 为 "environment" 或 "globals"，决定 Postman 把它导入到哪个变量作用域。
func environmentJSON(e model.Environment, scope string) ([]byte, error) {
	out := pmEnvironment{
		ID:    e.ID,
		Name:  nameOf(e.Name),
		Scope: scope,
	}
	for _, kv := range e.Variables {
		if kv.Key == "" {
			continue
		}
		typ := "default"
		if strings.EqualFold(kv.Type, "secret") {
			typ = "secret"
		}
		out.Values = append(out.Values, pmEnvValue{
			Key: kv.Key, Value: kv.Value, Enabled: kv.Enabled, Type: typ,
		})
	}
	if out.Values == nil {
		out.Values = []pmEnvValue{}
	}
	buf, err := json.MarshalIndent(out, "", "    ")
	if err != nil {
		return nil, err
	}
	return append(buf, '\n'), nil
}

// Globals 把全局变量导出为 Postman 全局变量 JSON（_postman_variable_scope=globals）。
func Globals(vars []model.KV) ([]byte, error) {
	return environmentJSON(model.Environment{
		ID:        "globals",
		Name:      "Globals",
		Variables: append([]model.KV(nil), vars...),
	}, "globals")
}

// GlobalsEnvironments 以 EasyPostman 原生环境数组格式导出全局变量。
// 导入层按 variableList 识别环境文件，因此导出内容可以直接回导为变量集合。
func GlobalsEnvironments(vars []model.KV) ([]byte, error) {
	return Environments([]model.Environment{{
		ID:        "globals",
		Name:      "全局变量",
		Variables: append([]model.KV(nil), vars...),
	}})
}

// Environments 以 EasyPostman 原生格式导出全部环境（可被 Java 版直接打开）。
func Environments(envs []model.Environment) ([]byte, error) {
	buf, err := json.MarshalIndent(envs, "", "    ")
	if err != nil {
		return nil, err
	}
	return append(buf, '\n'), nil
}
