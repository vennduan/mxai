package application

import (
	"encoding/csv"
	"strconv"
	"strings"
	"time"

	giftcardcontract "github.com/dujiao-next/internal/modules/giftcard/contract"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/shared/csvescape"
)

// Export 导出礼品卡。
func (s *Service) Export(ids []uint, format string) ([]byte, string, error) {
	if s == nil || s.repo == nil {
		return nil, "", giftcardcontract.ErrFetchFailed
	}
	normalizedIDs := normalizeIDs(ids)
	if len(normalizedIDs) == 0 {
		return nil, "", giftcardcontract.ErrInvalid
	}
	normalizedFormat := strings.TrimSpace(strings.ToLower(format))
	if normalizedFormat != constants.ExportFormatCSV && normalizedFormat != constants.ExportFormatTXT {
		return nil, "", giftcardcontract.ErrInvalid
	}

	cards, err := s.repo.ListByIDs(normalizedIDs)
	if err != nil {
		return nil, "", giftcardcontract.ErrFetchFailed
	}
	if len(cards) == 0 {
		return nil, "", giftcardcontract.ErrNotFound
	}

	if normalizedFormat == constants.ExportFormatTXT {
		lines := make([]string, 0, len(cards))
		for _, card := range cards {
			lines = append(lines, strings.TrimSpace(card.Code))
		}
		return []byte(strings.Join(lines, "\n")), "text/plain; charset=utf-8", nil
	}

	builder := &strings.Builder{}
	writer := csv.NewWriter(builder)
	if err := writer.Write([]string{
		"id",
		"batch_no",
		"name",
		"code",
		"amount",
		"currency",
		"status",
		"redeemed_user_id",
		"redeemed_at",
		"expires_at",
		"created_at",
	}); err != nil {
		return nil, "", giftcardcontract.ErrFetchFailed
	}
	for _, card := range cards {
		batchNo := ""
		if card.Batch != nil {
			batchNo = card.Batch.BatchNo
		}
		redeemedUserID := ""
		if card.RedeemedUserID != nil {
			redeemedUserID = strconv.FormatUint(uint64(*card.RedeemedUserID), 10)
		}
		// 公式注入防护按列来源分流（详见 internal/shared/csvescape 包注释）：
		//   - name：运营在 Generate/Update 里自由填写的礼品卡名称 → csvescape.Text 转义。
		//   - code：交付给用户的兑换凭据本身 → csvescape.Raw 显式不转义，前导单引号会
		//     把凭据改成坏值（运营复制出来核销失败），这是事故不是修复。
		//   - 其余列不转义的理由：batch_no 由 generateBatchNo 机器生成（GCB+时间戳+hex，
		//     首字符恒 G，无任何编辑路径）；id/redeemed_user_id 是 FormatUint；amount 是
		//     decimal 格式化；currency 经 normalizeSiteCurrency 收口为 ^[A-Z]{3}$；
		//     status 写入侧枚举白名单（active/disabled/redeemed）；时间为 RFC3339。
		// 凭据列 code 走 Raw ⇒ 公式注入防线对它天然无效；这是保证兑换码字节不变的有意
		// 取舍，不是遗漏。TXT 分支只输出 code（无注入面）；CSV 中自由文本列 name 已转义，
		// 凭据列 code 保持字节原样（generateCode 全大写十六进制+时间戳，实际不可能以公式符开头）。
		record := []string{
			strconv.FormatUint(uint64(card.ID), 10),
			batchNo,
			csvescape.Text(card.Name),
			csvescape.Raw(card.Code),
			card.Amount.String(),
			card.Currency,
			card.Status,
			redeemedUserID,
			formatNullableTime(card.RedeemedAt),
			formatNullableTime(card.ExpiresAt),
			card.CreatedAt.Format(time.RFC3339),
		}
		if err := writer.Write(record); err != nil {
			return nil, "", giftcardcontract.ErrFetchFailed
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, "", giftcardcontract.ErrFetchFailed
	}
	return []byte(builder.String()), "text/csv; charset=utf-8", nil
}
