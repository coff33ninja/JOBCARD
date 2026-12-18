package core

import (
	"fmt"
	"math"
	"strings"
)

const (
	FreightBasisValue    = "value"
	FreightBasisQuantity = "quantity"
	FreightBasisWeight   = "weight"
	FreightBasisEqual    = "equal"
)

type FreightAllocationLine struct {
	Quantity      int
	UnitCostCents int64
	WeightGrams   int
}

func normalizeFreightAllocationBasis(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		value = FreightBasisValue
	}
	switch value {
	case FreightBasisValue, FreightBasisQuantity, FreightBasisWeight, FreightBasisEqual:
		return value, nil
	default:
		return "", invalid("Unsupported freight allocation basis", map[string]string{"allocationBasis": "Choose value, quantity, weight or equal"})
	}
}

func calculateFreightAllocationWeights(basis string, lines []FreightAllocationLine) ([]int64, int64, error) {
	basis, err := normalizeFreightAllocationBasis(basis)
	if err != nil {
		return nil, 0, err
	}
	if len(lines) == 0 {
		return nil, 0, invalid("Freight allocation requires at least one item", map[string]string{"items": "Add at least one item"})
	}
	weights := make([]int64, len(lines))
	var total int64
	for i, line := range lines {
		if line.Quantity < 1 {
			return nil, 0, invalid("Freight allocation quantity must be positive", map[string]string{fmt.Sprintf("items.%d.quantity", i): "Must be positive"})
		}
		var weight int64
		switch basis {
		case FreightBasisValue:
			if line.UnitCostCents <= 0 || int64(line.Quantity) > math.MaxInt64/line.UnitCostCents {
				return nil, 0, invalid("Item value exceeds supported range", map[string]string{fmt.Sprintf("items.%d.unitCostCents", i): "Invalid item value"})
			}
			weight = line.UnitCostCents * int64(line.Quantity)
		case FreightBasisQuantity:
			weight = int64(line.Quantity)
		case FreightBasisWeight:
			if line.WeightGrams <= 0 || int64(line.Quantity) > math.MaxInt64/int64(line.WeightGrams) {
				return nil, 0, invalid("Weight-based freight allocation requires a positive per-unit weight for every item", map[string]string{fmt.Sprintf("items.%d.weightGrams", i): "Enter the item's weight in grams"})
			}
			weight = int64(line.WeightGrams) * int64(line.Quantity)
		case FreightBasisEqual:
			weight = 1
		}
		if weight <= 0 || total > math.MaxInt64-weight {
			return nil, 0, invalid("Freight allocation weight exceeds supported range", map[string]string{"items": "Allocation basis total is too large"})
		}
		weights[i] = weight
		total += weight
	}
	return weights, total, nil
}
