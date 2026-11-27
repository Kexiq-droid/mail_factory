package engine

import "testing"

func TestChooseVariantDeterministicAndSplit(t *testing.T) {
	aCount := 0
	for contactID := int64(1); contactID <= 1000; contactID++ {
		variant := chooseVariant(10, contactID, "send-1", 50)
		if variant != chooseVariant(10, contactID, "send-1", 50) {
			t.Fatal("variant is not deterministic")
		}
		if variant == "A" {
			aCount++
		}
	}
	if aCount < 400 || aCount > 600 {
		t.Fatalf("unexpected A share: %d/1000", aCount)
	}
	if chooseVariant(10, 1, "send-1", 100) != "A" || chooseVariant(10, 1, "send-1", 0) != "B" {
		t.Fatal("split bounds are not clamped")
	}
}
