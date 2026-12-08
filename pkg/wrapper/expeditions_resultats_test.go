package wrapper

import (
	"encoding/json"
	"testing"
	"time"
)

// Forme observée sur le vrai jeu le 08/12/2026 (message d'expédition, texte raccourci).
func messageExpe(date, butin string) string {
	return `<div class="msg" data-msg-id="1"><message-header><span class="msg_title">Résultat de l'expédition</span><span class="msg_date">` + date + `</span></message-header>` +
		`<div class="msg_content">Votre expédition a découvert un champ d'astéroïdes.</div>` + butin + `</div>`
}

func butinExpe(items ...string) string {
	s := `<div class="content-box"><group-title><group-title-label>Butin</group-title-label></group-title><div class="loot-row">`
	for i := 0; i+1 < len(items); i += 2 {
		s += `<div class="loot-item"><resource-icon class="` + items[i] + ` tooltip" title="x" sq26 aria-description='Nom: ` + items[i+1] + `'></resource-icon>` +
			`<div class="loot-details"><div class="loot-name">Nom</div><div class="amount">1.234</div></div></div>`
	}
	return s + `</div></div>`
}

func pageMessagesExpe(t *testing.T, pageCount int, msgs ...string) []byte {
	t.Helper()
	by, err := json.Marshal(map[string]any{"messages": msgs, "pageCount": pageCount, "currentPage": 1, "total": len(msgs)})
	if err != nil {
		t.Fatal(err)
	}
	return by
}

func TestParseResultatsExpedition(t *testing.T) {
	by := pageMessagesExpe(t, 4,
		messageExpe("08.12.2026 20:45:09", butinExpe("metal", "40488064")),
		messageExpe("08.12.2026 12:04:50", butinExpe("metal", "100", "crystal", "50", "deuterium", "7", "darkmatter", "3")),
		messageExpe("07.12.2026 07:10:10", ""), // rien trouvé : compté comme une expédition, sans butin
		`<div>message sans date</div>`,         // ignoré : on ne devine pas
	)
	r, pages, err := parseResultatsExpedition(by)
	if err != nil {
		t.Fatal(err)
	}
	if pages != 4 || r.Messages != 3 {
		t.Fatalf("pages %d, messages %d (3 attendus)", pages, r.Messages)
	}
	if r.Metal != 40488164 || r.Cristal != 50 || r.Deuterium != 7 || r.Antimatiere != 3 {
		t.Errorf("butin : %+v", r)
	}
	if !r.Debut.Equal(time.Date(2026, 12, 7, 7, 10, 10, 0, time.UTC)) || !r.Fin.Equal(time.Date(2026, 12, 8, 20, 45, 9, 0, time.UTC)) {
		t.Errorf("période : %v -> %v", r.Debut, r.Fin)
	}
	if d := r.Duree(); d != 37*time.Hour+34*time.Minute+59*time.Second {
		t.Errorf("durée : %v", d)
	}
}

func TestParseResultatsExpeditionRefuse(t *testing.T) {
	if _, _, err := parseResultatsExpedition([]byte("<html>")); err == nil {
		t.Error("une réponse qui n'est pas du JSON doit être refusée")
	}
	r, _, err := parseResultatsExpedition(pageMessagesExpe(t, 1))
	if err != nil || r.Messages != 0 {
		t.Errorf("page vide : %v %+v", err, r)
	}
}

func TestCumulerResultats(t *testing.T) {
	a, _, _ := parseResultatsExpedition(pageMessagesExpe(t, 2, messageExpe("08.12.2026 20:00:00", butinExpe("metal", "10"))))
	b, _, _ := parseResultatsExpedition(pageMessagesExpe(t, 2, messageExpe("08.12.2026 10:00:00", butinExpe("metal", "5", "crystal", "2"))))
	var tot ResultatsExpedition
	tot.cumuler(a)
	tot.cumuler(b)
	tot.cumuler(ResultatsExpedition{}) // une page vide ne change pas la période
	if tot.Messages != 2 || tot.Metal != 15 || tot.Cristal != 2 || tot.Duree() != 10*time.Hour {
		t.Errorf("cumul : %+v", tot)
	}
}
