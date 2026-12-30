package database

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"ocapi/entity"
	"slices"
	"strconv"
	"strings"
)

const (
	discountSettingCode  = "total_discount"
	discountProgramOrder = "summ_current_order"
	discountTypePercent  = "precent" // spelled this way by the site module

	groupPriceSetting = "sum_price_tiers" // both code and key of the setting
)

// discountColumns are the parallel arrays of the total_discount settings; an index is one rule.
var discountColumns = []string{"incentive_program", "from_summ", "to_summ", "value", "type", "customer_group"}

// SyncOrderDiscounts replaces the order sum thresholds in the total_discount settings.
// Rules of other programs and types and all other settings are kept.
func (s *MySql) SyncOrderDiscounts(discounts []*entity.OrderDiscount) (*entity.SyncResult, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	settings, err := s.lockSettings(tx, discountSettingCode)
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}
	keyPrefix, err := discountKeyPrefix(settings)
	if err != nil {
		return nil, err
	}

	current := make(map[string]string, len(discountColumns))
	for _, column := range discountColumns {
		current[column] = settings[keyPrefix+column]
	}
	merged, replaced, err := mergeOrderDiscounts(current, discounts)
	if err != nil {
		return nil, err
	}

	// existing keys change in one statement: the table may be MyISAM, where a transaction
	// does not protect the site from reading half-written arrays
	var cases strings.Builder
	var caseArgs, keys []interface{}
	var inserts [][]interface{}
	for _, column := range discountColumns {
		key := keyPrefix + column
		if _, ok := settings[key]; !ok {
			inserts = append(inserts, []interface{}{0, discountSettingCode, key, merged[column], 1})
			continue
		}
		cases.WriteString(" WHEN ? THEN ?")
		caseArgs = append(caseArgs, key, merged[column])
		keys = append(keys, key)
	}
	if len(inserts) > 0 {
		if _, err = s.insertRows(tx, "setting", []string{"store_id", "code", "key", "value", "serialized"}, inserts); err != nil {
			return nil, fmt.Errorf("insert settings: %w", err)
		}
	}
	if len(keys) > 0 {
		query := fmt.Sprintf("UPDATE `%ssetting` SET `value` = CASE `key`%s ELSE `value` END, `serialized` = 1 "+
			"WHERE `store_id` = 0 AND `code` = ? AND `key` IN (%s)", s.prefix, cases.String(), placeholders(len(keys)))
		args := append(append(caseArgs, discountSettingCode), keys...)
		if _, err = tx.Exec(query, args...); err != nil {
			return nil, fmt.Errorf("update settings: %w", err)
		}
	}

	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	result := entity.NewSyncResult()
	result.Written = int64(len(discounts))
	result.Deleted = replaced
	return result, nil
}

func (s *MySql) lockSettings(tx *sql.Tx, code string) (map[string]string, error) {
	rows, err := tx.Query(fmt.Sprintf(
		"SELECT `key`, `value` FROM `%ssetting` WHERE `store_id` = 0 AND `code` = ? FOR UPDATE", s.prefix), code)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = rows.Close()
	}()
	settings := make(map[string]string)
	for rows.Next() {
		var key, value string
		if err = rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		settings[key] = value
	}
	return settings, rows.Err()
}

// discountKeyPrefix finds how the site names its settings: OpenCart versions store them
// with or without the "total_discount_" prefix. Writing under a guessed name would report
// success while the site ignores the thresholds, so unknown naming is an error.
func discountKeyPrefix(settings map[string]string) (string, error) {
	const long = discountSettingCode + "_"
	var plain, prefixed, module bool
	for _, column := range discountColumns {
		if _, ok := settings[column]; ok {
			plain = true
		}
		if _, ok := settings[long+column]; ok {
			prefixed = true
		}
	}
	for key := range settings {
		module = module || strings.HasPrefix(key, long)
	}
	switch {
	case plain && prefixed:
		return "", errors.New("total_discount settings are stored both with and without the key prefix")
	case plain:
		return "", nil
	case prefixed || module:
		return long, nil
	}
	return "", errors.New("total_discount settings not found: save the module settings in the site admin first")
}

// mergeOrderDiscounts builds new values of the settings arrays: kept rules first, then the
// thresholds sorted by sum within a group. It returns the number of replaced thresholds.
func mergeOrderDiscounts(current map[string]string, discounts []*entity.OrderDiscount) (map[string]string, int64, error) {
	rules := make(map[int]map[string]json.RawMessage)
	for _, column := range discountColumns {
		values, err := decodePhpArray(current[column])
		if err != nil {
			return nil, 0, fmt.Errorf("setting %s: %w", column, err)
		}
		for i, value := range values {
			if rules[i] == nil {
				rules[i] = make(map[string]json.RawMessage, len(discountColumns))
			}
			rules[i][column] = value
		}
	}
	indexes := make([]int, 0, len(rules))
	for i := range rules {
		indexes = append(indexes, i)
	}
	slices.Sort(indexes)

	result := make(map[string][]json.RawMessage, len(discountColumns))
	var replaced int64
	for _, i := range indexes {
		rule := rules[i]
		if rawString(rule["incentive_program"]) == discountProgramOrder && rawString(rule["type"]) == discountTypePercent {
			replaced++
			continue
		}
		for _, column := range discountColumns {
			value := rule[column]
			if value == nil {
				value = json.RawMessage(`""`)
			}
			result[column] = append(result[column], value)
		}
	}

	var groups []string
	byGroup := make(map[string][]*entity.OrderDiscount)
	for _, discount := range discounts {
		if _, ok := byGroup[discount.Group]; !ok {
			groups = append(groups, discount.Group)
		}
		byGroup[discount.Group] = append(byGroup[discount.Group], discount)
	}
	for _, group := range groups {
		thresholds := byGroup[group]
		slices.SortFunc(thresholds, (*entity.OrderDiscount).CompareFromSum)
		for i, threshold := range thresholds {
			toSum := entity.OrderDiscountMaxSum
			if i+1 < len(thresholds) {
				toSum = thresholds[i+1].FromSum
			}
			row := []string{discountProgramOrder, threshold.FromSum, toSum, threshold.Percent, discountTypePercent, group}
			for c, column := range discountColumns {
				result[column] = append(result[column], json.RawMessage(strconv.Quote(row[c])))
			}
		}
	}

	encoded := make(map[string]string, len(discountColumns))
	for _, column := range discountColumns {
		b, err := json.Marshal(result[column])
		if err != nil {
			return nil, 0, fmt.Errorf("encode %s: %w", column, err)
		}
		encoded[column] = string(b)
	}
	return encoded, replaced, nil
}

// decodePhpArray reads a PHP json_encode result: a list, or an object with numeric keys
// when the array has gaps (a rule was removed in the admin form).
func decodePhpArray(value string) (map[int]json.RawMessage, error) {
	result := make(map[int]json.RawMessage)
	value = strings.TrimSpace(value)
	if value == "" {
		return result, nil
	}
	if strings.HasPrefix(value, "{") {
		if err := json.Unmarshal([]byte(value), &result); err != nil {
			return nil, err
		}
		return result, nil
	}
	var list []json.RawMessage
	if err := json.Unmarshal([]byte(value), &list); err != nil {
		return nil, err
	}
	for i, item := range list {
		result[i] = item
	}
	return result, nil
}

func rawString(raw json.RawMessage) string {
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	return value
}

// SyncGroupPrices replaces the cart sum thresholds of customer group prices, stored as one
// setting. An unknown customer group rejects the whole set.
func (s *MySql) SyncGroupPrices(prices []*entity.GroupPrice) (*entity.SyncResult, error) {
	groups, err := s.customerGroups()
	if err != nil {
		return nil, fmt.Errorf("read customer groups: %w", err)
	}
	for _, price := range prices {
		id, err := strconv.Atoi(price.Group)
		if err != nil || !groups[id] {
			return nil, fmt.Errorf("customer group %s not found", price.Group)
		}
	}
	value, err := groupPriceValue(prices)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	settings, err := s.lockSettings(tx, groupPriceSetting)
	if err != nil {
		return nil, fmt.Errorf("read settings: %w", err)
	}

	// the table may be MyISAM, where the lock above does nothing: the check for a missing row
	// is part of the insert, so parallel requests do not create duplicates
	query := fmt.Sprintf("INSERT INTO `%ssetting` (`store_id`, `code`, `key`, `value`, `serialized`) "+
		"SELECT 0, ?, ?, ?, 1 FROM DUAL WHERE NOT EXISTS "+
		"(SELECT 1 FROM `%ssetting` WHERE `store_id` = 0 AND `code` = ? AND `key` = ?)", s.prefix, s.prefix)
	if _, err = tx.Exec(query, groupPriceSetting, groupPriceSetting, value, groupPriceSetting, groupPriceSetting); err != nil {
		return nil, fmt.Errorf("insert setting: %w", err)
	}
	query = fmt.Sprintf("UPDATE `%ssetting` SET `value` = ?, `serialized` = 1 "+
		"WHERE `store_id` = 0 AND `code` = ? AND `key` = ?", s.prefix)
	if _, err = tx.Exec(query, value, groupPriceSetting, groupPriceSetting); err != nil {
		return nil, fmt.Errorf("update setting: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	result := entity.NewSyncResult()
	result.Written = int64(len(prices))
	var previous map[string]json.RawMessage
	if json.Unmarshal([]byte(settings[groupPriceSetting]), &previous) == nil {
		result.Deleted = int64(len(previous))
	}
	return result, nil
}

// groupPriceValue builds the setting value: a JSON object "group number: sum".
func groupPriceValue(prices []*entity.GroupPrice) (string, error) {
	tiers := make(map[string]json.Number, len(prices))
	for _, price := range prices {
		sum := price.FromSum
		if strings.Contains(sum, ".") {
			sum = strings.TrimRight(strings.TrimRight(sum, "0"), ".")
		}
		tiers[price.Group] = json.Number(sum)
	}
	b, err := json.Marshal(tiers)
	if err != nil {
		return "", fmt.Errorf("encode %s: %w", groupPriceSetting, err)
	}
	return string(b), nil
}

// SyncProductDiscountLimits sets discount limits of the listed products; other products are
// not changed. Unknown product UIDs are skipped and reported. The last row of a repeated
// product wins. Written counts the products whose limit has changed.
func (s *MySql) SyncProductDiscountLimits(limits []*entity.ProductDiscountLimit) (*entity.SyncResult, error) {
	result := entity.NewSyncResult()

	var uids []string
	byUid := make(map[string]*string, len(limits))
	for _, item := range limits {
		if _, ok := byUid[item.ProductUid]; !ok {
			uids = append(uids, item.ProductUid)
		}
		byUid[item.ProductUid] = item.Limit
	}
	productIds, err := s.productIdsByUid(uids)
	if err != nil {
		return nil, fmt.Errorf("product search: %w", err)
	}

	var withoutLimit []interface{}
	byLimit := make(map[string][]interface{})
	for _, uid := range uids {
		productId, ok := productIds[uid]
		if !ok {
			result.SkippedProducts = append(result.SkippedProducts, uid)
			continue
		}
		if limit := byUid[uid]; limit == nil {
			withoutLimit = append(withoutLimit, productId)
		} else {
			byLimit[*limit] = append(byLimit[*limit], productId)
		}
	}
	if len(withoutLimit) == 0 && len(byLimit) == 0 {
		return result, nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	update := func(limit interface{}, products []interface{}) error {
		for _, chunk := range chunks(products) {
			query := fmt.Sprintf("UPDATE `%sproduct` SET discount_limit = ? WHERE product_id IN (%s)",
				s.prefix, placeholders(len(chunk)))
			res, err := tx.Exec(query, append([]interface{}{limit}, chunk...)...)
			if err != nil {
				return fmt.Errorf("update discount limits: %w", err)
			}
			result.Written += rowsAffected(res)
		}
		return nil
	}
	if err = update(nil, withoutLimit); err != nil {
		return nil, err
	}
	for limit, products := range byLimit {
		if err = update(limit, products); err != nil {
			return nil, err
		}
	}

	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return result, nil
}
