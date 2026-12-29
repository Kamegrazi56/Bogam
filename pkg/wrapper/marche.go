package wrapper

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

// Formulaire merchantoverlay d’OGame 13.2.2. Les cinq valeurs doivent
// appartenir au même script et à la même offre.
var donneesMarche = regexp.MustCompile(`freeStorage\s*=\s*(\{[^}]+\});\s*factor\s*=\s*(\{[^}]+\});\s*offer_id\s*=\s*([123]);\s*offer_amount\s*=\s*([0-9]+);\s*token\s*=\s*"([^"]+)";`)

func paiementMarche(page []byte, vente int) (url.Values, error) {
	invalide := errors.New("offre du marché incomplète ou modifiée")
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(page))
	if err != nil {
		return nil, err
	}
	champs := doc.Find("#TraderForm input")
	m := donneesMarche.FindAllSubmatch(page, 2)
	if len(m) != 1 || string(m[0][3]) != strconv.Itoa(vente) {
		return nil, invalide
	}
	var place, taux map[int]float64
	stock, err := strconv.ParseInt(string(m[0][4]), 10, 64)
	if err != nil || json.Unmarshal(m[0][1], &place) != nil || json.Unmarshal(m[0][2], &taux) != nil {
		return nil, invalide
	}
	achat := 0
	for id := 1; id <= 3; id++ {
		typ := "text"
		if id == vente {
			typ = "hidden"
		}
		if _, ok := place[id]; !ok || taux[id] <= 0 || champs.Filter(fmt.Sprintf(`[name="%d_value"][type="%s"][value="0"]`, id, typ)).Length() != 1 {
			return nil, invalide
		}
		// calcCosts arrondit le rapport vente/achat au supérieur.
		// Pour recevoir 1, le débit vaut 1 uniquement si ce rapport est <= 1.
		if achat == 0 && id != vente && place[id] >= 1 && taux[vente] <= taux[id] {
			achat = id
		}
	}
	if stock < 1 || achat == 0 {
		return nil, nil
	}
	// Le champ caché reste à zéro. Le serveur calcule le prix.
	p := url.Values{"1_value": {"0"}, "2_value": {"0"}, "3_value": {"0"}, "token": {string(m[0][5])}}
	p.Set(strconv.Itoa(achat)+"_value", "1")
	return p, nil
}

// RenvoyerMarchand ne demande jamais un nouveau marchand ni un autre taux.
func (b *OGame) RenvoyerMarchand(autoriser func(string) bool) (string, error) {
	tx := b.BeginNamed("Marché aux ressources")
	defer tx.Done()
	page, err := b.getPageContent(url.Values{"page": {"ingame"}, "component": {"trader"}})
	if err != nil {
		return "", err
	}
	token, err := b.extractor.ExtractToken(page)
	if err != nil || token == "" {
		return "", errors.New("jeton du marché absent")
	}
	data, err := b.postPageContent(url.Values{"page": {"ingame"}, "component": {"trader"}, "action": {"resources"}, "ajax": {"1"}}, url.Values{"action": {"resources"}, "ajax": {"1"}, "token": {token}})
	if err != nil {
		return "", err
	}
	var vue struct{ Content struct{ Trader string } }
	if json.Unmarshal(data, &vue) != nil || vue.Content.Trader == "" {
		return "", errors.New("marché illisible")
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(vue.Content.Trader))
	if err != nil {
		return "", err
	}
	actif := doc.Find(".resource_link.oldTraderActive")
	if actif.Length() == 0 && doc.Find("#callTrader.traderActive").Length() == 0 {
		return "", nil
	}
	id, err := strconv.Atoi(actif.AttrOr("data-resource-id", ""))
	if err != nil || id < 1 || id > 3 || actif.Length() != 1 || doc.Find("#callTrader.traderActive").Length() != 1 {
		return "", errors.New("marchand actif incertain")
	}
	cle := [...]string{"", "metal", "cristal", "deuterium"}[id]
	if !autoriser(cle) {
		return "", nil
	}
	offre, err := b.getPageContent(url.Values{"page": {"componentOnly"}, "component": {"trader"}, "action": {"merchantoverlay"}, "ajax": {"1"}, "overlay": {"1"}, "height": {"380"}, "width": {"680"}})
	if err != nil {
		return "", err
	}
	p, err := paiementMarche(offre, id)
	if err != nil {
		return "", err
	}
	nom := [...]string{"", "métal", "cristal", "deutérium"}[id]
	if p == nil {
		return "Marchand de " + nom + " conservé. Échange impossible à une unité avec ce taux, ce stock ou cet espace libre.", nil
	}
	if !autoriser(cle) {
		return "", nil
	}
	rep, err := b.postPageContent(url.Values{"page": {"ingame"}, "component": {"trader"}, "action": {"tradeWithTrader"}, "asJson": {"1"}}, p, SkipRetry)
	var res struct {
		Success bool
		Error   bool
		Errors  []json.RawMessage
	}
	if err != nil || json.Unmarshal(rep, &res) != nil || !res.Success || res.Error || len(res.Errors) > 0 {
		return "", errors.New("échange non confirmé, vérifiez le marché")
	}
	return "Marchand renvoyé pour 1 unité de " + nom + ".", nil
}
