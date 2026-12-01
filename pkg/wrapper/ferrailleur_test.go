package wrapper

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Forme observée sur le vrai jeu le 01/12/2026 (quantités raccourcies).
const vueFerrailleur = `{"content":{"trader":"<div id=\"traderOverview\"></div><script type=\"text/javascript\">\n var breakerTechs = {\"203\":{\"name\":\"Grand transporteur\",\"amount\":12845,\"sprite\":\"ship ship203\"},\"210\":{\"name\":\"Sonde d` + "`" + `espionnage\",\"amount\":2050,\"sprite\":\"ship ship210\"},\"401\":{\"name\":\"Lanceur de missiles\",\"amount\":1191146,\"sprite\":\"defense defense401\"}}; var breakerMaximumPercent = 75; var breakerCosts = 2000; breakerObj.initialize(); </script>"},"newAjaxToken":"abc"}`

func TestParseScrapView(t *testing.T) {
	ships, err := parseScrapView([]byte(vueFerrailleur))
	if err != nil {
		t.Fatal(err)
	}
	if len(ships) != 2 || ships[203] != 12845 || ships[210] != 2050 {
		t.Errorf("%v", ships)
	}
}

func TestParseScrapViewSansListe(t *testing.T) {
	// Jeton périmé : le jeu renvoie la page Marchands sans la liste.
	if _, err := parseScrapView([]byte(`{"content":{"trader":"<div id=\"traderOverview\"></div>"}}`)); err == nil {
		t.Error("liste absente acceptée")
	}
	if _, err := parseScrapView([]byte(`pas du json`)); err == nil {
		t.Error("texte accepté")
	}
}

func reponse(t *testing.T, js string) reponseScrap {
	t.Helper()
	var r reponseScrap
	if err := json.Unmarshal([]byte(js), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

const calculOK = `{"error":false,"success":true,"message":"x","techAmount":{"203":400,"210":40},
"allTechnologies":{"203":{"amount":500},"210":{"amount":40},"218":{"amount":2},"401":{"amount":5}},"status":"success"}`

func TestVerifierCalculAccepteLeBonCalcul(t *testing.T) {
	avant := map[ogame.ID]int64{203: 500, 210: 40, 218: 2}
	if err := verifierCalcul(reponse(t, calculOK), map[ogame.ID]int64{203: 400, 210: 40}, avant); err != nil {
		t.Error(err)
	}
}

func TestVerifierCalculRefuse(t *testing.T) {
	avant := map[ogame.ID]int64{203: 500, 210: 40, 218: 2}
	demande := map[ogame.ID]int64{203: 400, 210: 40}
	cas := map[string]string{
		"erreur du jeu":    strings.Replace(calculOK, `"error":false`, `"error":true`, 1),
		"succès faux":      strings.Replace(calculOK, `"success":true`, `"success":false`, 1),
		"autre nombre":     strings.Replace(calculOK, `"203":400`, `"203":401`, 1),
		"nombre manquant":  strings.Replace(calculOK, `,"210":40},`, `},`, 1),
		"autres quantités": strings.Replace(calculOK, `"203":{"amount":500}`, `"203":{"amount":9000}`, 1),
		"vaisseau disparu": strings.Replace(calculOK, `"218":{"amount":2},`, ``, 1),
		"nombre en trop":   strings.Replace(calculOK, `"techAmount":{`, `"techAmount":{"219":1,`, 1),
	}
	for nom, js := range cas {
		if err := verifierCalcul(reponse(t, js), demande, avant); err == nil {
			t.Errorf("%s : accepté", nom)
		}
	}
}

func TestRestants(t *testing.T) {
	r := reponse(t, calculOK).restants()
	if len(r) != 3 || r[203] != 500 || r[218] != 2 {
		t.Errorf("%v", r)
	}
	if _, ok := r[401]; ok {
		t.Error("une défense est comptée comme vaisseau")
	}
}
