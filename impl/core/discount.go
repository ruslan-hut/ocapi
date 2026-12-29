package core

import (
	"fmt"
	"ocapi/entity"
)

// SyncOrderDiscounts replaces the order sum discount thresholds of the site.
// Thresholds apply to the cart and are not part of cached product data, so the cache is kept.
func (c *Core) SyncOrderDiscounts(discounts []*entity.OrderDiscount) (*entity.SyncResult, error) {
	if c.repo == nil {
		return nil, fmt.Errorf("repository not set")
	}
	return c.repo.SyncOrderDiscounts(discounts)
}

// SyncProductDiscountLimits sets discount limits of the products in the batch.
func (c *Core) SyncProductDiscountLimits(limits []*entity.ProductDiscountLimit) (*entity.SyncResult, error) {
	if c.repo == nil {
		return nil, fmt.Errorf("repository not set")
	}
	result, err := c.repo.SyncProductDiscountLimits(limits)
	if err != nil {
		return nil, err
	}
	if result.Written > 0 {
		c.clearProductCache()
	}
	return result, nil
}
