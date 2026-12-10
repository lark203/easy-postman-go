package importer

import (
	"encoding/json"
	"errors"
	"fmt"

	"easy-postman-go/internal/model"
)

// pmEnvironment 是 Postman 环境导出结构。
type pmEnvironment struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Values []struct {
		Key     string `json:"key"`
		Value   string `json:"value"`
		Enabled bool   `json:"enabled"`
		Type    string `json:"type"`
	} `json:"values"`
}

// ParsePostmanEnvironment 把 Postman 环境转成我们的环境模型。
func ParsePostmanEnvironment(raw []byte) (model.Environment, error) {
	var pe pmEnvironment
	if err := json.Unmarshal(raw, &pe); err != nil {
		return model.Environment{}, fmt.Errorf("解析 Postman 环境失败: %w", err)
	}
	if pe.Name == "" && len(pe.Values) == 0 {
		return model.Environment{}, errors.New("Postman 环境里没有名称与变量")
	}
	env := model.Environment{ID: pe.ID, Name: pe.Name}
	if env.ID == "" {
		env.ID = newID()
	}
	if env.Name == "" {
		env.Name = "导入的环境"
	}
	for _, v := range pe.Values {
		if v.Key == "" {
			continue
		}
		env.Variables = append(env.Variables, model.KV{Enabled: v.Enabled, Key: v.Key, Value: v.Value})
	}
	return env, nil
}
