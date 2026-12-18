package main

import "testing"

func TestBudgetAffectsTextureResidency(t *testing.T) {
	full, err := measure(".", "", "linux")
	if err != nil {
		t.Fatal(err)
	}
	small, err := measure(".", "Compact", "linux")
	if err != nil {
		t.Fatal(err)
	}
	if full.source != "Project" || small.source != "Profile Compact" || full.budget != 128<<20 || small.budget != 16<<20 || full.dropped != 0 || small.dropped == 0 || small.resident == 0 || small.resident >= full.resident {
		t.Fatalf("full=%+v compact=%+v", full, small)
	}
}
