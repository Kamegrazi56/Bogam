package wrapper

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/taskRunner"
)

type AttaqueSubie struct {
	ID         int64
	Date       time.Time
	Coord      string
	Lune       bool
	Attaquants []string
}

// AttaquesSubies lit uniquement la liste des combats, du plus récent au plus ancien.
func (b *OGame) AttaquesSubies(compte string, depuis int64) ([]AttaqueSubie, error) {
	p := b.withPriority(taskRunner.Normal)
	p.begin("AttaquesSubies")
	defer p.done()
	joueur := b.GetCachedPlayer().PlayerID
	if joueur <= 0 || compte == "" || b.AccountKey() != compte {
		return nil, errors.New("joueur indisponible")
	}
	var attaques []AttaqueSubie
	for page := 1; ; page++ {
		data, err := b.postPageContent(url.Values{"page": {"componentOnly"}, "component": {"messages"}, "asJson": {"1"}, "action": {"getMessagesList"}},
			url.Values{"activeSubTab": {strconv.Itoa(int(CombatReportsMessagesTabID))}, "showTrash": {"false"}, "messagePage": {strconv.Itoa(page)}})
		if err != nil {
			return nil, err
		}
		var liste struct {
			Messages  []string
			PageCount int
		}
		if json.Unmarshal(data, &liste) != nil || liste.Messages == nil {
			return nil, errors.New("liste des combats illisible")
		}
		fin := page >= liste.PageCount || len(liste.Messages) == 0
		for _, message := range liste.Messages {
			a := lireAttaque(message, joueur)
			if a.Date.Unix() < depuis {
				if !a.Date.IsZero() {
					fin = true
				}
				continue
			}
			if len(a.Attaquants) > 0 {
				attaques = append(attaques, a)
			}
		}
		if fin {
			return attaques, nil
		}
	}
}

func lireAttaque(message string, joueur int64) AttaqueSubie {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(message))
	if err != nil || joueur <= 0 {
		return AttaqueSubie{}
	}
	raw := doc.Find(".rawMessageData").First()
	id, _ := strconv.ParseInt(doc.Find(".msg").AttrOr("data-msg-id", ""), 10, 64)
	ts, _ := strconv.ParseInt(raw.AttrOr("data-raw-timestamp", ""), 10, 64)
	if id <= 0 || ts <= 0 {
		return AttaqueSubie{}
	}
	a := AttaqueSubie{ID: id, Date: time.Unix(ts, 0), Coord: raw.AttrOr("data-raw-coords", "")}
	var cible struct {
		Type  string
		Owner struct{ ID int64 }
	}
	if json.Unmarshal([]byte(raw.AttrOr("data-raw-defenderspaceobject", "")), &cible) != nil || cible.Owner.ID != joueur || (cible.Type != "planet" && cible.Type != "moon") {
		return a
	}
	// La position 16 est réservée aux expéditions.
	if coord, err := ogame.ParseCoord(a.Coord); err != nil || coord.Position < 1 || coord.Position > 15 {
		return a
	}
	a.Lune = cible.Type == "moon"
	var flottes []struct {
		Side   string
		Player struct {
			Type string
			ID   int64
			Name string
		}
		CombatTechnologies []struct {
			TechnologyID ogame.ID
			Amount       int64
		}
	}
	if json.Unmarshal([]byte(raw.AttrOr("data-raw-fleets", "")), &flottes) != nil {
		return a
	}
	// Un rapport groupé donne une seule alerte. La défense ne compte jamais dans le filtre.
	noms := map[string]bool{}
	for _, f := range flottes {
		if f.Side != "attacker" || f.Player.Type != "player" || f.Player.ID <= 0 || f.Player.ID == joueur {
			continue
		}
		for _, v := range f.CombatTechnologies {
			if v.Amount > 0 && v.TechnologyID.IsFlyableShip() && v.TechnologyID != ogame.EspionageProbeID {
				nom := f.Player.Name
				if nom == "" {
					nom = "joueur inconnu"
				}
				if !noms[nom] {
					a.Attaquants = append(a.Attaquants, nom)
					noms[nom] = true
				}
				break
			}
		}
	}
	return a
}
