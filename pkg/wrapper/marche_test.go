package wrapper

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alaingilbert/ogame/pkg/extractor/v13_0_0"
)

func formulaireMarche(id int) string {
	var f strings.Builder
	f.WriteString(`<form id="TraderForm">`)
	for i := 1; i <= 3; i++ {
		typ := "text"
		if i == id {
			typ = "hidden"
		}
		fmt.Fprintf(&f, `<input type="%s" name="%d_value" value="0">`, typ, i)
	}
	fmt.Fprintf(&f, `</form><script>
 freeStorage = {"1":10,"2":20,"3":30};
 factor = {"1":3,"2":1.88,"3":0.93};
 offer_id = %d;
 offer_amount = 42;
 token = "offre";</script>`, id)
	return f.String()
}

func TestMarchePlafond(t *testing.T) {
	for _, c := range []struct {
		id                  int
		avant, apres, achat string
		refus               bool
	}{
		{1, "", "", "", false}, // Le marchand observé demande 2 ou 4 métaux.
		{2, "", "", "1_value", false},
		{3, "", "", "1_value", false},
		{3, `"1":10`, `"1":0`, "2_value", false},
		{2, `"1":10`, `"1":0`, "", false},
		{2, "42", "0", "", false},
		{2, "1.88", "3.01", "", false},
		{2, "1.88", "3", "1_value", false},
		{2, "1.88", "0", "", true},
		{2, "offer_id = 2", "offer_id = 1", "", true},
		{2, "offre", "", "", true},
		{2, "TraderForm", "autre", "", true},
	} {
		page := strings.Replace(formulaireMarche(c.id), c.avant, c.apres, 1)
		p, err := paiementMarche([]byte(page), c.id)
		if (err != nil) != c.refus || (p == nil) != (c.achat == "") || c.achat != "" && p.Get(c.achat) != "1" {
			t.Errorf("%+v => %v %v", c, p, err)
		}
	}
}

func TestMarcheHTTP(t *testing.T) {
	for _, mode := range []string{"absent", "conserver", "pause", "changement", "ok", "incertain"} {
		t.Run(mode, func(t *testing.T) {
			var envois atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Query().Get("action") {
				case "GET ":
					fmt.Fprint(w, `<html><head><meta name="ogame-session" content="test"/></head><body id="trader"><script>var token = "lecture";</script></body></html>`)
				case "POST resources":
					if r.PostFormValue("token") != "lecture" || r.PostFormValue("action") != "resources" {
						t.Error("lecture incorrecte")
					}
					html := `<div id="callTrader" class="traderActive"></div><a class="resource_link oldTraderActive" data-resource-id="2"></a>`
					if mode == "absent" {
						html = `<div id="callTrader"></div>`
					}
					json.NewEncoder(w).Encode(map[string]any{"content": map[string]string{"trader": html}})
				case "GET merchantoverlay":
					if mode == "absent" || mode == "conserver" {
						t.Error("offre non demandée")
					}
					id := 2
					if mode == "changement" {
						id = 3
					}
					fmt.Fprint(w, formulaireMarche(id))
				case "POST tradeWithTrader":
					envois.Add(1)
					r.ParseForm()
					if r.PostForm.Encode() != "1_value=1&2_value=0&3_value=0&token=offre" {
						t.Error("échange incorrect")
					}
					if mode == "incertain" {
						fmt.Fprint(w, `{}`)
						return
					}
					fmt.Fprint(w, `{"success":true}`)
				default:
					t.Error("action inattendue")
				}
			}))
			defer srv.Close()
			b := newTestBotForHTTP(t, srv.URL)
			b.extractor = v13_0_0.NewExtractor()
			appels := 0
			msg, err := b.RenvoyerMarchand(func(cle string) bool {
				appels++
				return cle == "cristal" && mode != "conserver" && !(mode == "pause" && appels > 1)
			})
			var attendu int32
			if mode == "ok" || mode == "incertain" {
				attendu = 1
			}
			if envois.Load() != attendu || (err != nil) != (mode == "incertain" || mode == "changement") || (msg != "") != (mode == "ok") {
				t.Fatalf("%d envois %q %v", envois.Load(), msg, err)
			}
		})
	}
}
