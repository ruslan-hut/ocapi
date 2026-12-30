package entity

import (
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"ocapi/internal/lib/validate"
	"regexp"
)

// OrderDiscountMaxSum is the upper bound of the last order discount threshold of a group.
const OrderDiscountMaxSum = "99999999999"

var (
	discountGroupRe = regexp.MustCompile(`^(all|guests|[1-9][0-9]{0,9})$`)
	groupNumberRe   = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)
	discountSumRe   = regexp.MustCompile(`^(0|[1-9][0-9]{0,10})(\.[0-9]{1,4})?$`)
	percentRe       = regexp.MustCompile(`^(0|[1-9][0-9]{0,2})(\.[0-9]{1,2})?$`)

	orderDiscountMaxSum = decimal(OrderDiscountMaxSum)
	maxPercent          = decimal("100")
)

// OrderDiscount is an order sum threshold: orders of the group from FromSum get Percent off.
type OrderDiscount struct {
	Group   string `json:"group" validate:"required"`
	Percent string `json:"percent" validate:"required"`
	FromSum string `json:"from_sum" validate:"required"`
}

// CompareFromSum compares the thresholds of two discounts numerically.
func (d *OrderDiscount) CompareFromSum(other *OrderDiscount) int {
	return decimal(d.FromSum).Cmp(decimal(other.FromSum))
}

// OrderDiscountSyncRequest replaces all order sum thresholds of the site.
type OrderDiscountSyncRequest struct {
	Data []*OrderDiscount `json:"data" validate:"required,min=1,dive,required"`
}

// Bind validates the thresholds; any invalid or repeated one rejects the whole request.
func (o *OrderDiscountSyncRequest) Bind(_ *http.Request) error {
	if err := validate.Struct(o); err != nil {
		return err
	}
	seen := make(map[string]bool, len(o.Data))
	for i, discount := range o.Data {
		if !discountGroupRe.MatchString(discount.Group) {
			return fmt.Errorf("data[%d].group: %q is not all, guests or a group number", i, discount.Group)
		}
		if err := checkPercent(discount.Percent); err != nil {
			return fmt.Errorf("data[%d].percent: %w", i, err)
		}
		if !discountSumRe.MatchString(discount.FromSum) || decimal(discount.FromSum).Cmp(orderDiscountMaxSum) >= 0 {
			return fmt.Errorf("data[%d].from_sum: invalid sum %q", i, discount.FromSum)
		}
		key := discount.Group + "|" + decimal(discount.FromSum).RatString()
		if seen[key] {
			return fmt.Errorf("data[%d]: group %s with from_sum %s is repeated", i, discount.Group, discount.FromSum)
		}
		seen[key] = true
	}
	return nil
}

// GroupPrice is a cart sum threshold: carts from FromSum get the prices of the group.
type GroupPrice struct {
	Group   string `json:"group" validate:"required"`
	FromSum string `json:"from_sum" validate:"required"`
}

// GroupPriceSyncRequest replaces all group price thresholds of the site.
type GroupPriceSyncRequest struct {
	Data []*GroupPrice `json:"data" validate:"required,min=1,dive,required"`
}

// Bind validates the thresholds; any invalid or repeated one rejects the whole request.
// The thresholds of all groups form one ladder, so a sum may not repeat between groups.
func (g *GroupPriceSyncRequest) Bind(_ *http.Request) error {
	if err := validate.Struct(g); err != nil {
		return err
	}
	groups := make(map[string]bool, len(g.Data))
	sums := make(map[string]bool, len(g.Data))
	for i, price := range g.Data {
		if !groupNumberRe.MatchString(price.Group) {
			return fmt.Errorf("data[%d].group: %q is not a group number", i, price.Group)
		}
		if !discountSumRe.MatchString(price.FromSum) || decimal(price.FromSum).Cmp(orderDiscountMaxSum) >= 0 {
			return fmt.Errorf("data[%d].from_sum: invalid sum %q", i, price.FromSum)
		}
		if decimal(price.FromSum).Sign() <= 0 {
			return fmt.Errorf("data[%d].from_sum: must be greater than 0", i)
		}
		if groups[price.Group] {
			return fmt.Errorf("data[%d]: group %s is repeated", i, price.Group)
		}
		groups[price.Group] = true
		sum := decimal(price.FromSum).RatString()
		if sums[sum] {
			return fmt.Errorf("data[%d]: from_sum %s is repeated", i, price.FromSum)
		}
		sums[sum] = true
	}
	return nil
}

// ProductDiscountLimit is the maximum total discount of a product in percent.
type ProductDiscountLimit struct {
	ProductUid string `json:"product_uid" validate:"required"`
	// RawLimit tells an explicit null (no limit) from a missing field, which is an error.
	RawLimit json.RawMessage `json:"limit"`
	// Limit is set by Bind; nil means no limit.
	Limit *string `json:"-"`
}

// ProductDiscountLimitSyncRequest sets discount limits of the listed products.
type ProductDiscountLimitSyncRequest struct {
	Data []*ProductDiscountLimit `json:"data" validate:"required,dive,required"`
}

// Bind validates the limits and fills Limit of every row.
func (p *ProductDiscountLimitSyncRequest) Bind(_ *http.Request) error {
	if err := validate.Struct(p); err != nil {
		return err
	}
	for i, item := range p.Data {
		if len(item.RawLimit) == 0 {
			return fmt.Errorf("data[%d].limit: required, use null for no limit", i)
		}
		if err := json.Unmarshal(item.RawLimit, &item.Limit); err != nil {
			return fmt.Errorf("data[%d].limit: must be a string or null", i)
		}
		if item.Limit == nil {
			continue
		}
		if err := checkPercent(*item.Limit); err != nil {
			return fmt.Errorf("data[%d].limit: %w", i, err)
		}
	}
	return nil
}

func checkPercent(value string) error {
	if !percentRe.MatchString(value) || decimal(value).Cmp(maxPercent) > 0 {
		return fmt.Errorf("invalid percent %q: expected 0-100 with up to 2 decimals", value)
	}
	return nil
}

// decimal parses a string already checked by one of the patterns above.
func decimal(value string) *big.Rat {
	r, ok := new(big.Rat).SetString(value)
	if !ok {
		return new(big.Rat)
	}
	return r
}
