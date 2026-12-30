package entity

import (
	"encoding/json"
	"testing"
)

// TestOrderDiscountSyncRequestBind checks which threshold sets are rejected.
func TestOrderDiscountSyncRequestBind(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "groups", body: `{"data":[{"group":"all","percent":"3.00","from_sum":"3000.00"},{"group":"guests","percent":"3","from_sum":"3000"},{"group":"26","percent":"3","from_sum":"3000"}]}`},
		{name: "percent bounds", body: `{"data":[{"group":"all","percent":"0","from_sum":"0"},{"group":"all","percent":"100.00","from_sum":"1"}]}`},
		{name: "no data", body: `{}`, wantErr: true},
		{name: "empty data", body: `{"data":[]}`, wantErr: true},
		{name: "null row", body: `{"data":[null]}`, wantErr: true},
		{name: "repeated pair", body: `{"data":[{"group":"all","percent":"3","from_sum":"3000"},{"group":"all","percent":"5","from_sum":"3000.00"}]}`, wantErr: true},
		{name: "percent above 100", body: `{"data":[{"group":"all","percent":"100.01","from_sum":"3000"}]}`, wantErr: true},
		{name: "negative percent", body: `{"data":[{"group":"all","percent":"-1","from_sum":"3000"}]}`, wantErr: true},
		{name: "missing percent", body: `{"data":[{"group":"all","from_sum":"3000"}]}`, wantErr: true},
		{name: "negative sum", body: `{"data":[{"group":"all","percent":"3","from_sum":"-1"}]}`, wantErr: true},
		{name: "sum at the upper bound", body: `{"data":[{"group":"all","percent":"3","from_sum":"99999999999"}]}`, wantErr: true},
		{name: "comma in sum", body: `{"data":[{"group":"all","percent":"3","from_sum":"3000,00"}]}`, wantErr: true},
		{name: "empty group", body: `{"data":[{"group":"","percent":"3","from_sum":"3000"}]}`, wantErr: true},
		{name: "unknown group", body: `{"data":[{"group":"vip","percent":"3","from_sum":"3000"}]}`, wantErr: true},
		{name: "group zero", body: `{"data":[{"group":"0","percent":"3","from_sum":"3000"}]}`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var req OrderDiscountSyncRequest
			if err := json.Unmarshal([]byte(tc.body), &req); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if err := req.Bind(nil); (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
		})
	}
}

// TestGroupPriceSyncRequestBind checks which group price sets are rejected.
func TestGroupPriceSyncRequestBind(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{name: "two groups", body: `{"data":[{"group":"25","from_sum":"7000.00"},{"group":"26","from_sum":"10000"}]}`},
		{name: "smallest sum", body: `{"data":[{"group":"25","from_sum":"0.0001"}]}`},
		{name: "no data", body: `{}`, wantErr: true},
		{name: "empty data", body: `{"data":[]}`, wantErr: true},
		{name: "null row", body: `{"data":[null]}`, wantErr: true},
		{name: "repeated group", body: `{"data":[{"group":"25","from_sum":"7000"},{"group":"25","from_sum":"10000"}]}`, wantErr: true},
		{name: "repeated sum", body: `{"data":[{"group":"25","from_sum":"7000"},{"group":"26","from_sum":"7000.00"}]}`, wantErr: true},
		{name: "zero sum", body: `{"data":[{"group":"25","from_sum":"0"}]}`, wantErr: true},
		{name: "zero sum with decimals", body: `{"data":[{"group":"25","from_sum":"0.00"}]}`, wantErr: true},
		{name: "negative sum", body: `{"data":[{"group":"25","from_sum":"-1"}]}`, wantErr: true},
		{name: "missing sum", body: `{"data":[{"group":"25"}]}`, wantErr: true},
		{name: "sum at the upper bound", body: `{"data":[{"group":"25","from_sum":"99999999999"}]}`, wantErr: true},
		{name: "comma in sum", body: `{"data":[{"group":"25","from_sum":"7000,00"}]}`, wantErr: true},
		{name: "empty group", body: `{"data":[{"group":"","from_sum":"7000"}]}`, wantErr: true},
		{name: "group all", body: `{"data":[{"group":"all","from_sum":"7000"}]}`, wantErr: true},
		{name: "group zero", body: `{"data":[{"group":"0","from_sum":"7000"}]}`, wantErr: true},
		{name: "error in the last row", body: `{"data":[{"group":"25","from_sum":"7000"},{"group":"26","from_sum":"0"}]}`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var req GroupPriceSyncRequest
			if err := json.Unmarshal([]byte(tc.body), &req); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if err := req.Bind(nil); (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
		})
	}
}

// TestProductDiscountLimitSyncRequestBind checks that null, zero and a missing limit differ.
func TestProductDiscountLimitSyncRequestBind(t *testing.T) {
	str := func(s string) *string { return &s }
	cases := []struct {
		name    string
		body    string
		want    *string
		wantErr bool
	}{
		{name: "value", body: `{"data":[{"product_uid":"a","limit":"5.00"}]}`, want: str("5.00")},
		{name: "zero", body: `{"data":[{"product_uid":"a","limit":"0"}]}`, want: str("0")},
		{name: "hundred", body: `{"data":[{"product_uid":"a","limit":"100"}]}`, want: str("100")},
		{name: "null", body: `{"data":[{"product_uid":"a","limit":null}]}`},
		{name: "missing limit", body: `{"data":[{"product_uid":"a"}]}`, wantErr: true},
		{name: "number", body: `{"data":[{"product_uid":"a","limit":5}]}`, wantErr: true},
		{name: "empty string", body: `{"data":[{"product_uid":"a","limit":""}]}`, wantErr: true},
		{name: "above 100", body: `{"data":[{"product_uid":"a","limit":"100.01"}]}`, wantErr: true},
		{name: "three decimals", body: `{"data":[{"product_uid":"a","limit":"5.005"}]}`, wantErr: true},
		{name: "no uid", body: `{"data":[{"limit":"5"}]}`, wantErr: true},
		{name: "null row", body: `{"data":[null]}`, wantErr: true},
		{name: "no data", body: `{}`, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var req ProductDiscountLimitSyncRequest
			if err := json.Unmarshal([]byte(tc.body), &req); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if err := req.Bind(nil); (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, want error %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			got := req.Data[0].Limit
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("limit = %v, want %v", got, tc.want)
			}
		})
	}
}
