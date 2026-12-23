package adjacent

import (
	"testing"
	"time"
)

func TestQualify(t *testing.T) {
	now := time.Now()
	c := Candidate{SOC: "15-2051", Title: "Data Scientists", DemandDelta: 0.28, FitMatches: 14, MedianPay: 118000, Source: "BLS OEWS", Vintage: "May 2024"}
	if !Qualify(c, false, now.Add(-8*24*time.Hour), now, false) {
		t.Fatal("qualifying candidate rejected")
	}
	if Qualify(c, true, time.Time{}, now, false) {
		t.Fatal("muted candidate qualified")
	}
	if Qualify(c, false, now.Add(-24*time.Hour), now, false) {
		t.Fatal("weekly cap ignored")
	}
	c2 := c
	c2.FitMatches = 2
	if Qualify(c2, false, time.Time{}, now, false) {
		t.Fatal("below fit threshold qualified")
	}
	if Adjacent("15-1252") == nil {
		t.Fatal("no adjacent for 15-1252")
	}
}
