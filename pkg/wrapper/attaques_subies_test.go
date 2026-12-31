package wrapper

import (
	"fmt"
	"strings"
	"testing"
)

func TestAttaqueSubie(t *testing.T) {
	const sonde = `{"side":"attacker","player":{"type":"player","id":2},"combatTechnologies":[{"technologyId":210,"amount":120},{"technologyId":204,"amount":0}]}`
	const mixte = `{"side":"attacker","player":{"type":"player","id":2,"name":"A"},"combatTechnologies":[{"technologyId":210,"amount":1},{"technologyId":203,"amount":1440}]}`
	const defense = `{"side":"defender","combatTechnologies":[{"technologyId":204,"amount":10}]}`
	for _, tc := range []struct {
		nom, flottes string
		joueur       int64
		alerte       bool
	}{
		{"sondes", sonde + "," + defense, 1, false},
		{"groupe sondes", sonde + "," + sonde, 1, false},
		{"mixte", mixte, 1, true},
		{"groupe", sonde + "," + mixte + "," + mixte, 1, true},
		{"sortante", mixte, 2, false},
		{"inconnu", "{}", 1, false},
	} {
		t.Run(tc.nom, func(t *testing.T) {
			m := fmt.Sprintf(`<div class="msg" data-msg-id="42"><div class="rawMessageData" data-raw-timestamp="1798603177" data-raw-coords="1:2:3" data-raw-defenderSpaceObject='{"type":"moon","owner":{"id":1}}' data-raw-fleets='[%s]'></div></div>`, tc.flottes)
			a := lireAttaque(m, tc.joueur)
			if (len(a.Attaquants) > 0) != tc.alerte || tc.alerte && (len(a.Attaquants) != 1 || a.Attaquants[0] != "A" || !a.Lune || a.ID != 42) {
				t.Fatalf("%+v", a)
			}
		})
	}
}

func TestAttaqueSubieJoueursUniquement(t *testing.T) {
	const rapport = `<div class="msg" data-msg-id="42"><div class="rawMessageData" data-raw-timestamp="1798603177" data-raw-coords="1:2:%d" data-raw-defenderSpaceObject='{"type":"planet","owner":{"id":1}}' data-raw-fleets='[%s]'></div></div>`
	flotte := func(joueur string) string {
		return `{"side":"attacker","player":` + joueur + `,"combatTechnologies":[{"technologyId":204,"amount":10}]}`
	}
	humain := flotte(`{"type":"player","id":2,"name":"Pirates"}`)
	pnj := flotte(`{"type":"npc","id":3,"name":"Aliens"}`)
	for _, tc := range []struct {
		nom              string
		position         int
		flottes, attendu string
	}{
		{"expédition pirates", 16, humain, ""},
		{"expédition aliens", 16, pnj, ""},
		{"non joueur", 3, pnj, ""},
		{"sans identifiant", 3, flotte(`{"type":"player","name":"Aliens"}`), ""},
		{"sans type", 3, flotte(`{"id":2,"name":"A"}`), ""},
		{"propre flotte", 3, flotte(`{"type":"player","id":1}`), ""},
		{"joueur nommé Pirates", 15, humain, "Pirates"},
		{"groupe", 3, pnj + "," + humain, "Pirates"},
	} {
		t.Run(tc.nom, func(t *testing.T) {
			a := lireAttaque(fmt.Sprintf(rapport, tc.position, tc.flottes), 1)
			if a.Date.Unix() != 1798603177 || strings.Join(a.Attaquants, ",") != tc.attendu {
				t.Fatalf("%+v", a)
			}
		})
	}
}
