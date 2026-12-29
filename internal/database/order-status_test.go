package database

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ocapi/impl/core"
	"ocapi/internal/config"
	"ocapi/internal/http-server/handlers/order"
)

const statusTestModified = "2026-01-02 03:04:05"

// statusMySql adds to testMySql the columns and the history table a status change writes.
func statusMySql(t *testing.T, conf config.OrderStatus) *MySql {
	t.Helper()
	s := testMySql(t)
	s.orderStatus = conf
	t.Cleanup(func() { _, _ = s.db.Exec("DROP TABLE IF EXISTS octest_order_history") })
	for _, q := range []string{
		"ALTER TABLE octest_order ADD order_status_id INT NOT NULL DEFAULT 0, ADD date_modified DATETIME NOT NULL",
		"DROP TABLE IF EXISTS octest_order_history",
		`CREATE TABLE octest_order_history (
			order_history_id INT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			order_id INT NOT NULL,
			order_status_id INT NOT NULL,
			notify TINYINT NOT NULL DEFAULT 0,
			comment TEXT NOT NULL,
			date_added DATETIME NOT NULL)`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatalf("schema: %v", err)
		}
	}
	return s
}

// TestChangeOrderStatus sends status packets through the HTTP handler and core to the
// database, as 1C does.
func TestChangeOrderStatus(t *testing.T) {
	com := config.OrderStatus{Withdrawal: 29, AfterWithdrawal: []int{7}}
	type orderCase struct {
		current, sent, want int
	}
	cases := []struct {
		name     string
		conf     config.OrderStatus
		orders   []orderCase
		wantWarn []int // order ids
	}{
		{name: "withdrawn keeps status", conf: com, orders: []orderCase{{29, 5, 29}}, wantWarn: []int{1}},
		{name: "allowed after withdrawal", conf: com, orders: []orderCase{{29, 7, 7}}},
		{name: "withdrawal repeated", conf: com, orders: []orderCase{{29, 29, 29}}},
		{name: "ordinary order", conf: com, orders: []orderCase{{2, 5, 5}}},
		{name: "ordinary status repeated", conf: com, orders: []orderCase{{5, 5, 5}}},
		{name: "into withdrawal", conf: com, orders: []orderCase{{2, 29, 29}}},
		{name: "no block", orders: []orderCase{{29, 5, 5}}},
		{name: "nothing allowed", conf: config.OrderStatus{Withdrawal: 29}, orders: []orderCase{{29, 7, 29}}, wantWarn: []int{1}},
		{name: "batch goes on", conf: com, orders: []orderCase{{29, 5, 29}, {2, 5, 5}}, wantWarn: []int{1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := statusMySql(t, tc.conf)
			var data []map[string]any
			for i, o := range tc.orders {
				if _, err := s.db.Exec("INSERT INTO octest_order (order_id, order_status_id, date_modified) VALUES (?, ?, ?)",
					i+1, o.current, statusTestModified); err != nil {
					t.Fatalf("insert: %v", err)
				}
				data = append(data, map[string]any{"order_id": i + 1, "order_status_id": o.sent, "comment": "1C"})
			}

			var logs bytes.Buffer
			log := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelWarn}))
			c := core.New(log)
			c.SetRepository(s)
			body, err := json.Marshal(map[string]any{"data": data})
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/v1/order", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			order.ChangeStatus(log, c)(rec, req)

			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"success":true`) {
				t.Fatalf("response = %d %s", rec.Code, rec.Body)
			}

			for i, o := range tc.orders {
				var status, history int
				var untouched bool
				if err := s.db.QueryRow(`SELECT order_status_id, date_modified = ?,
					(SELECT COUNT(*) FROM octest_order_history h WHERE h.order_id = o.order_id AND h.order_status_id = ?)
					FROM octest_order o WHERE order_id = ?`, statusTestModified, o.sent, i+1).Scan(&status, &untouched, &history); err != nil {
					t.Fatalf("read: %v", err)
				}
				wantHistory := 0
				if o.want != o.current {
					wantHistory = 1
				}
				if status != o.want || untouched != (wantHistory == 0) || history != wantHistory {
					t.Errorf("order %d: status = %d, date_modified untouched = %v, history = %d; want status %d, history %d",
						i+1, status, untouched, history, o.want, wantHistory)
				}
			}

			if got := strings.Count(logs.String(), "\n"); got != len(tc.wantWarn) {
				t.Fatalf("log lines = %d, want %d: %s", got, len(tc.wantWarn), logs.String())
			}
			for _, id := range tc.wantWarn {
				want := fmt.Sprintf(`"order_id":%d,"order_status_id":%d`, id, tc.orders[id-1].sent)
				if !strings.Contains(logs.String(), `"level":"WARN"`) || !strings.Contains(logs.String(), want) {
					t.Errorf("log = %s, want WARN with %s", logs.String(), want)
				}
			}
		})
	}
}
