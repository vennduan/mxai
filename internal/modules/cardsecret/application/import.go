package application

import (
	"crypto/rand"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dujiao-next/internal/constants"
	cardsecretcontract "github.com/dujiao-next/internal/modules/cardsecret/contract"
	cardsecretdomain "github.com/dujiao-next/internal/modules/cardsecret/domain"
)

// CreateCardSecretBatchInput 批量录入卡密输入
type CreateCardSecretBatchInput struct {
	ProductID   uint
	SKUID       uint
	Secrets     []string
	BatchNo     string
	Note        string
	Source      string
	AdminID     uint
	Deduplicate *bool
}

// CreateCardSecretBatch 批量录入卡密
func (s *Service) CreateCardSecretBatch(input CreateCardSecretBatchInput) (*cardsecretdomain.Batch, int, error) {
	if input.ProductID == 0 {
		return nil, 0, ErrInvalid
	}
	if len(input.Secrets) == 0 {
		return nil, 0, ErrInvalid
	}

	product, err := s.productRepo.GetByID(strings.TrimSpace(strconv.FormatUint(uint64(input.ProductID), 10)))
	if err != nil {
		return nil, 0, ErrProductFetchFailed
	}
	if product == nil {
		return nil, 0, ErrProductNotFound
	}
	sku, err := s.resolveCardSecretSKU(product.ID, input.SKUID)
	if err != nil {
		return nil, 0, err
	}

	normalized := normalizeSecrets(input.Secrets, shouldDeduplicateCardSecrets(input.Deduplicate))
	if len(normalized) == 0 {
		return nil, 0, ErrInvalid
	}
	if s.batchRepo == nil {
		return nil, 0, ErrBatchCreateFailed
	}

	batchNo := strings.TrimSpace(input.BatchNo)
	if batchNo == "" {
		batchNo = generateBatchNo()
	}
	source := strings.TrimSpace(input.Source)
	if source == "" {
		source = constants.CardSecretSourceManual
	}

	now := time.Now()
	batch := &cardsecretdomain.Batch{
		ProductID:  input.ProductID,
		SKUID:      sku.ID,
		BatchNo:    batchNo,
		Source:     source,
		TotalCount: len(normalized),
		Note:       strings.TrimSpace(input.Note),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if input.AdminID > 0 {
		batch.CreatedBy = &input.AdminID
	}

	if s.transactions == nil {
		return nil, 0, ErrBatchCreateFailed
	}
	err = s.transactions.Transaction(func(secretRepo cardsecretcontract.Repository, batchRepo cardsecretcontract.BatchRepository) error {
		if err := batchRepo.Create(batch); err != nil {
			return ErrBatchCreateFailed
		}
		items := make([]cardsecretdomain.Secret, 0, len(normalized))
		for _, secret := range normalized {
			items = append(items, cardsecretdomain.Secret{
				ProductID: input.ProductID,
				SKUID:     sku.ID,
				BatchID:   &batch.ID,
				Secret:    secret,
				Status:    cardsecretdomain.StatusAvailable,
				CreatedAt: now,
				UpdatedAt: now,
			})
		}
		if err := secretRepo.CreateBatch(items); err != nil {
			return ErrCreateFailed
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrBatchCreateFailed) {
			return nil, 0, ErrBatchCreateFailed
		}
		return nil, 0, ErrCreateFailed
	}
	return batch, batch.TotalCount, nil
}

// ImportCardSecretCSVInput 导入 CSV 输入
type ImportCardSecretCSVInput struct {
	ProductID   uint
	SKUID       uint
	File        *multipart.FileHeader
	BatchNo     string
	Note        string
	AdminID     uint
	Deduplicate *bool
}

// ImportCardSecretCSV 从 CSV 导入卡密
func (s *Service) ImportCardSecretCSV(input ImportCardSecretCSVInput) (*cardsecretdomain.Batch, int, error) {
	if input.ProductID == 0 || input.File == nil {
		return nil, 0, ErrInvalid
	}

	file, err := input.File.Open()
	if err != nil {
		return nil, 0, ErrImportFailed
	}
	defer file.Close()

	secrets, err := parseCSVSecrets(file)
	if err != nil {
		return nil, 0, ErrImportFailed
	}
	return s.CreateCardSecretBatch(CreateCardSecretBatchInput{
		ProductID:   input.ProductID,
		SKUID:       input.SKUID,
		Secrets:     secrets,
		BatchNo:     input.BatchNo,
		Note:        input.Note,
		Source:      constants.CardSecretSourceCSV,
		AdminID:     input.AdminID,
		Deduplicate: input.Deduplicate,
	})
}

func shouldDeduplicateCardSecrets(value *bool) bool {
	if value == nil {
		return true
	}
	return *value
}

func normalizeSecrets(values []string, deduplicate bool) []string {
	var seen map[string]struct{}
	if deduplicate {
		seen = make(map[string]struct{})
	}
	result := make([]string, 0, len(values))
	for _, val := range values {
		for _, line := range strings.Split(val, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			if deduplicate {
				if _, ok := seen[trimmed]; ok {
					continue
				}
				seen[trimmed] = struct{}{}
			}
			result = append(result, trimmed)
		}
	}
	return result
}

func parseCSVSecrets(reader io.Reader) ([]string, error) {
	csvReader := csv.NewReader(reader)
	csvReader.TrimLeadingSpace = true
	var (
		secrets    []string
		headerRead bool
		secretIdx  = 0
	)
	for {
		record, err := csvReader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(record) == 0 {
			continue
		}
		if !headerRead {
			headerRead = true
			skipRow := false
			for i, col := range record {
				if strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(col, "\ufeff")), "secret") {
					secretIdx = i
					skipRow = true
					break
				}
			}
			if skipRow {
				continue
			}
		}
		if secretIdx >= len(record) {
			continue
		}
		secret := strings.TrimSpace(strings.TrimPrefix(record[secretIdx], "\ufeff"))
		if secret == "" {
			continue
		}
		secrets = append(secrets, secret)
	}
	return secrets, nil
}

// batchNoSeq 是批次号后缀的进程内自增序号，取代原先“每次调用用 time.Now().UnixNano() 重新播种
// math/rand”的写法：同纳秒播种会产出完全相同的后缀，撞 card_secret_batches.batch_no 唯一键。
// batchNoMu 保护“取样 + 自增”整体，保证同一秒内连续取号必然互不相同；跨秒时序号回到用过的数字无妨，
// 因为时间戳段已经变了，整体批号仍不同。
// batchNoSeq 的起始值由 crypto/rand 一次性取样，降低“进程在同一秒内重启后从头编号”撞上重启前批号的概率。
// 这里刻意用进程内计数器，而不是复用 internal/shared/serial 的“每次调用独立随机 6 位（值域 10^6）”口径：
// 独立随机在同秒 200 次突发下“至少撞一次”的概率约 0.02（若值域是 10^4，同 k 下约 0.87）；
// 而计数器在同进程同秒内是结构性不撞的。代价是跨进程/重启要靠上面的随机起点兜底。
// 不要把这里“统一”成 serial——那会把同进程内的确定性保证改没。
// 残余风险（未在本改动内消除）：多个进程并行写同一库、或同一秒内多次重启且随机起点恰好重叠时，仍可能同号；
// 生产为单二进制单进程部署，且 batch_no 冲突会以 ErrBatchCreateFailed 显式失败，不会静默覆盖既有批次。
var (
	batchNoMu  sync.Mutex
	batchNoSeq = func() int {
		buf := make([]byte, 2)
		if _, err := rand.Read(buf); err != nil {
			return int(time.Now().UnixNano() % 10000)
		}
		return int(uint(buf[0])<<8|uint(buf[1])) % 10000
	}()
)

func generateBatchNo() string {
	now := time.Now().Format("20060102150405")
	batchNoMu.Lock()
	defer batchNoMu.Unlock()
	batchNoSeq = (batchNoSeq + 1) % 10000
	return fmt.Sprintf("BATCH-%s-%04d", now, batchNoSeq)
}
