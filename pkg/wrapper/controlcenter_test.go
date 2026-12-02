package wrapper

import (
	"encoding/json"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Forme observée sur le vrai jeu le 02/12/2026 (3 bâtiments sur 7, texte raccourci).
const htmlCentre = `<div id='controlcentercomponent'><div id="controlcenter"><div id="technologies"><h3>Centre de contrôle : bâtiments</h3><ul class="icons">` +
	`<li class="technology shipReward hasDetails" data-technology="4001" data-status="on" aria-label="Centre de collecte intergalactique"><span class="icon"><button class="upgrade" data-technology="4001"></button><span class="level" data-value="0" data-bonus="0"><span class="stockAmount">0</span></span></span></li>` +
	`<li class="technology lithiumReward hasDetails" data-technology="4002" data-status="on"><span class="icon"><span class="level" data-value="1" data-bonus="0"><span class="stockAmount">1</span></span></span></li>` +
	`<li class="technology metalReward hasDetails" data-technology="4003" data-status="disabled"><span class="icon"><span class="level" data-value="12" data-bonus="0"><span class="stockAmount">12</span></span></span></li>` +
	`</ul></div></div><script>window.token = 'jeton-de-test-0123456789'</script></div>`

func reponseCentre(t *testing.T, html string) []byte {
	t.Helper()
	by, err := json.Marshal(map[string]any{"content": map[string]string{"orion": html}})
	if err != nil {
		t.Fatal(err)
	}
	return by
}

func TestParseControlCenter(t *testing.T) {
	cc, err := parseControlCenter(reponseCentre(t, htmlCentre))
	if err != nil {
		t.Fatal(err)
	}
	if len(cc.Buildings) != 3 || cc.Level(4001) != 0 || cc.Level(4002) != 1 || cc.Level(4003) != 12 {
		t.Errorf("niveaux inattendus : %+v", cc.Buildings)
	}
	if !cc.Buildings[4002].Enabled || cc.Buildings[4003].Enabled {
		t.Errorf("état « développable » inattendu : %+v", cc.Buildings)
	}
	if cc.token != "jeton-de-test-0123456789" {
		t.Errorf("jeton : %q", cc.token)
	}
	if cc.Level(ogame.ID(4999)) != 0 {
		t.Error("bâtiment inconnu : niveau 0 attendu")
	}
}

func TestParseControlCenterRefuse(t *testing.T) {
	for nom, by := range map[string][]byte{
		"pas du json":    []byte("<html>"),
		"sans contenu":   reponseCentre(t, ""),
		"sans bâtiments": reponseCentre(t, `<div id="technologies"></div>`),
	} {
		if _, err := parseControlCenter(by); err == nil {
			t.Errorf("%s : accepté", nom)
		}
	}
}

func TestReponseConstruction(t *testing.T) {
	var ok, ko, vide reponseConstruction
	_ = json.Unmarshal([]byte(`{"status":"success"}`), &ok)
	_ = json.Unmarshal([]byte(`{"status":"failure","errors":[{"message":"Pas assez de ressources"}]}`), &ko)
	_ = json.Unmarshal([]byte(`{"status":"failure"}`), &vide)
	if ok.refus() != "" || ko.refus() != "Pas assez de ressources" || vide.refus() == "" {
		t.Errorf("%q %q %q", ok.refus(), ko.refus(), vide.refus())
	}
}
