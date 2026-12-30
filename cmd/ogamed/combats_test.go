package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/wrapper"
)

func TestSuiviCombats(t *testing.T) {
	fichier := filepath.Join(t.TempDir(), "suivi.json")
	lire := func(int64) ([]wrapper.AttaqueSubie, error) {
		var liste []wrapper.AttaqueSubie
		for _, id := range []int64{3, 2, 2, 1} {
			ts := int64(100)
			if id == 1 {
				ts--
			}
			liste = append(liste, wrapper.AttaqueSubie{ID: id, Date: time.Unix(ts, 0), Coord: "2:3:4", Lune: true, Attaquants: []string{"A", "B"}})
		}
		return liste, nil
	}
	essais := 0
	panne := errors.New("hors ligne")
	envoi := func(_ context.Context, s string) error {
		essais++
		if !strings.Contains(s, "lune [2:3:4] attaquée par A, B") {
			t.Fatal(s)
		}
		if essais == 2 {
			return panne
		}
		return nil
	}
	if err := traiterCombats(context.Background(), fichier, 100, time.UTC, lire, envoi); err != panne {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := traiterCombats(context.Background(), fichier, 200, time.UTC, lire, envoi); err != nil {
			t.Fatal(err)
		}
	}
	if essais != 3 {
		t.Fatal(essais)
	}
}
