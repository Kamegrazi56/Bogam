package wrapper

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/alaingilbert/ogame/pkg/extractor/v13_0_0"
	"github.com/alaingilbert/ogame/pkg/ogame"
)

func TestImportExportPaiement(t *testing.T) {
	html, err := os.ReadFile("../../samples/v8.7.4/en/traderImportExport.html")
	if err != nil {
		t.Fatal(err)
	}
	prix, _, planetes, taux, err := v13_0_0.NewExtractor().ExtractOfferOfTheDay(html)
	if err != nil || prix != 178224 {
		t.Fatalf("offre %d, %v", prix, err)
	}
	p := planetes[33673090]
	p.Input.Metal = 1
	p.Input.Crystal = 3
	p.Input.Deuterium = 1
	planetes = ogame.PlanetResources{1: p, 2: p}
	paiement, err := calcResources(4, planetes, taux)
	if err != nil || paiement.Get("bid[planets][1][metal]") != "1" || paiement.Get("bid[planets][1][crystal]") != "2" || paiement.Get("bid[planets][2][metal]") != "0" {
		t.Fatalf("%v %v", paiement, err)
	}
	paiement, err = calcResources(7, planetes, taux)
	if err != nil || paiement.Get("bid[planets][1][deuterium]") != "1" || paiement.Get("bid[planets][2][metal]") != "0" {
		t.Fatalf("%v %v", paiement, err)
	}
	for _, prix := range []int64{0, -1, 1000} {
		if _, err := calcResources(prix, planetes, taux); err == nil {
			t.Errorf("prix accepté %d", prix)
		}
	}
	if _, err := calcResources(1, planetes, ogame.Multiplier{}); err == nil {
		t.Fatal("taux absents")
	}
}
func TestImportExportConfirmation(t *testing.T) {
	for _, data := range []string{`{"success":true,"newAjaxToken":"abc"}`, `{"error":false,"newToken":"abc"}`} {
		if token, err := offerResponse([]byte(data)); err != nil || token != "abc" {
			t.Fatalf("%q %v", token, err)
		}
	}
	for _, data := range []string{`{}`, `null`, `{"error":true}`, `{"success":false,"error":false}`, `{"success":true,"errors":[{"message":"refus"}]}`} {
		if _, err := offerResponse([]byte(data)); err == nil {
			t.Errorf("confirmation acceptée %s", data)
		}
	}
}

func TestImportExportHTTP(t *testing.T) {
	var paiements, retraits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.PostFormValue("action") {
		case "":
			if r.Method != "GET" {
				t.Error("lecture attendue")
			}
			fmt.Fprint(w, `<html><head><meta name="ogame-session" content="test"/></head><body id="trader"><script>var token = "lecture";</script></body></html>`)
		case "importexport":
			if r.PostFormValue("token") != "lecture" {
				t.Error("jeton de lecture")
			}
			html := `<div class="js_import_price">1.234</div><script>var planetResources = {"42":{"input":{"metal":1500}}}; var multiplier = {"metal":1,"crystal":1.5,"deuterium":3};</script>`
			json.NewEncoder(w).Encode(map[string]any{"content": map[string]string{"trader": html}, "newAjaxToken": "achat"})
		case "importExportTrade":
			paiements.Add(1)
			if r.PostFormValue("token") != "achat" || r.PostFormValue("bid[planets][42][metal]") != "1234" || r.PostFormValue("bid[honor]") != "0" {
				t.Error("paiement incorrect")
			}
			fmt.Fprint(w, `{"success":true,"newAjaxToken":"retrait"}`)
		case "importExportTakeItem":
			retraits.Add(1)
			if r.PostFormValue("token") != "retrait" {
				t.Error("jeton de retrait")
			}
			fmt.Fprint(w, `{"success":true}`)
		default:
			t.Error("action inattendue")
		}
	}))
	defer srv.Close()
	bot := newTestBotForHTTP(t, srv.URL)
	bot.extractor = v13_0_0.NewExtractor()
	refus := errors.New("plafond atteint")
	if err := bot.BuyOfferIf(func(int64) error { return refus }); !errors.Is(err, refus) || paiements.Load() != 0 || retraits.Load() != 0 {
		t.Fatalf("refus ignoré %v", err)
	}
	err := bot.BuyOfferIf(func(prix int64) error {
		if prix != 1234 {
			return refus
		}
		return nil
	})
	if err != nil || paiements.Load() != 1 || retraits.Load() != 1 {
		t.Fatalf("échange incomplet %v", err)
	}
}
