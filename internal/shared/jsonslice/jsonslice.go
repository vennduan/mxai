package jsonslice

import (
	"database/sql/driver"
	"encoding/json"
)

// Strings is a JSON-backed string slice suitable for SQL value/scan contracts.
type Strings []string

func (items Strings) Value() (driver.Value, error) {
	if items == nil {
		return nil, nil
	}
	return json.Marshal(items)
}

func (items *Strings) Scan(value interface{}) error {
	if value == nil {
		*items = Strings{}
		return nil
	}
	data, ok := value.([]byte)
	if !ok {
		if text, isText := value.(string); isText {
			// 外部直写 SQL 的 json 列在 SQLite/Pg 上会以 TEXT 存形，
			// 驱动交给 Scan 的是 string 而非 []byte，这里按 JSON 文本解析。
			// 解析失败原样返回错误（fail-loud），不静默丢值。
			return json.Unmarshal([]byte(text), items)
		}
		// 未知类型维持现状：不报错、不赋值。
		// 是否改为报错留待现网证据——需先有一份「json 列被写成非 JSON 文本」的
		// 实测样本，再定是否改为报错。
		return nil
	}
	return json.Unmarshal(data, items)
}

// Uints is a JSON-backed unsigned-integer slice suitable for SQL value/scan contracts.
type Uints []uint

func (items Uints) Value() (driver.Value, error) {
	if items == nil {
		return nil, nil
	}
	return json.Marshal(items)
}

func (items *Uints) Scan(value interface{}) error {
	if value == nil {
		*items = Uints{}
		return nil
	}
	data, ok := value.([]byte)
	if !ok {
		if text, isText := value.(string); isText {
			// 外部直写 SQL 的 json 列在 SQLite/Pg 上会以 TEXT 存形，
			// 驱动交给 Scan 的是 string 而非 []byte，这里按 JSON 文本解析。
			// 解析失败原样返回错误（fail-loud），不静默丢值。
			return json.Unmarshal([]byte(text), items)
		}
		// 未知类型维持现状：不报错、不赋值。
		// 是否改为报错留待现网证据——需先有一份「json 列被写成非 JSON 文本」的
		// 实测样本，再定是否改为报错。
		return nil
	}
	return json.Unmarshal(data, items)
}
