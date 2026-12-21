package productdomain

import (
	"database/sql/driver"
	"encoding/json"

	"github.com/dujiao-next/internal/shared/money"
)

// WholesalePriceTier 商品批发价阶梯。
// SKUID/SKUCode 为空表示全 SKU 通用；MinQuantity 表示购买数量达到该值时，
// UnitPrice 作为每件成交价参与下单计价。
type WholesalePriceTier struct {
	SKUID       uint         `json:"sku_id,omitempty"`
	SKUCode     string       `json:"sku_code,omitempty"`
	MinQuantity int          `json:"min_quantity"`
	UnitPrice   money.Amount `json:"unit_price"`
}

// WholesalePriceTiers 商品批发价阶梯列表。
type WholesalePriceTiers []WholesalePriceTier

// Value 实现 driver.Valuer 接口。
func (w WholesalePriceTiers) Value() (driver.Value, error) {
	if w == nil {
		return nil, nil
	}
	return json.Marshal(w)
}

// Scan 实现 sql.Scanner 接口。
func (w *WholesalePriceTiers) Scan(value interface{}) error {
	if value == nil {
		*w = WholesalePriceTiers{}
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		if text, isText := value.(string); isText {
			// 外部直写 SQL 的 json 列在 SQLite/Pg 上会以 TEXT 存形，
			// 驱动交给 Scan 的是 string 而非 []byte，这里按 JSON 文本解析。
			// 解析失败原样返回错误（fail-loud），不静默丢值。
			return json.Unmarshal([]byte(text), w)
		}
		// 未知类型维持现状：置空阶梯且不报错。
		// 「空阶梯 = 无阶梯」是既有语义，是否改为报错留待现网证据，属下一步议题。
		*w = WholesalePriceTiers{}
		return nil
	}
	if len(bytes) == 0 {
		*w = WholesalePriceTiers{}
		return nil
	}
	return json.Unmarshal(bytes, w)
}
