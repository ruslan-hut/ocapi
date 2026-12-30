package discount

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ocapi/entity"
)

type fakeCore struct {
	called bool
}

func (f *fakeCore) SyncOrderDiscounts(_ []*entity.OrderDiscount) (*entity.SyncResult, error) {
	f.called = true
	return entity.NewSyncResult(), nil
}

func (f *fakeCore) SyncGroupPrices(_ []*entity.GroupPrice) (*entity.SyncResult, error) {
	f.called = true
	return entity.NewSyncResult(), nil
}

// TestSyncGroupPrice checks that an invalid set answers 400 and never reaches the core.
func TestSyncGroupPrice(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cases := []struct {
		name     string
		body     string
		wantCode int
	}{
		{name: "valid", body: `{"data":[{"group":"25","from_sum":"7000.00"}]}`, wantCode: 200},
		{name: "empty set", body: `{"data":[]}`, wantCode: 400},
		{name: "zero sum", body: `{"data":[{"group":"25","from_sum":"0"}]}`, wantCode: 400},
		{name: "sum is a number", body: `{"data":[{"group":"25","from_sum":7000}]}`, wantCode: 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fc := &fakeCore{}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/discount/group-price/sync", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			SyncGroupPrice(log, fc).ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("code = %d, want %d; body %s", rec.Code, tc.wantCode, rec.Body)
			}
			if fc.called != (tc.wantCode == 200) {
				t.Fatalf("core called = %v", fc.called)
			}
		})
	}
}

// TestSyncOrder checks that an invalid set answers 400 and never reaches the core.
func TestSyncOrder(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cases := []struct {
		name     string
		body     string
		wantCode int
	}{
		{name: "valid", body: `{"data":[{"group":"all","percent":"3.00","from_sum":"3000.00"}]}`, wantCode: 200},
		{name: "empty set", body: `{"data":[]}`, wantCode: 400},
		{name: "percent out of range", body: `{"data":[{"group":"all","percent":"101","from_sum":"3000.00"}]}`, wantCode: 400},
		{name: "percent is a number", body: `{"data":[{"group":"all","percent":3,"from_sum":"3000.00"}]}`, wantCode: 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fc := &fakeCore{}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/discount/order/sync", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			SyncOrder(log, fc).ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("code = %d, want %d; body %s", rec.Code, tc.wantCode, rec.Body)
			}
			if fc.called != (tc.wantCode == 200) {
				t.Fatalf("core called = %v", fc.called)
			}
		})
	}
}
