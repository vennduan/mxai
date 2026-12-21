package gormstore

import (
	"errors"
	"time"

	mappingcontract "github.com/dujiao-next/internal/modules/catalog/mapping/contract"
	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"

	"gorm.io/gorm"
)

// SKUMappingStore 是 Catalog 上游 SKU 映射端口的 GORM 实现。
type SKUMappingStore struct {
	db *gorm.DB
}

var _ mappingcontract.SKUMappingRepository = (*SKUMappingStore)(nil)

func NewSKUMappingStore(db *gorm.DB) *SKUMappingStore {
	return &SKUMappingStore{db: db}
}

// WithTx 绑定事务
func (r *SKUMappingStore) WithTx(tx *gorm.DB) *SKUMappingStore {
	if tx == nil {
		return r
	}
	return NewSKUMappingStore(tx)
}

// BindTx 将事务内 store 暴露为导入用例所需的窄写入端口。
func (r *SKUMappingStore) BindTx(tx *gorm.DB) mappingcontract.SKUMappingRepository {
	return r.WithTx(tx)
}

func (r *SKUMappingStore) GetByLocalSKUID(skuID uint) (*mappingdomain.SKUMapping, error) {
	var m mappingdomain.SKUMapping
	if err := r.db.Where("deleted_at IS NULL AND local_sku_id = ?", skuID).First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

func (r *SKUMappingStore) ListByProductMapping(productMappingID uint) ([]mappingdomain.SKUMapping, error) {
	var mappings []mappingdomain.SKUMapping
	if err := r.db.Where("deleted_at IS NULL AND product_mapping_id = ?", productMappingID).Find(&mappings).Error; err != nil {
		return nil, err
	}
	return mappings, nil
}

func (r *SKUMappingStore) ListByProductMappingIDs(productMappingIDs []uint) ([]mappingdomain.SKUMapping, error) {
	if len(productMappingIDs) == 0 {
		return nil, nil
	}
	var mappings []mappingdomain.SKUMapping
	if err := r.db.Where("deleted_at IS NULL AND product_mapping_id IN ?", productMappingIDs).Find(&mappings).Error; err != nil {
		return nil, err
	}
	return mappings, nil
}

func (r *SKUMappingStore) Create(mapping *mappingdomain.SKUMapping) error {
	if mapping == nil {
		return errors.New("sku mapping is nil")
	}
	requestedActive := mapping.UpstreamIsActive
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(mapping).Error; err != nil {
			return err
		}
		if requestedActive {
			return nil
		}
		// UpstreamIsActive 带有 default:true，GORM Create 会把 false 当作零值省略，
		// 由数据库 DEFAULT true 生效并把 true 回填进内存 struct。
		// 用同一事务内的显式列更新保留调用方的 false 语义（与 channel/banner store 一致）。
		if err := tx.Model(mapping).UpdateColumn("upstream_is_active", false).Error; err != nil {
			return err
		}
		mapping.UpstreamIsActive = false
		return nil
	})
}

func (r *SKUMappingStore) Update(mapping *mappingdomain.SKUMapping) error {
	return r.db.Save(mapping).Error
}

func (r *SKUMappingStore) DeleteByProductMapping(productMappingID uint) error {
	return r.db.Model(&mappingdomain.SKUMapping{}).
		Where("deleted_at IS NULL AND product_mapping_id = ?", productMappingID).
		Update("deleted_at", time.Now()).Error
}
