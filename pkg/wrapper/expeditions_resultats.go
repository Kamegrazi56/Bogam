package wrapper

// Lecture des résultats d'expédition (onglet « Expéditions » des messages) pour la page « Construire »
// (GRAZI-208). Observé sur le vrai jeu (univers Galileo, 08/12/2026), en lecture seule :
//   - POST page=componentOnly&component=messages&asJson=1&action=getMessagesList avec
//     activeSubTab=22, showTrash=false et messagePage=<n> (c'est ce que fait la page du jeu quand on
//     change de page) ; la réponse JSON a messages (50 par page, du plus récent au plus ancien),
//     pageCount, currentPage et total ;
//   - chaque message est un morceau de HTML ; sa date est écrite « 08.12.2026 20:45:09 » ; le butin est
//     dans des <div class="loot-item"> avec <resource-icon class="metal tooltip"
//     aria-description='Métal: 374514595'> (classes metal, crystal, deuterium, darkmatter) ;
//   - un message sans butin (rien trouvé, vaisseaux, trou noir…) n'a pas de loot-item.
// La bibliothèque a GetExpeditionMessages, mais elle ne lit que la première page et ignore les erreurs.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/alaingilbert/ogame/pkg/gains"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/taskRunner"
)

// ResultatsExpedition résume les derniers résultats d'expédition.
type ResultatsExpedition struct {
	Messages    int       // nombre de résultats lus
	Pages       int       // pages lues
	Debut, Fin  time.Time // le plus ancien et le plus récent (heure du serveur écrite dans le message)
	Metal       float64   // butin total
	Cristal     float64
	Deuterium   float64
	Antimatiere float64 // matière noire trouvée (non chiffrée par la page Construire)
}

var reDateMessage = regexp.MustCompile(`(\d{2})\.(\d{2})\.(\d{4}) (\d{2}):(\d{2}):(\d{2})`)

// parseResultatsExpedition lit une page de messages ; renvoie aussi le nombre de pages annoncé.
func parseResultatsExpedition(by []byte) (r ResultatsExpedition, pageCount int, err error) {
	return analyserExpeditions(by, nil)
}

func analyserExpeditions(by []byte, recus *[]gains.Recu) (r ResultatsExpedition, pageCount int, err error) {
	var rep struct {
		Messages  []string `json:"messages"`
		PageCount int      `json:"pageCount"`
	}
	if err := json.Unmarshal(by, &rep); err != nil {
		return r, 0, fmt.Errorf("messages d'expédition illisibles : %w", err)
	}
	if recus != nil && rep.Messages == nil {
		return r, 0, errors.New("liste des rapports absente")
	}
	for _, m := range rep.Messages {
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(m))
		if err != nil {
			continue
		}
		d := reDateMessage.FindStringSubmatch(doc.Text())
		if d == nil {
			continue // pas un résultat d'expédition (ou page inattendue) : on ne devine pas
		}
		n := func(i int) int { v, _ := strconv.Atoi(d[i]); return v }
		t := time.Date(n(3), time.Month(n(2)), n(1), n(4), n(5), n(6), 0, time.UTC)
		butin := gains.Butin{}
		doc.Find(".loot-item resource-icon").Each(func(_ int, ic *goquery.Selection) {
			desc := ic.AttrOr("aria-description", "")
			i := strings.LastIndex(desc, ":")
			if i < 0 {
				return
			}
			v, err := strconv.ParseFloat(strings.TrimSpace(desc[i+1:]), 64)
			if err != nil {
				return
			}
			switch {
			case ic.HasClass("metal"):
				r.Metal += v
				butin["metal"] += int64(v)
			case ic.HasClass("crystal"):
				r.Cristal += v
				butin["crystal"] += int64(v)
			case ic.HasClass("deuterium"):
				r.Deuterium += v
				butin["deuterium"] += int64(v)
			case ic.HasClass("darkmatter"):
				r.Antimatiere += v
				butin["darkmatter"] += int64(v)
			}
		})
		if recus != nil {
			id, _ := strconv.ParseInt(doc.Find("[data-msg-id]").First().AttrOr("data-msg-id", ""), 10, 64)
			donnees := doc.Find("[data-raw-technologiesgained], [data-raw-resourcesgained]")
			var ressources map[string]int64
			if json.Unmarshal([]byte(donnees.Filter("[data-raw-resourcesgained]").AttrOr("data-raw-resourcesgained", "")), &ressources) == nil {
				for k, v := range ressources {
					k = strings.ToLower(k)
					switch k {
					case "metal", "crystal", "deuterium", "darkmatter":
						if v > 0 {
							butin[k] = v
						}
					}
				}
			}
			var ships map[string]struct{ Amount int64 }
			if json.Unmarshal([]byte(donnees.Filter("[data-raw-technologiesgained]").AttrOr("data-raw-technologiesgained", "")), &ships) == nil {
				for k, v := range ships {
					if n, e := strconv.Atoi(k); e == nil && ogame.ID(n).IsShip() && v.Amount > 0 {
						butin[k] = v.Amount
					}
				}
			}
			if len(butin) > 0 && id <= 0 {
				return r, 0, errors.New("rapport avec gain sans identifiant")
			}
			if len(butin) > 0 {
				*recus = append(*recus, gains.Recu{ID: id, Jour: t.Format(time.DateOnly), Butin: butin})
			}
		}
		r.Messages++
		if r.Debut.IsZero() || t.Before(r.Debut) {
			r.Debut = t
		}
		if t.After(r.Fin) {
			r.Fin = t
		}
	}
	if recus != nil && len(rep.Messages) > 0 && r.Messages == 0 {
		return r, 0, errors.New("aucun rapport daté lisible")
	}
	return r, rep.PageCount, nil
}

// cumuler ajoute les résultats d'une page à ceux déjà lus.
func (r *ResultatsExpedition) cumuler(p ResultatsExpedition) {
	r.Messages += p.Messages
	r.Metal += p.Metal
	r.Cristal += p.Cristal
	r.Deuterium += p.Deuterium
	r.Antimatiere += p.Antimatiere
	if p.Messages > 0 {
		if r.Debut.IsZero() || p.Debut.Before(r.Debut) {
			r.Debut = p.Debut
		}
		if p.Fin.After(r.Fin) {
			r.Fin = p.Fin
		}
	}
}

// Duree donne le temps couvert par les résultats lus (du plus ancien au plus récent).
func (r ResultatsExpedition) Duree() time.Duration { return r.Fin.Sub(r.Debut) }

// GetResultatsExpedition lit les derniers résultats d'expédition, au plus maxPages pages de 50
// (lecture seule : le jeu ne reçoit que la demande d'affichage de la liste).
func (b *OGame) GetResultatsExpedition(maxPages int) (ResultatsExpedition, error) {
	return b.lireExpeditions(maxPages, nil, "")
}

func (b *OGame) lireExpeditions(maxPages int, recus *[]gains.Recu, depuis string) (ResultatsExpedition, error) {
	p := b.withPriority(taskRunner.Normal)
	p.begin("GetResultatsExpedition")
	defer p.done()
	var total ResultatsExpedition
	if maxPages < 1 {
		return total, errors.New("au moins une page à lire")
	}
	for page := 1; page <= maxPages; page++ {
		by, err := b.postPageContent(
			url.Values{"page": {"componentOnly"}, "component": {"messages"}, "asJson": {"1"}, "action": {"getMessagesList"}},
			url.Values{"activeSubTab": {strconv.Itoa(int(ExpeditionsMessagesTabID))}, "showTrash": {"false"}, "messagePage": {strconv.Itoa(page)}},
		)
		if err != nil {
			return total, err
		}
		r, pageCount, err := analyserExpeditions(by, recus)
		if err != nil {
			return total, err
		}
		total.cumuler(r)
		total.Pages = page
		if r.Messages == 0 || page >= pageCount || r.Debut.Format(time.DateTime) < depuis {
			break
		}
	}
	return total, nil
}

// ParseResultatsExpedition : lecture d'une page déjà chargée (pour les tests d'autres paquets).
func ParseResultatsExpedition(by []byte) (ResultatsExpedition, int, error) {
	return parseResultatsExpedition(by)
}

// VueGains lit uniquement le disque ou la mémoire, sans requête vers le jeu.
func (b *OGame) VueGains() (*gains.Vue, error) {
	zone := b.zoneGains.Load()
	if zone == nil || b.historique == nil {
		return nil, errors.New("historique indisponible")
	}
	return b.historique.Vue(b.AccountKey(), time.Now().In(zone))
}

// ActualiserGains relit avec recouvrement pour les retards de publication.
// Au premier passage, reprendre jusqu'à 500 rapports encore disponibles.
func (b *OGame) ActualiserGains() error {
	compte := b.AccountKey()
	vue, err := b.VueGains()
	if err != nil {
		return err
	}
	zone := b.zoneGains.Load()
	debut := time.Now().In(zone)
	depuis := ""
	if date, e := time.ParseInLocation(time.DateTime, vue.Lecture, zone); e == nil {
		depuis = date.Add(-time.Hour).Format(time.DateTime)
	}
	var recus []gains.Recu
	_, err = b.lireExpeditions(10, &recus, depuis)
	if err != nil {
		return err
	}
	if compte != b.AccountKey() {
		return errors.New("compte changé pendant la lecture")
	}
	return b.historique.Enregistrer(compte, gains.Expedition, recus, debut.Format(time.DateTime))
}
