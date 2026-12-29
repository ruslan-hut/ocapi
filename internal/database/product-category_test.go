package database

import (
	"reflect"
	"testing"
)

type categoryRow struct {
	uid  string
	main int
}

func TestSetProductCategories(t *testing.T) {
	const withMain, withoutMain = ", main_category TINYINT(1) NOT NULL DEFAULT 0", ""
	old := []categoryRow{{"old1", 0}, {"old2", 0}}

	cases := []struct {
		name       string
		mainColumn string
		seed       []string
		categories []string
		want       []categoryRow
		wantErr    bool
	}{
		{name: "one category", mainColumn: withMain, categories: []string{"a"}, want: []categoryRow{{"a", 1}}},
		{name: "first of three is main", mainColumn: withMain, categories: []string{"c", "a", "b"},
			want: []categoryRow{{"a", 0}, {"b", 0}, {"c", 1}}},
		{name: "repeat", mainColumn: withMain, categories: []string{"b", "a", "b", "a"}, want: []categoryRow{{"a", 0}, {"b", 1}}},
		{name: "empty uid is skipped", mainColumn: withMain, categories: []string{"", "b", "", "a"}, want: []categoryRow{{"a", 0}, {"b", 1}}},
		{name: "unknown category is created", mainColumn: withMain, categories: []string{"new", "a"}, want: []categoryRow{{"a", 0}, {"new", 1}}},
		{name: "nil keeps categories", mainColumn: withMain, want: old},
		{name: "empty array keeps categories", mainColumn: withMain, categories: []string{}, want: old},
		{name: "only empty uids keep categories", mainColumn: withMain, categories: []string{"", ""}, want: old},
		{
			name: "failed insert keeps categories", mainColumn: withMain,
			seed: []string{"CREATE TRIGGER octest_fail BEFORE INSERT ON octest_product_to_category FOR EACH ROW " +
				"BEGIN IF NEW.category_id = 2 THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'test failure'; END IF; END"},
			categories: []string{"a", "b"}, want: old, wantErr: true,
		},
		{name: "no main_category column", mainColumn: withoutMain, categories: []string{"c", "a", "c"},
			want: []categoryRow{{"a", 0}, {"c", 0}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testMySql(t)
			drop := func() {
				_, _ = s.db.Exec("DROP TABLE IF EXISTS octest_product_to_category, octest_category, octest_category_to_store")
			}
			drop()
			t.Cleanup(drop)
			exec(t, s,
				"CREATE TABLE octest_category (category_id INT NOT NULL AUTO_INCREMENT PRIMARY KEY, category_uid VARCHAR(64) NOT NULL, "+
					"date_added DATETIME NOT NULL, date_modified DATETIME NOT NULL) ENGINE=InnoDB",
				"CREATE TABLE octest_category_to_store (category_id INT NOT NULL, store_id INT NOT NULL, PRIMARY KEY (category_id, store_id))",
				"CREATE TABLE octest_product_to_category (product_id INT NOT NULL, category_id INT NOT NULL"+tc.mainColumn+
					", PRIMARY KEY (product_id, category_id)) ENGINE=InnoDB",
				"INSERT INTO octest_category VALUES (1, 'a', NOW(), NOW()), (2, 'b', NOW(), NOW()), (3, 'c', NOW(), NOW()), "+
					"(4, 'old1', NOW(), NOW()), (5, 'old2', NOW(), NOW())",
				"INSERT INTO octest_product_to_category (product_id, category_id) VALUES (1, 4), (1, 5), (2, 4)")
			exec(t, s, tc.seed...)
			if err := s.detectMainCategory(); err != nil {
				t.Fatalf("detect: %v", err)
			}
			if s.mainCategory != (tc.mainColumn != "") {
				t.Fatalf("mainCategory = %v", s.mainCategory)
			}

			if err := s.setProductCategories(1, tc.categories); (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if got := productCategories(t, s, 1); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("categories = %v, want %v", got, tc.want)
			}
			if got := productCategories(t, s, 2); !reflect.DeepEqual(got, []categoryRow{{"old1", 0}}) {
				t.Errorf("other product = %v", got)
			}
		})
	}
}

// productCategories reads the categories of a product ordered by UID; a UID missing from
// the category table reads as "?".
func productCategories(t *testing.T, s *MySql, productId int64) []categoryRow {
	t.Helper()
	main := "0"
	if s.mainCategory {
		main = "pc.main_category"
	}
	rows, err := s.db.Query("SELECT COALESCE(c.category_uid, '?') uid, "+main+" FROM octest_product_to_category pc "+
		"LEFT JOIN octest_category c ON c.category_id = pc.category_id WHERE pc.product_id = ? ORDER BY uid", productId)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	defer rows.Close()
	var got []categoryRow
	for rows.Next() {
		var row categoryRow
		if err = rows.Scan(&row.uid, &row.main); err != nil {
			t.Fatalf("scan: %v", err)
		}
		got = append(got, row)
	}
	if err = rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	return got
}
