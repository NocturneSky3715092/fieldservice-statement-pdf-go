package main

import (
	"encoding/json"
	"testing"
)

func TestBuildStatementRequiresTechnicianFollowUp(t *testing.T) {
	base := WorkOrder{ID: "WO-17", Customer: "Northwind", Address: "12 Main St", Status: "completed", Technician: "Mina", FollowUp: "send filter report", AmountCents: 12500}
	cases := []struct {
		name    string
		order   WorkOrder
		wantErr bool
		wantSum int
	}{
		{"ready order", base, false, 12500},
		{"open dispatch", WorkOrder{ID: "WO-18", Customer: "Northwind", Status: "dispatched", Technician: "Mina", FollowUp: "call customer"}, true, 0},
		{"missing follow up", WorkOrder{ID: "WO-19", Customer: "Northwind", Status: "completed", Technician: "Mina"}, true, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BuildStatement([]WorkOrder{tc.order}, json.RawMessage(`{"series":[]}`), "2026-10")
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
			if err == nil && got.Total != tc.wantSum {
				t.Fatalf("total = %d, want %d", got.Total, tc.wantSum)
			}
		})
	}
}
