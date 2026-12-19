package integrationtest

import (
	"encoding/csv"
	"strconv"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/constants"
	giftcardapp "github.com/dujiao-next/internal/modules/giftcard/application"
	giftcarddomain "github.com/dujiao-next/internal/modules/giftcard/domain"
	"github.com/dujiao-next/internal/shared/csvescape"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/shopspring/decimal"
)

// TestGiftCardExportCSVEscapesFreeTextNameColumn 钉住礼品卡 CSV 导出的自由文本列转义：
// 运营在 Generate 里填的 Name 若以 = + - @ 或制表符开头，导出后必须带前导单引号（CSV 层
// 再按 RFC4180 决定是否加外层引号），断言看的是下载文件的最终字节形态而非函数返回值。
func TestGiftCardExportCSVEscapesFreeTextNameColumn(t *testing.T) {
	svc, _, db := setupGiftCardServiceTest(t)

	// 每个危险前缀建一张卡（Quantity=1），收集卡片 ID 供导出。制表符/回车前缀会被
	// Generate 的 TrimSpace 剥掉（存库即无前导空白），故端到端样本用四个可打印前缀，
	// 制表符/回车行为由 csvescape 表驱动测试覆盖。
	prefixes := []string{"=HYPERLINK(\"http://evil\")", "+8612345", "@SUM(1)", "-1ded"}
	var ids []uint
	wantName := map[uint]string{} // 卡片 ID -> 原始（未转义）Name
	for i, prefix := range prefixes {
		name := prefix
		batch, _, err := svc.Generate(giftcardapp.GenerateInput{
			Name:     name,
			Quantity: 1,
			Amount:   money.FromDecimal(decimal.RequireFromString("5.00")),
		})
		if err != nil {
			t.Fatalf("generate batch %d failed: %v", i, err)
		}
		var cards []giftcarddomain.GiftCard
		if err := db.Where("batch_id = ?", batch.ID).Find(&cards).Error; err != nil {
			t.Fatalf("query cards failed: %v", err)
		}
		if len(cards) != 1 {
			t.Fatalf("want 1 card got %d", len(cards))
		}
		ids = append(ids, cards[0].ID)
		wantName[cards[0].ID] = name
	}

	content, contentType, err := svc.Export(ids, constants.ExportFormatCSV)
	if err != nil {
		t.Fatalf("export csv failed: %v", err)
	}
	if contentType != "text/csv; charset=utf-8" {
		t.Fatalf("content type mismatch: %s", contentType)
	}

	raw := string(content)
	records, err := csv.NewReader(strings.NewReader(raw)).ReadAll()
	if err != nil {
		t.Fatalf("parse exported csv failed: %v\nraw:\n%s", err, raw)
	}

	checked := 0
	for _, record := range records[1:] {
		id, err := strconv.ParseUint(record[0], 10, 64)
		if err != nil {
			t.Fatalf("id column not raw numeric: %q", record[0])
		}
		original, ok := wantName[uint(id)]
		if !ok {
			continue
		}
		// 自由文本列 name（索引 2）：解码后必须带前导单引号。
		if !strings.HasPrefix(record[2], "'") {
			t.Fatalf("name column not escaped: %q (raw csv:\n%s)", record[2], raw)
		}
		if got := strings.TrimPrefix(record[2], "'"); got != original {
			t.Fatalf("escaped name mismatch: got %q want %q", record[2], "'"+original)
		}
		checked++
	}
	if checked != len(prefixes) {
		t.Fatalf("escaped-column rows checked want %d got %d", len(prefixes), checked)
	}
}

// TestGiftCardExportCSVKeepsCredentialCodeAndNumericColumnsRaw 是凭据/数值列的逐字节
// 护栏（比转义更重要）：兑换码 Code 必须原样（无前导单引号），金额/币种/ID 不变——
// 否则运营复制出来的兑换码核销失败。
// 护栏必须有牙齿：generateCode（helpers.go:54）产出的 code 恒为大写字母数字，
// csvescape.Text 对它是恒等函数，只用机器生成的 code 断言等于没断言。故这里直接写库
// 把一张卡的 code 改成以 = 开头的危险值（绕过机器生成），再断言导出逐字节原样——
// 若有人把 csvescape.Raw(card.Code) 改成 Text(card.Code)（正是本护栏要防的改动），
// 导出会变成 '=EVIL-...，本测试立刻红。Raw→Text 是本 PR 后果最重的改动（兑换码变
// 坏值＝出货事故），这条护栏就是钉它的。
func TestGiftCardExportCSVKeepsCredentialCodeAndNumericColumnsRaw(t *testing.T) {
	svc, _, db := setupGiftCardServiceTest(t)

	batch, _, err := svc.Generate(giftcardapp.GenerateInput{
		Name:     "正常名称",
		Quantity: 2,
		Amount:   money.FromDecimal(decimal.RequireFromString("9.90")),
	})
	if err != nil {
		t.Fatalf("generate batch failed: %v", err)
	}
	var cards []giftcarddomain.GiftCard
	if err := db.Where("batch_id = ?", batch.ID).Find(&cards).Error; err != nil {
		t.Fatalf("query cards failed: %v", err)
	}
	// 把第一张卡的 code 直接写库换成以 = 开头的危险值（绕过 generateCode 的机器生成）。
	const dangerousCode = "=EVIL-CODE-DO-NOT-ESCAPE"
	if err := db.Model(&giftcarddomain.GiftCard{}).Where("id = ?", cards[0].ID).
		Update("code", dangerousCode).Error; err != nil {
		t.Fatalf("seed dangerous code failed: %v", err)
	}
	cards[0].Code = dangerousCode

	ids := make([]uint, 0, len(cards))
	codeByCard := map[string]string{} // 卡片 ID -> code
	amountByCard := map[string]string{}
	for _, card := range cards {
		ids = append(ids, card.ID)
		codeByCard[strconv.FormatUint(uint64(card.ID), 10)] = card.Code
		amountByCard[strconv.FormatUint(uint64(card.ID), 10)] = card.Amount.String()
	}

	content, _, err := svc.Export(ids, constants.ExportFormatCSV)
	if err != nil {
		t.Fatalf("export csv failed: %v", err)
	}
	raw := string(content)
	records, err := csv.NewReader(strings.NewReader(raw)).ReadAll()
	if err != nil {
		t.Fatalf("parse exported csv failed: %v", err)
	}
	// 先证 Text 对这条危险 code 确实会改值（护栏有牙齿的前提），否则本测试的断言无意义。
	if csvescape.Text(dangerousCode) != "'"+dangerousCode {
		t.Fatalf("guard premise broken: Text must alter %q (fix fixture)", dangerousCode)
	}
	checked := 0
	for _, record := range records[1:] {
		wantCode, ok := codeByCard[record[0]]
		if !ok {
			continue
		}
		if record[3] != wantCode {
			t.Fatalf("code column changed: got %q want %q (must stay byte-identical)", record[3], wantCode)
		}
		if strings.HasPrefix(record[3], "'") {
			t.Fatalf("credential code must NOT be escaped: %q", record[3])
		}
		// 金额（索引 4）与币种（索引 5）逐字节不变。
		if record[4] != amountByCard[record[0]] {
			t.Fatalf("amount column changed: got %q want %q", record[4], amountByCard[record[0]])
		}
		if record[5] != "CNY" {
			t.Fatalf("currency column changed: %q", record[5])
		}
		checked++
	}
	if checked != len(ids) {
		t.Fatalf("credential rows checked want %d got %d", len(ids), checked)
	}
}
