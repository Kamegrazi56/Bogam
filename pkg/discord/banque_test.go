package discord

import (
	"strings"
	"testing"
)

func TestArretQuaiDiscord(t *testing.T) {
	b := Bot{alertes: make(chan string, 1)}
	b.AlerterBanque("Lune 3:100:8 à 11:00")
	msg := <-b.alertes
	if !strings.Contains(msg, "Banque à quai") || !strings.Contains(msg, "3:100:8") || strings.Contains(msg, "Attaque") {
		t.Fatal(msg)
	}
}
