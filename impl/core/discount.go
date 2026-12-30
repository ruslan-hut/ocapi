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

// SyncGroupPrices replaces the cart sum thresholds of customer group prices.
// As with order discounts, they apply to the cart only, so the cache is kept.
func (c *Core) SyncGroupPrices(prices []*entity.GroupPrice) (*entity.SyncResult, error) {
	if c.repo == nil {
		return nil, fmt.Errorf("repository not set")
	}
	return c.repo.SyncGroupPrices(prices)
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
