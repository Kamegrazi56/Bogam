package main

import (
	"testing"
	"time"
)

func TestHeureDeParis(t *testing.T) {
	avant := time.Local
	defer func() { time.Local = avant }()
	time.Local = time.UTC
	heureDeParis()
	if time.Local.String() != "Europe/Paris" {
		t.Fatalf("fuseau : %s", time.Local)
	}
	// L'heure écrite par le journal standard suit l'heure de Paris : 12:00 UTC en décembre = 13:00.
	h := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC).In(time.Local).Format("15:04")
	if h != "13:00" {
		t.Fatalf("hiver : %s", h)
	}
	h = time.Date(2026, 7, 6, 12, 0, 0, 0, time.UTC).In(time.Local).Format("15:04")
	if h != "14:00" {
		t.Fatalf("été : %s", h)
	}
}
