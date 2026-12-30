package discord

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSignalerCombat(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	b := &Bot{rapports: make(chan rapportCombat)}
	panne := errors.New("échec")
	go func() {
		select {
		case <-ctx.Done():
		case r := <-b.rapports:
			if !strings.Contains(r.texte, "Attaque subie") {
				t.Error(r.texte)
			}
			r.resultat <- panne
		}
	}()
	if err := b.SignalerCombat(ctx, "rapport"); err != panne {
		t.Fatal(err)
	}
	cancel()
	if err := b.SignalerCombat(ctx, "rapport"); err != context.Canceled {
		t.Fatal(err)
	}
}
