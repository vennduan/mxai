// Package jsonmap provides the shared JSON object value used at persistence
// and transport boundaries. It is deliberately independent from GORM models
// and business modules so bounded contexts do not need to import a global
// models package merely to exchange arbitrary JSON objects.
package jsonmap

import (
	"database/sql/driver"
	"encoding/json"
)

// JSON is a JSON object with database/sql serialization support.
type JSON map[string]interface{}

// Value implements driver.Valuer.
func (value JSON) Value() (driver.Value, error) {
	if value == nil {
		return nil, nil
	}
	return json.Marshal(value)
}

// Scan implements sql.Scanner.
func (value *JSON) Scan(source interface{}) error {
	if source == nil {
		*value = make(JSON)
		return nil
	}
	bytes, ok := source.([]byte)
	if !ok {
		if text, isText := source.(string); isText {
			// 外部直写 SQL 的 json 列在 SQLite/Pg 上会以 TEXT 存形，
			// 驱动交给 Scan 的是 string 而非 []byte，这里按 JSON 文本解析。
			// 解析失败原样返回错误（fail-loud），不静默丢值。
			return json.Unmarshal([]byte(text), value)
		}
		// 未知类型维持现状：不报错、不赋值。
		// 是否改为报错留待现网证据——需先有一份「json 列被写成非 JSON 文本」的
		// 实测样本，再定是否改为报错。
		return nil
	}
	return json.Unmarshal(bytes, value)
}
