// Package coder 提供序列化契约和按固定字节序编解码的基础类型。
package coder

import (
	"encoding/json"
)

func (jsonCoder) Marshal(obj interface{}) ([]byte, error) {
	return json.Marshal(obj)
}
func (jsonCoder) Unmarshal(data []byte, target interface{}) error {
	return json.Unmarshal(data, target)
}
