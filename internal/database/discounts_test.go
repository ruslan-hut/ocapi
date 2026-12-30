package database

import (
	"database/sql"
	"reflect"
	"testing"

	"ocapi/entity"
)

// orderedDiscounts is a request with two groups, thresholds out of order.
func orderedDiscounts() []*entity.OrderDiscount {
	return []*entity.OrderDiscount{
		{Group: "all", Percent: "5.00", FromSum: "10000.00"},
		{Group: "3", Percent: "7.00", FromSum: "5000.00"},
		{Group: "all", Percent: "3.00", FromSum: "3000.00"},
	}
}

// orderedDiscountsWant are the arrays orderedDiscounts gives on an empty rule list.
var orderedDiscountsWant = map[string]string{
	"incentive_program": `["summ_current_order","summ_current_order","summ_current_order"]`,
	"from_summ":         `["3000.00","10000.00","5000.00"]`,
	"to_summ":           `["10000.00","99999999999","99999999999"]`,
	"value":             `["3.00","5.00","7.00"]`,
	"type":              `["precent","precent","precent"]`,
	"customer_group":    `["all","all","3"]`,
}

func TestMergeOrderDiscounts(t *testing.T) {
	one := []*entity.OrderDiscount{{Group: "guests", Percent: "4", FromSum: "0"}}
	cases := []struct {
		name         string
		current      map[string]string
		discounts    []*entity.OrderDiscount
		want         map[string]string
		wantReplaced int64
		wantErr      bool
	}{
		{name: "two groups, sorted bounds", discounts: orderedDiscounts(), want: orderedDiscountsWant},
		{name: "repeat gives the same", current: orderedDiscountsWant, discounts: orderedDiscounts(), want: orderedDiscountsWant, wantReplaced: 3},
		{
			name: "accumulation and fixed_summ are kept",
			current: map[string]string{
				"incentive_program": `["summ_current_order","accumulation","summ_current_order"]`,
				"from_summ":         `["1000","500","700"]`,
				"to_summ":           `["2000","900","800"]`,
				"value":             `["1","2","50"]`,
				"type":              `["precent","precent","fixed_summ"]`,
				"customer_group":    `["all","3","3"]`,
			},
			discounts: one,
			want: map[string]string{
				"incentive_program": `["accumulation","summ_current_order","summ_current_order"]`,
				"from_summ":         `["500","700","0"]`,
				"to_summ":           `["900","800","99999999999"]`,
				"value":             `["2","50","4"]`,
				"type":              `["precent","fixed_summ","precent"]`,
				"customer_group":    `["3","3","guests"]`,
			},
			wantReplaced: 1,
		},
		{
			name: "arrays with gaps",
			current: map[string]string{
				"incentive_program": `{"0":"summ_current_order","10":"accumulation","2":"accumulation"}`,
				"from_summ":         `{"0":"1","10":"3","2":"2"}`,
				"to_summ":           `{"0":"1","10":"3","2":"2"}`,
				"value":             `{"0":"1","10":"3","2":"2"}`,
				"type":              `{"0":"precent","10":"precent","2":"precent"}`,
				"customer_group":    `{"0":"1","10":"3","2":"2"}`,
			},
			discounts: one,
			want: map[string]string{
				"incentive_program": `["accumulation","accumulation","summ_current_order"]`,
				"from_summ":         `["2","3","0"]`,
				"to_summ":           `["2","3","99999999999"]`,
				"value":             `["2","3","4"]`,
				"type":              `["precent","precent","precent"]`,
				"customer_group":    `["2","3","guests"]`,
			},
			wantReplaced: 1,
		},
		{name: "unreadable setting", current: map[string]string{"value": `a:1:{i:0;s:1:"3";}`}, discounts: one, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, replaced, err := mergeOrderDiscounts(tc.current, tc.discounts)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if !reflect.DeepEqual(got, tc.want) || replaced != tc.wantReplaced {
				t.Fatalf("got %v replaced %d, want %v replaced %d", got, replaced, tc.want, tc.wantReplaced)
			}
		})
	}
}

func TestDiscountKeyPrefix(t *testing.T) {
	cases := []struct {
		name     string
		settings map[string]string
		want     string
		wantErr  bool
	}{
		{name: "plain", settings: map[string]string{"value": "[]", "total_discount_status": "1"}},
		{name: "prefixed", settings: map[string]string{"total_discount_value": "[]"}, want: "total_discount_"},
		{name: "module without rules", settings: map[string]string{"total_discount_status": "1"}, want: "total_discount_"},
		{name: "both", settings: map[string]string{"value": "[]", "total_discount_value": "[]"}, wantErr: true},
		{name: "no settings", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := discountKeyPrefix(tc.settings)
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("got %q, %v; want %q, error %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

type settingRow struct {
	value      string
	serialized int
}

func discountSettings(t *testing.T, s *MySql) map[string]settingRow {
	t.Helper()
	rows, err := s.db.Query("SELECT CONCAT(store_id, '/', code, '/', `key`), value, serialized FROM octest_setting")
	if err != nil {
		t.Fatalf("read settings: %v", err)
	}
	defer rows.Close()
	state := make(map[string]settingRow)
	for rows.Next() {
		var key string
		var row settingRow
		if err = rows.Scan(&key, &row.value, &row.serialized); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if _, ok := state[key]; ok {
			t.Fatalf("setting %s is duplicated", key)
		}
		state[key] = row
	}
	return state
}

func TestSyncOrderDiscounts(t *testing.T) {
	cases := []struct {
		name    string
		seed    []string
		prefix  string
		wantErr bool
	}{
		{
			name:   "prefixed keys, missing arrays are added",
			seed:   []string{"INSERT INTO octest_setting (store_id, code, `key`, value, serialized) VALUES (0, 'total_discount', 'total_discount_value', '[]', 1)"},
			prefix: "total_discount_",
		},
		{
			name: "plain keys",
			seed: []string{"INSERT INTO octest_setting (store_id, code, `key`, value, serialized) VALUES " +
				"(0, 'total_discount', 'incentive_program', '[\"summ_current_order\"]', 1), (0, 'total_discount', 'from_summ', '[\"1\"]', 1), " +
				"(0, 'total_discount', 'to_summ', '[\"2\"]', 1), (0, 'total_discount', 'value', '[\"3\"]', 1), " +
				"(0, 'total_discount', 'type', '[\"precent\"]', 1), (0, 'total_discount', 'customer_group', '[\"all\"]', 1)"},
		},
		{name: "module is not configured", wantErr: true},
		{
			name:    "unreadable array changes nothing",
			seed:    []string{"INSERT INTO octest_setting (store_id, code, `key`, value, serialized) VALUES (0, 'total_discount', 'total_discount_value', 'broken', 1)"},
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testMySql(t)
			drop := func() { _, _ = s.db.Exec("DROP TABLE IF EXISTS octest_setting") }
			drop()
			t.Cleanup(drop)
			exec(t, s,
				"CREATE TABLE octest_setting (setting_id INT NOT NULL AUTO_INCREMENT PRIMARY KEY, store_id INT NOT NULL DEFAULT 0, "+
					"code VARCHAR(128) NOT NULL, `key` VARCHAR(128) NOT NULL, value TEXT NOT NULL, serialized TINYINT(1) NOT NULL) ENGINE=InnoDB",
				"INSERT INTO octest_setting (store_id, code, `key`, value, serialized) VALUES "+
					"(1, 'total_discount', 'total_discount_value', '[\"9\"]', 1), (0, 'config', 'value', 'x', 0)")
			exec(t, s, tc.seed...)
			want := discountSettings(t, s)

			for range 2 {
				_, err := s.SyncOrderDiscounts(orderedDiscounts())
				if (err != nil) != tc.wantErr {
					t.Fatalf("err = %v, want error %v", err, tc.wantErr)
				}
				if !tc.wantErr {
					for column, value := range orderedDiscountsWant {
						want["0/total_discount/"+tc.prefix+column] = settingRow{value: value, serialized: 1}
					}
				}
				if got := discountSettings(t, s); !reflect.DeepEqual(got, want) {
					t.Fatalf("settings = %v, want %v", got, want)
				}
			}
		})
	}
}

func TestGroupPriceValue(t *testing.T) {
	cases := []struct {
		name   string
		prices []*entity.GroupPrice
		want   string
	}{
		{name: "whole sums", prices: []*entity.GroupPrice{{Group: "25", FromSum: "7000"}, {Group: "26", FromSum: "10000"}}, want: `{"25":7000,"26":10000}`},
		{name: "zero decimals are dropped", prices: []*entity.GroupPrice{{Group: "26", FromSum: "10000.00"}, {Group: "25", FromSum: "7000.0000"}}, want: `{"25":7000,"26":10000}`},
		{name: "decimals are kept", prices: []*entity.GroupPrice{{Group: "25", FromSum: "7000.50"}, {Group: "26", FromSum: "0.0001"}}, want: `{"25":7000.5,"26":0.0001}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := groupPriceValue(tc.prices)
			if err != nil {
				t.Fatalf("value: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestSyncGroupPrices(t *testing.T) {
	const seedSetting = "INSERT INTO octest_setting (store_id, code, `key`, value, serialized) VALUES (0, 'sum_price_tiers', 'sum_price_tiers', "
	valid := []*entity.GroupPrice{{Group: "26", FromSum: "10000.00"}, {Group: "25", FromSum: "7000.00"}}
	cases := []struct {
		name        string
		seed        []string
		prices      []*entity.GroupPrice
		wantDeleted int64
		wantErr     bool
	}{
		{name: "no setting yet", prices: valid},
		{name: "set is replaced", seed: []string{seedSetting + `'{"3":500,"25":1,"26":2}', 1)`}, prices: valid, wantDeleted: 3},
		{name: "unreadable value is replaced", seed: []string{seedSetting + `'broken', 0)`}, prices: valid},
		{
			name:    "unknown group changes nothing",
			seed:    []string{seedSetting + `'{"25":1}', 1)`},
			prices:  []*entity.GroupPrice{{Group: "25", FromSum: "7000"}, {Group: "99", FromSum: "10000"}},
			wantErr: true,
		},
	}
	for _, engine := range []string{"InnoDB", "MyISAM"} {
		for _, tc := range cases {
			t.Run(engine+" "+tc.name, func(t *testing.T) {
				s := testMySql(t)
				drop := func() { _, _ = s.db.Exec("DROP TABLE IF EXISTS octest_setting, octest_customer_group") }
				drop()
				t.Cleanup(drop)
				exec(t, s,
					"CREATE TABLE octest_customer_group (customer_group_id INT NOT NULL PRIMARY KEY)",
					"INSERT INTO octest_customer_group VALUES (3), (25), (26)",
					"CREATE TABLE octest_setting (setting_id INT NOT NULL AUTO_INCREMENT PRIMARY KEY, store_id INT NOT NULL DEFAULT 0, "+
						"code VARCHAR(128) NOT NULL, `key` VARCHAR(128) NOT NULL, value TEXT NOT NULL, serialized TINYINT(1) NOT NULL) ENGINE="+engine,
					"INSERT INTO octest_setting (store_id, code, `key`, value, serialized) VALUES "+
						`(1, 'sum_price_tiers', 'sum_price_tiers', '{"25":9}', 1), `+
						`(0, 'total_discount', 'total_discount_value', '["3"]', 1), (0, 'config', 'sum_price_tiers', 'x', 0)`)
				exec(t, s, tc.seed...)
				want := discountSettings(t, s)
				if !tc.wantErr {
					want["0/sum_price_tiers/sum_price_tiers"] = settingRow{value: `{"25":7000,"26":10000}`, serialized: 1}
				}

				wantDeleted := tc.wantDeleted
				for range 2 {
					result, err := s.SyncGroupPrices(tc.prices)
					if (err != nil) != tc.wantErr {
						t.Fatalf("err = %v, want error %v", err, tc.wantErr)
					}
					if got := discountSettings(t, s); !reflect.DeepEqual(got, want) {
						t.Fatalf("settings = %v, want %v", got, want)
					}
					if tc.wantErr {
						continue
					}
					if result.Written != 2 || result.Deleted != wantDeleted {
						t.Fatalf("result = %+v, want written 2 deleted %d", result, wantDeleted)
					}
					wantDeleted = 2
				}
			})
		}
	}
}

func TestSyncProductDiscountLimits(t *testing.T) {
	s := testMySql(t)
	drop := func() { _, _ = s.db.Exec("DROP TABLE IF EXISTS octest_product") }
	drop()
	t.Cleanup(drop)
	exec(t, s,
		"CREATE TABLE octest_product (product_id INT NOT NULL PRIMARY KEY, product_uid VARCHAR(64) NOT NULL)",
		"INSERT INTO octest_product VALUES (1, 'a'), (2, 'b'), (3, 'c')")
	for range 2 {
		if err := s.addColumnIfNotExists("product", "discount_limit", "DECIMAL(5,2) NULL DEFAULT NULL"); err != nil {
			t.Fatalf("add column: %v", err)
		}
	}

	str := func(v string) *string { return &v }
	null := sql.NullString{}
	val := func(v string) sql.NullString { return sql.NullString{String: v, Valid: true} }

	// steps run on the same table one after another
	steps := []struct {
		name        string
		limits      []*entity.ProductDiscountLimit
		wantWritten int64
		wantSkipped []string
		want        map[int]sql.NullString
	}{
		{name: "new column is null", wantSkipped: []string{}, want: map[int]sql.NullString{1: null, 2: null, 3: null}},
		{
			name:        "value, zero and unknown product",
			limits:      []*entity.ProductDiscountLimit{{ProductUid: "a", Limit: str("5.00")}, {ProductUid: "x", Limit: str("5.00")}, {ProductUid: "b", Limit: str("0")}},
			wantWritten: 2, wantSkipped: []string{"x"},
			want: map[int]sql.NullString{1: val("5.00"), 2: val("0.00"), 3: null},
		},
		{
			name:        "repeat changes nothing",
			limits:      []*entity.ProductDiscountLimit{{ProductUid: "a", Limit: str("5.00")}, {ProductUid: "b", Limit: str("0")}},
			wantSkipped: []string{},
			want:        map[int]sql.NullString{1: val("5.00"), 2: val("0.00"), 3: null},
		},
		{
			name:        "null removes the limit, other products are kept",
			limits:      []*entity.ProductDiscountLimit{{ProductUid: "b"}},
			wantWritten: 1, wantSkipped: []string{},
			want: map[int]sql.NullString{1: val("5.00"), 2: null, 3: null},
		},
	}
	for _, tc := range steps {
		t.Run(tc.name, func(t *testing.T) {
			result, err := s.SyncProductDiscountLimits(tc.limits)
			if err != nil {
				t.Fatalf("sync: %v", err)
			}
			if result.Written != tc.wantWritten || !reflect.DeepEqual(result.SkippedProducts, tc.wantSkipped) {
				t.Fatalf("result = %+v, want written %d skipped %v", result, tc.wantWritten, tc.wantSkipped)
			}
			rows, err := s.db.Query("SELECT product_id, discount_limit FROM octest_product")
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			defer rows.Close()
			got := make(map[int]sql.NullString)
			for rows.Next() {
				var id int
				var limit sql.NullString
				if err = rows.Scan(&id, &limit); err != nil {
					t.Fatalf("scan: %v", err)
				}
				got[id] = limit
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("limits = %v, want %v", got, tc.want)
			}
		})
	}
}
