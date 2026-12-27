package productadmin

import (
	"strconv"

	"github.com/dujiao-next/internal/logger"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
)

// Delete 删除商品，并在确认无库存和成交记录后级联清理关联数据。
func (s *AdminService) Delete(id string) error {
	product, err := s.products.GetByID(id)
	if err != nil {
		return err
	}
	if product == nil {
		return productcontract.ErrNotFound
	}

	// 事务前校验，避免 SQLite 在读后写场景中发生自锁。
	available, err := s.cardSecrets.CountAvailable(product.ID, 0)
	if err != nil {
		return err
	}
	if available > 0 {
		return productcontract.ErrProductHasStock
	}
	reserved, err := s.cardSecrets.CountReserved(product.ID, 0)
	if err != nil {
		return err
	}
	if reserved > 0 {
		return productcontract.ErrProductHasStock
	}

	orderCount, err := s.orders.CountOrderItemsByProduct(product.ID)
	if err != nil {
		return err
	}
	if orderCount > 0 {
		return productcontract.ErrProductHasOrderRecord
	}

	// 事务前读好商品自己的图片 URL：软删成功后据此清理派生档。
	// 必须在事务内做文件删除以外的操作前取好，避免事务内触碰全局 DB（SQLite 自锁）。
	originalImageURLs := append([]string(nil), product.Images...)

	if err := s.transactions.WithinTransaction(func(repositories DeleteRepositories) error {
		if err := repositories.CardSecrets.DeleteByProduct(product.ID); err != nil {
			return err
		}
		if err := repositories.CardSecretBatches.DeleteByProduct(product.ID); err != nil {
			return err
		}
		if err := repositories.SKUs.DeleteByProduct(product.ID); err != nil {
			return err
		}
		if err := repositories.MemberLevelPrices.DeleteByProduct(product.ID); err != nil {
			return err
		}
		if err := repositories.UserPrices.DeleteByProduct(product.ID); err != nil {
			return err
		}
		if err := repositories.Carts.DeleteByProduct(product.ID); err != nil {
			return err
		}
		if err := repositories.ProductMappings.DeleteByLocalProduct(product.ID); err != nil {
			return err
		}
		return repositories.Products.Delete(id)
	}); err != nil {
		return err
	}

	// DB 软删事务已提交，再做文件清理（不在事务内碰文件系统，见 AGENTS.md 事务规则）。
	// 清理失败不影响删除结果：商品已经软删，孤儿档可由下一次重试或另案批量清理兜底，
	// 这里只记一条 error，绝不把已成功的删除改成失败。
	s.purgeDerivedTiers(product.ID, originalImageURLs)
	return nil
}

// purgeDerivedTiers 在软删成功后清理该商品图片的派生档（原图保留）。
// 未装配 purger、或配置关闭时直接跳过。任何失败只记日志、不返回错误（见调用处）。
func (s *AdminService) purgeDerivedTiers(productID uint, originalImageURLs []string) {
	if s.derivedPurger == nil || !s.purgeOpts.Enabled {
		return
	}
	if len(originalImageURLs) == 0 {
		return
	}
	targets, err := s.derivedPurger.CleanDerivedTiers(originalImageURLs, s.purgeOpts.DryRun)
	if err != nil {
		logger.Errorw("product_delete_derived_tier_purge_failed",
			"product_id", productID,
			"dry_run", s.purgeOpts.DryRun,
			"error", err.Error())
		return
	}
	if s.purgeOpts.DryRun {
		logger.Infow("product_delete_derived_tier_purge_dry_run",
			"product_id", productID,
			"tier_count", len(targets))
		return
	}
	logger.Infow("product_delete_derived_tier_purged",
		"product_id", productID,
		"tier_count", len(targets))
}

// QuickUpdate 快速更新商品部分字段（如 is_active、sort_order）。
func (s *AdminService) QuickUpdate(id string, fields map[string]interface{}) (*productdomain.Product, error) {
	product, err := s.products.GetByID(id)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, productcontract.ErrNotFound
	}
	if isActivatingProduct(fields) {
		categoryID := product.CategoryID
		if rawCategoryID, ok := fields["category_id"]; ok {
			parsedCategoryID, parseErr := categoryIDFromValue(rawCategoryID, productcontract.ErrProductCategoryInvalid)
			if parseErr != nil {
				return nil, parseErr
			}
			categoryID = parsedCategoryID
		}
		if err := validateActivationCategory(s.categories, categoryID, productcontract.ErrProductCategoryInvalid); err != nil {
			return nil, err
		}
	}
	if err := s.products.QuickUpdate(id, fields); err != nil {
		return nil, err
	}
	return s.products.GetByID(id)
}

// UpdateWholesalePrices 更新商品批发价阶梯，不修改商品其他字段。
func (s *AdminService) UpdateWholesalePrices(id string, inputs []productdomain.WholesalePriceInput) (*productdomain.Product, error) {
	product, err := s.products.GetAdminByID(id)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, productcontract.ErrNotFound
	}

	wholesalePrices, err := productdomain.NormalizeWholesalePricesForSKUs(inputs, product.SKUs)
	if err != nil {
		return nil, err
	}
	if err := s.products.QuickUpdate(id, map[string]interface{}{"wholesale_prices": wholesalePrices}); err != nil {
		return nil, err
	}
	return s.products.GetAdminByID(id)
}

func isActivatingProduct(fields map[string]interface{}) bool {
	raw, ok := fields["is_active"]
	if !ok {
		return false
	}
	value, ok := raw.(bool)
	return ok && value
}

func categoryIDFromValue(value interface{}, invalidError error) (uint, error) {
	switch typed := value.(type) {
	case uint:
		return typed, nil
	case uint64:
		return uint(typed), nil
	case uint32:
		return uint(typed), nil
	case int:
		if typed < 0 {
			return 0, invalidError
		}
		return uint(typed), nil
	case int64:
		if typed < 0 {
			return 0, invalidError
		}
		return uint(typed), nil
	case int32:
		if typed < 0 {
			return 0, invalidError
		}
		return uint(typed), nil
	case float64:
		if typed < 0 || typed != float64(uint(typed)) {
			return 0, invalidError
		}
		return uint(typed), nil
	default:
		return 0, invalidError
	}
}

func validateActivationCategory(categoryRepo CategoryRepository, categoryID uint, invalidError error) error {
	if categoryID == 0 || categoryRepo == nil {
		return invalidError
	}

	categoryIDText := strconv.FormatUint(uint64(categoryID), 10)
	category, err := categoryRepo.GetByID(categoryIDText)
	if err != nil {
		return err
	}
	if category == nil || !category.IsActive {
		return invalidError
	}

	childCount, err := categoryRepo.CountChildren(categoryIDText)
	if err != nil {
		return err
	}
	if childCount > 0 {
		return invalidError
	}
	return nil
}
