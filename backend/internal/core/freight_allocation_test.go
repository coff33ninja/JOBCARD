package core

import (
	"reflect"
	"testing"
)

func TestFreightAllocationBasesDistributeCentsDeterministically(t *testing.T) {
	lines := []FreightAllocationLine{
		{Quantity: 2, UnitCostCents: 10000, WeightGrams: 100},
		{Quantity: 1, UnitCostCents: 20000, WeightGrams: 500},
	}
	tests := []struct {
		name, basis string
		want        []int64
	}{
		{"value", "value", []int64{500, 500}},
		{"quantity", "quantity", []int64{667, 333}},
		{"weight", "weight", []int64{286, 714}},
		{"equal", "equal", []int64{500, 500}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			weights, total, err := calculateFreightAllocationWeights(tt.basis, lines)
			if err != nil {
				t.Fatal(err)
			}
			got, err := allocateCourierCost(1000, total, weights)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("shares=%v want=%v weights=%v total=%d", got, tt.want, weights, total)
			}
			var sum int64
			for _, share := range got {
				sum += share
			}
			if sum != 1000 {
				t.Fatalf("allocated %d of 1000 cents", sum)
			}
		})
	}
}

func TestFreightWeightBasisRequiresEveryItemWeight(t *testing.T) {
	_, _, err := calculateFreightAllocationWeights("weight", []FreightAllocationLine{
		{Quantity: 2, UnitCostCents: 10000, WeightGrams: 250},
		{Quantity: 1, UnitCostCents: 20000},
	})
	if err == nil {
		t.Fatal("weight basis accepted a missing item weight")
	}
}

func TestFreightAllocationBasisDefaultsToValueAndRejectsUnknown(t *testing.T) {
	basis, err := normalizeFreightAllocationBasis("")
	if err != nil || basis != "value" {
		t.Fatalf("default basis=%q err=%v", basis, err)
	}
	if _, err := normalizeFreightAllocationBasis("volume"); err == nil {
		t.Fatal("unknown freight basis accepted")
	}
}
