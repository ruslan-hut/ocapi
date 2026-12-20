package database

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"ocapi/entity"
)

var mergeTestTables = []string{
	"octest_customer", "octest_customer_group", "octest_order", "octest_address", "octest_customer_wishlist",
	"octest_customer_reward", "octest_customer_ip", "octest_customer_product_special", "octest_customer_online",
}

// mergeFixture creates a minimal OpenCart customer schema under the "octest_" prefix.
// Telephone 671234567 has accounts 1, 2, 3 in different formats and groups:
// 1 ordered in 2025, 2 ordered in 2026, 3 never ordered. Account 4 has another phone.
func mergeFixture(t *testing.T) *MySql {
	t.Helper()
	s := testMySql(t)
	drop := func() {
		for _, table := range mergeTestTables {
			_, _ = s.db.Exec("DROP TABLE IF EXISTS " + table)
		}
	}
	drop()
	t.Cleanup(drop)

	exec(t, s,
		`CREATE TABLE octest_customer (customer_id INT NOT NULL PRIMARY KEY, customer_group_id INT NOT NULL,
			firstname VARCHAR(32) NOT NULL DEFAULT '', lastname VARCHAR(32) NOT NULL DEFAULT '',
			email VARCHAR(96) NOT NULL DEFAULT '', telephone VARCHAR(32) NOT NULL DEFAULT '',
			address_id INT NOT NULL DEFAULT 0, status TINYINT NOT NULL DEFAULT 1)`,
		`CREATE TABLE octest_customer_group (customer_group_id INT NOT NULL PRIMARY KEY)`,
		`INSERT INTO octest_customer_group VALUES (1), (2), (3), (5), (7)`,
		`CREATE TABLE octest_order (order_id INT NOT NULL PRIMARY KEY, customer_id INT NOT NULL,
			order_status_id INT NOT NULL, date_added DATETIME NOT NULL)`,
		`CREATE TABLE octest_address (address_id INT NOT NULL PRIMARY KEY, customer_id INT NOT NULL)`,
		`CREATE TABLE octest_customer_wishlist (customer_id INT NOT NULL, product_id INT NOT NULL,
			PRIMARY KEY (customer_id, product_id))`,
		`CREATE TABLE octest_customer_reward (customer_reward_id INT NOT NULL PRIMARY KEY, customer_id INT NOT NULL)`,
		`CREATE TABLE octest_customer_ip (customer_ip_id INT NOT NULL PRIMARY KEY, customer_id INT NOT NULL,
			date_added DATETIME NOT NULL)`,
		`CREATE TABLE octest_customer_product_special (customer_id INT NOT NULL, product_id INT NOT NULL)`,
		`CREATE TABLE octest_customer_online (ip VARCHAR(40) NOT NULL PRIMARY KEY, customer_id INT NOT NULL)`,

		`INSERT INTO octest_customer (customer_id, customer_group_id, telephone, address_id, status) VALUES
			(1, 1, '+380671234567', 11, 1),
			(2, 2, '0671234567', 0, 1),
			(3, 3, '(067) 123 45 67', 0, 1),
			(4, 1, '+380509999999', 0, 1)`,
		`INSERT INTO octest_order VALUES
			(101, 1, 5, '2025-05-01 10:00:00'),
			(102, 2, 5, '2026-12-01 10:00:00'),
			(103, 3, 0, '2026-12-19 10:00:00'),
			(104, 4, 5, '2026-12-19 10:00:00')`,
		`INSERT INTO octest_address VALUES (11, 1), (31, 3)`,
		`INSERT INTO octest_customer_wishlist VALUES (1, 500), (2, 500), (3, 600)`,
		`INSERT INTO octest_customer_reward VALUES (1, 1)`,
		`INSERT INTO octest_customer_product_special VALUES (3, 700), (3, 800), (2, 800)`,
		`INSERT INTO octest_customer_online VALUES ('10.0.0.1', 3)`,
	)
	return s
}

func exec(t *testing.T, s *MySql, queries ...string) {
	t.Helper()
	for _, q := range queries {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

type customerRow struct {
	group, status int
	addressId     int64
}

func customerState(t *testing.T, s *MySql) map[int64]customerRow {
	t.Helper()
	rows, err := s.db.Query("SELECT customer_id, customer_group_id, status, address_id FROM octest_customer")
	if err != nil {
		t.Fatalf("read customers: %v", err)
	}
	defer rows.Close()
	state := make(map[int64]customerRow)
	for rows.Next() {
		var id int64
		var r customerRow
		if err = rows.Scan(&id, &r.group, &r.status, &r.addressId); err != nil {
			t.Fatalf("scan: %v", err)
		}
		state[id] = r
	}
	return state
}

func owners(t *testing.T, s *MySql, query string) []int64 {
	t.Helper()
	rows, err := s.db.Query(query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			t.Fatalf("scan: %v", err)
		}
		ids = append(ids, id)
	}
	return ids
}

func TestMergeCustomers(t *testing.T) {
	cases := []struct {
		name         string
		prepare      []string
		item         entity.CustomerMerge
		wantMain     int64
		wantDisabled []int64
	}{
		{
			name:         "latest placed order wins",
			item:         entity.CustomerMerge{Telephone: "+38 (067) 123-45-67", CustomerGroupId: 7},
			wantMain:     2,
			wantDisabled: []int64{1, 3},
		},
		{
			name:         "requested customer id",
			item:         entity.CustomerMerge{Telephone: "0671234567", CustomerId: 3, CustomerGroupId: 7},
			wantMain:     3,
			wantDisabled: []int64{2, 1},
		},
		{
			name:         "requested id of another phone is ignored",
			item:         entity.CustomerMerge{Telephone: "671234567", CustomerId: 4, CustomerGroupId: 7},
			wantMain:     2,
			wantDisabled: []int64{1, 3},
		},
		{
			name:         "without orders an active account wins",
			prepare:      []string{"DELETE FROM octest_order", "UPDATE octest_customer SET status = 0 WHERE customer_id = 3"},
			item:         entity.CustomerMerge{Telephone: "+380 67 123 45 67", CustomerGroupId: 7},
			wantMain:     2,
			wantDisabled: []int64{1, 3},
		},
		{
			name: "without orders the latest login wins",
			prepare: []string{"DELETE FROM octest_order",
				"INSERT INTO octest_customer_ip VALUES (1, 1, '2026-12-10 10:00:00'), (2, 2, '2026-01-10 10:00:00')"},
			item:         entity.CustomerMerge{Telephone: "0671234567", CustomerGroupId: 7},
			wantMain:     1,
			wantDisabled: []int64{2, 3},
		},
		{
			name:         "without orders and logins the newest account wins",
			prepare:      []string{"DELETE FROM octest_order"},
			item:         entity.CustomerMerge{Telephone: "0671234567", CustomerGroupId: 7},
			wantMain:     3,
			wantDisabled: []int64{2, 1},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := mergeFixture(t)
			exec(t, s, tc.prepare...)

			results, err := s.MergeCustomers([]*entity.CustomerMerge{&tc.item}, false)
			if err != nil {
				t.Fatalf("merge: %v", err)
			}
			res := results[0]
			if res.Error != "" {
				t.Fatalf("result error: %s", res.Error)
			}
			if res.Telephone != "671234567" || res.CustomerId != tc.wantMain || !reflect.DeepEqual(res.Disabled, tc.wantDisabled) {
				t.Fatalf("result = %+v, want main %d disabled %v", res, tc.wantMain, tc.wantDisabled)
			}

			state := customerState(t, s)
			for id, row := range state {
				switch {
				case id == tc.wantMain:
					if row.group != 7 || row.status != 1 {
						t.Errorf("main %d = %+v, want group 7 status 1", id, row)
					}
				case slices.Contains(tc.wantDisabled, id):
					if row.status != 0 {
						t.Errorf("duplicate %d status = %d, want 0", id, row.status)
					}
				default:
					if row != (customerRow{group: 1, status: 1}) {
						t.Errorf("other customer %d changed: %+v", id, row)
					}
				}
			}

			for _, q := range []string{
				"SELECT DISTINCT customer_id FROM octest_order WHERE order_id <> 104",
				"SELECT DISTINCT customer_id FROM octest_address",
				"SELECT DISTINCT customer_id FROM octest_customer_wishlist",
				"SELECT DISTINCT customer_id FROM octest_customer_reward",
				"SELECT DISTINCT customer_id FROM octest_customer_product_special",
			} {
				got := owners(t, s, q)
				if len(got) > 0 && !reflect.DeepEqual(got, []int64{tc.wantMain}) {
					t.Errorf("%s = %v, want only %d", q, got, tc.wantMain)
				}
			}
			if got := owners(t, s, "SELECT product_id FROM octest_customer_product_special ORDER BY product_id"); !reflect.DeepEqual(got, []int64{700, 800}) {
				t.Errorf("personal price products = %v, want [700 800]: one account's rows per product", got)
			}
			if got := owners(t, s, "SELECT product_id FROM octest_customer_wishlist ORDER BY product_id"); !reflect.DeepEqual(got, []int64{500, 600}) {
				t.Errorf("wishlist products = %v, want [500 600]", got)
			}
			if got := owners(t, s, "SELECT customer_id FROM octest_customer_online"); !reflect.DeepEqual(got, []int64{3}) {
				t.Errorf("customer_online must stay as is: %v", got)
			}
			if addr := state[tc.wantMain].addressId; addr == 0 {
				t.Errorf("main address_id is empty")
			}
		})
	}
}

func TestMergeCustomersAddress(t *testing.T) {
	cases := []struct {
		name     string
		item     entity.CustomerMerge
		wantAddr int64
	}{
		{name: "own address kept", item: entity.CustomerMerge{Telephone: "0671234567", CustomerId: 1, CustomerGroupId: 2}, wantAddr: 11},
		{name: "default address of best duplicate", item: entity.CustomerMerge{Telephone: "0671234567", CustomerId: 2, CustomerGroupId: 2}, wantAddr: 11},
		{name: "newest moved address", item: entity.CustomerMerge{Telephone: "0671234567", CustomerId: 3, CustomerGroupId: 2}, wantAddr: 31},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := mergeFixture(t)
			if tc.item.CustomerId == 3 {
				exec(t, s, "UPDATE octest_customer SET address_id = 0 WHERE customer_id = 1")
			}
			if _, err := s.MergeCustomers([]*entity.CustomerMerge{&tc.item}, false); err != nil {
				t.Fatalf("merge: %v", err)
			}
			if got := customerState(t, s)[tc.item.CustomerId].addressId; got != tc.wantAddr {
				t.Fatalf("address_id = %d, want %d", got, tc.wantAddr)
			}
		})
	}
}

// TestMergeCustomersRepeat checks that a dry run writes nothing and reports what a merge
// moves, and that repeating a merge, in any phone format, changes nothing.
func TestMergeCustomersRepeat(t *testing.T) {
	s := mergeFixture(t)
	before := customerState(t, s)

	item := &entity.CustomerMerge{Telephone: "+380671234567", CustomerGroupId: 5}
	dry, err := s.MergeCustomers([]*entity.CustomerMerge{item}, true)
	if err != nil {
		t.Fatalf("dry run: %v", err)
	}
	if !reflect.DeepEqual(customerState(t, s), before) {
		t.Fatal("dry run changed customers")
	}
	if got := owners(t, s, "SELECT customer_id FROM octest_order WHERE order_id = 101"); !reflect.DeepEqual(got, []int64{1}) {
		t.Fatalf("dry run moved orders: %v", got)
	}
	wantMoved := map[string]int64{"order": 2, "address": 2, "customer_wishlist": 2, "customer_reward": 1, "customer_product_special": 2}
	if dry[0].CustomerId != 2 || !reflect.DeepEqual(dry[0].Moved, wantMoved) {
		t.Fatalf("dry run = %+v, want main 2 moved %v", dry[0], wantMoved)
	}
	if !reflect.DeepEqual(dry[0].Kept, map[string]int64{"customer_online": 1}) {
		t.Fatalf("dry run kept = %v", dry[0].Kept)
	}

	first, err := s.MergeCustomers([]*entity.CustomerMerge{item}, false)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	wantMoved["customer_wishlist"] = 1        // product 500 is already in the main wishlist
	wantMoved["customer_product_special"] = 1 // main has its own price of product 800
	if !reflect.DeepEqual(first[0].Moved, wantMoved) || !reflect.DeepEqual(first[0].Disabled, dry[0].Disabled) {
		t.Fatalf("merge = %+v, want moved %v disabled %v", first[0], wantMoved, dry[0].Disabled)
	}
	after := customerState(t, s)

	for _, phone := range []string{"+380671234567", "0671234567", "067 123 45 67", "(067)123-45-67"} {
		again, err := s.MergeCustomers([]*entity.CustomerMerge{{Telephone: phone, CustomerGroupId: 5}}, false)
		if err != nil {
			t.Fatalf("repeat %q: %v", phone, err)
		}
		if again[0].CustomerId != 2 || len(again[0].Moved) != 0 || !reflect.DeepEqual(sorted(again[0].Disabled), sorted(first[0].Disabled)) {
			t.Fatalf("repeat %q = %+v", phone, again[0])
		}
		if !reflect.DeepEqual(customerState(t, s), after) {
			t.Fatalf("repeat %q changed customers", phone)
		}
	}
}

func TestMergeCustomersErrors(t *testing.T) {
	s := mergeFixture(t)
	results, err := s.MergeCustomers([]*entity.CustomerMerge{
		{Telephone: "12-34", CustomerGroupId: 1},
		{Telephone: "+380 63 000 00 00", CustomerGroupId: 1},
		{Telephone: "+380509999999", CustomerGroupId: 3},
		{Telephone: "0671234567", CustomerGroupId: 99},
	}, false)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if !strings.Contains(results[0].Error, "fewer than 9") || !strings.Contains(results[1].Error, "no customer") {
		t.Fatalf("errors = %q, %q", results[0].Error, results[1].Error)
	}
	// a single account is still the main one: it gets the group, nothing is disabled
	if r := results[2]; r.Error != "" || r.CustomerId != 4 || len(r.Disabled) != 0 {
		t.Fatalf("single account = %+v", r)
	}
	if got := customerState(t, s)[4]; got.group != 3 || got.status != 1 {
		t.Fatalf("single account state = %+v", got)
	}
	if r := results[3]; !strings.Contains(r.Error, "group 99 not found") || r.CustomerId != 0 {
		t.Fatalf("unknown group = %+v", r)
	}
	if got := customerState(t, s)[1]; got.status != 1 {
		t.Fatalf("unknown group must change nothing: %+v", got)
	}
}

func TestCustomerDuplicates(t *testing.T) {
	s := mergeFixture(t)
	exec(t, s, "INSERT INTO octest_customer (customer_id, customer_group_id, telephone) VALUES (5, 1, '12345'), (6, 1, '12345')")

	list, err := s.CustomerDuplicates()
	if err != nil {
		t.Fatalf("duplicates: %v", err)
	}
	if len(list) != 1 || list[0].Telephone != "671234567" {
		t.Fatalf("duplicates = %+v, want one telephone 671234567", list)
	}
	got := make(map[int64]entity.DuplicateAccount)
	for _, a := range list[0].Customers {
		got[a.CustomerId] = *a
	}
	want := map[int64]struct {
		group, orders int
		last          string
	}{
		1: {1, 1, "2025-05-01 10:00:00"},
		2: {2, 1, "2026-12-01 10:00:00"},
		3: {3, 0, ""}, // order 103 has status 0: not placed
	}
	if len(got) != len(want) {
		t.Fatalf("accounts = %+v", got)
	}
	for id, w := range want {
		a := got[id]
		if a.CustomerGroupId != w.group || a.Orders != w.orders || a.LastOrder != w.last {
			t.Errorf("account %d = %+v, want %+v", id, a, w)
		}
	}
}

func sorted(ids []int64) []int64 {
	out := slices.Clone(ids)
	slices.Sort(out)
	return out
}
