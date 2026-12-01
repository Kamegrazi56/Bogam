package wrapper

// Ferrailleur (Marchands) : lecture des vaisseaux d'une planète et mise à la ferraille.
//
// Ce qui a été observé sur le vrai jeu (univers Galileo, 01/12/2026) :
//   - la liste est chargée par POST page=ingame&component=trader&action=scrap&ajax=1 (corps :
//     action=scrap&token=…&ajax=1, avec cp=<planète> dans l'adresse). La réponse est du JSON
//     {"content":{"trader":"<html>"},"newAjaxToken":…} ; le HTML contient
//     `var breakerTechs = {"202":{"name":…,"amount":N,…},…}; var breakerMaximumPercent = …` ;
//   - le calcul (sans effet) : POST page=ingame&component=trader&asJson=1, corps
//     action=scraptrade&lastTechId=<id>&trade[<id>]=<n>&…&token=… ; la réponse a error, success,
//     techAmount (ce qui est proposé), resources et allTechnologies (quantités présentes) ;
//   - la mise à la ferraille est le même POST avec finishTrade=1 (observé le 29/11/2026 : 1 sonde,
//     réponse error=false, allTechnologies = quantités restantes).
//
// Un ferraillage ne se rattrape pas : la requête finale n'est jamais renvoyée automatiquement
// (SkipRetry) et elle n'est envoyée qu'après avoir vérifié que le jeu a bien compris le calcul.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/taskRunner"
)

var reBreakerTechs = regexp.MustCompile(`(?s)var breakerTechs = (\{.*?\});\s*var breakerMaximumPercent`)

// parseScrapView lit la réponse du jeu à la demande de la liste : les vaisseaux présents sur la
// planète (identifiant -> nombre, zéro compris). Les défenses ne sont pas renvoyées.
func parseScrapView(by []byte) (map[ogame.ID]int64, error) {
	var rep struct {
		Content map[string]string `json:"content"`
	}
	if err := json.Unmarshal(by, &rep); err != nil {
		return nil, fmt.Errorf("réponse du Ferrailleur illisible : %w", err)
	}
	for _, html := range rep.Content {
		m := reBreakerTechs.FindStringSubmatch(html)
		if m == nil {
			continue
		}
		var techs map[string]struct {
			Amount int64 `json:"amount"`
		}
		if err := json.Unmarshal([]byte(m[1]), &techs); err != nil {
			return nil, fmt.Errorf("liste du Ferrailleur illisible : %w", err)
		}
		out := map[ogame.ID]int64{}
		for k, v := range techs {
			n, err := strconv.ParseInt(k, 10, 64)
			if err != nil {
				continue
			}
			if id := ogame.ID(n); id.IsShip() {
				out[id] = v.Amount
			}
		}
		if len(out) == 0 {
			return nil, errors.New("aucun vaisseau dans la liste du Ferrailleur")
		}
		return out, nil
	}
	return nil, errors.New("la page du Ferrailleur ne contient pas la liste des vaisseaux")
}

// reponseScrap est la réponse du jeu à un calcul ou à une mise à la ferraille.
type reponseScrap struct {
	Error           bool             `json:"error"`
	Success         *bool            `json:"success"`
	Message         string           `json:"message"`
	TechAmount      map[string]int64 `json:"techAmount"`
	AllTechnologies map[string]struct {
		Amount int64 `json:"amount"`
	} `json:"allTechnologies"`
}

func (r reponseScrap) refuse() bool { return r.Error || (r.Success != nil && !*r.Success) }

// restants donne les quantités de vaisseaux annoncées par le jeu.
func (r reponseScrap) restants() map[ogame.ID]int64 {
	out := map[ogame.ID]int64{}
	for k, v := range r.AllTechnologies {
		if n, err := strconv.ParseInt(k, 10, 64); err == nil && ogame.ID(n).IsShip() {
			out[ogame.ID(n)] = v.Amount
		}
	}
	return out
}

// verifierCalcul compare la réponse du jeu à ce qui est demandé : le jeu doit proposer exactement
// ces nombres, et annoncer les mêmes quantités présentes que la liste lue (sinon la planète n'est
// pas celle qu'on croit, ou des vaisseaux ont bougé : on n'envoie rien).
func verifierCalcul(r reponseScrap, demande, avant map[ogame.ID]int64) error {
	if r.refuse() {
		return fmt.Errorf("le jeu a refusé le calcul (%s)", r.Message)
	}
	if len(r.TechAmount) != len(demande) {
		return errors.New("le jeu ne propose pas les nombres demandés")
	}
	for id, n := range demande {
		if r.TechAmount[strconv.FormatInt(int64(id), 10)] != n {
			return errors.New("le jeu ne propose pas les nombres demandés")
		}
	}
	rest := r.restants()
	for id, n := range avant {
		if v, ok := rest[id]; !ok || v != n {
			return errors.New("les quantités du jeu ont changé depuis la lecture : rien n'est ferraillé")
		}
	}
	return nil
}

func (b *OGame) getScrapShips(celestialID ogame.CelestialID) (map[ogame.ID]int64, error) {
	var lastErr error
	for essai := 0; essai < 2; essai++ {
		vals := url.Values{"page": {"ingame"}, "component": {"trader"}, "action": {"scrap"}, "ajax": {"1"}}
		payload := url.Values{"action": {"scrap"}, "token": {b.cache.token}, "ajax": {"1"}}
		by, err := b.postPageContent(vals, payload, ChangePlanet(celestialID))
		if err != nil {
			return nil, err
		}
		ships, err := parseScrapView(by)
		if err == nil {
			return ships, nil
		}
		lastErr = err
		if essai == 0 {
			// Jeton périmé : le jeu renvoie alors la page Marchands sans liste. Une lecture de la
			// page Marchands donne un jeton neuf.
			if _, err := b.getPageContent(url.Values{"page": {"ingame"}, "component": {"trader"}}, ChangePlanet(celestialID)); err != nil {
				return nil, err
			}
		}
	}
	return nil, lastErr
}

func (b *OGame) scrapTrade(celestialID ogame.CelestialID, last ogame.ID, trade map[ogame.ID]int64, final bool) (reponseScrap, error) {
	var rep reponseScrap
	payload := url.Values{
		"action":     {"scraptrade"},
		"lastTechId": {strconv.FormatInt(int64(last), 10)},
		"token":      {b.cache.token},
	}
	for id, n := range trade {
		payload.Set("trade["+strconv.FormatInt(int64(id), 10)+"]", strconv.FormatInt(n, 10))
	}
	opts := []Option{ChangePlanet(celestialID)}
	if final {
		payload.Set("finishTrade", "1")
		opts = append(opts, SkipRetry) // ne jamais renvoyer un ferraillage
	}
	by, err := b.postPageContent(url.Values{"page": {"ingame"}, "component": {"trader"}, "asJson": {"1"}}, payload, opts...)
	if err != nil {
		return rep, err
	}
	if err := json.Unmarshal(by, &rep); err != nil {
		return rep, fmt.Errorf("réponse du Ferrailleur illisible : %w", err)
	}
	return rep, nil
}

// scrapShips met à la ferraille les vaisseaux du plan (identifiant -> nombre) sur une planète et
// renvoie les quantités qui restent d'après le jeu. Rien n'est envoyé si une vérification échoue.
func (b *OGame) scrapShips(celestialID ogame.CelestialID, plan map[ogame.ID]int64) (map[ogame.ID]int64, error) {
	if len(plan) == 0 {
		return nil, errors.New("rien à ferrailler")
	}
	ids := make([]ogame.ID, 0, len(plan))
	for id, n := range plan {
		if !id.IsShip() || n <= 0 {
			return nil, fmt.Errorf("ferraillage refusé : %v x%d n'est pas un vaisseau à ferrailler", id, n)
		}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	avant, err := b.getScrapShips(celestialID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if avant[id] < plan[id] {
			return nil, fmt.Errorf("il n'y a que %d %v sur la planète : rien n'est ferraillé", avant[id], id)
		}
	}
	cumul := map[ogame.ID]int64{}
	for _, id := range ids { // comme le jeu : un calcul à chaque vaisseau saisi
		cumul[id] = plan[id]
		rep, err := b.scrapTrade(celestialID, id, cumul, false)
		if err != nil {
			return nil, err
		}
		if err := verifierCalcul(rep, cumul, avant); err != nil {
			return nil, err
		}
	}
	rep, err := b.scrapTrade(celestialID, ids[len(ids)-1], cumul, true)
	if err != nil {
		return nil, fmt.Errorf("réponse du jeu inconnue, vérifier dans le jeu (%w)", err)
	}
	if rep.refuse() {
		return nil, fmt.Errorf("le jeu a refusé le ferraillage (%s)", rep.Message)
	}
	return rep.restants(), nil
}

// GetScrapShips lit les vaisseaux présents sur une planète, tels que le Ferrailleur les propose
// (lecture seule).
func (b *OGame) GetScrapShips(celestialID ogame.CelestialID) (map[ogame.ID]int64, error) {
	p := b.withPriority(taskRunner.Normal)
	p.begin("GetScrapShips")
	defer p.done()
	return b.getScrapShips(celestialID)
}

// ScrapShips met à la ferraille les vaisseaux du plan (identifiant -> nombre) : action définitive.
// Elle renvoie les quantités de vaisseaux qui restent d'après le jeu.
func (b *OGame) ScrapShips(celestialID ogame.CelestialID, plan map[ogame.ID]int64) (map[ogame.ID]int64, error) {
	p := b.withPriority(taskRunner.Normal)
	p.begin("ScrapShips")
	defer p.done()
	return b.scrapShips(celestialID, plan)
}
