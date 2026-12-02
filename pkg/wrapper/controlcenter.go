package wrapper

// Centre de contrôle du Scanner d'IA (page Orion, onglet « Centre de contrôle ») : niveaux des
// bâtiments de la planète et lancement d'une amélioration.
//
// Ce qui a été observé sur le vrai jeu (univers Galileo, 02/12/2026), en lecture seule :
//   - l'onglet est chargé par GET page=ingame&component=orion&action=fetchControlCenter&ajax=1,
//     avec cp=<planète> : la planète active de la session est celle de cp ;
//   - la réponse est du JSON {"content":{"orion":"<html>"},…} ; le HTML contient, dans
//     #technologies, un <li class="technology" data-technology="4001".."4007" data-status="on">
//     par bâtiment, avec le niveau actuel dans span.level[data-value] (et span.stockAmount) ;
//     data-status vaut « on » quand on peut développer, autre chose sinon (comme « disabled »
//     sur la page Ressources quand il manque des ressources) ;
//   - la page définit `window.token = '…'` ; le bouton « développer » appelle la fonction du jeu
//     buildListActionBuild(technologyId, amount, mode, …) : POST sur
//     page=componentOnly&component=buildlistactions&action=scheduleEntry&asJson=1 avec
//     technologyId, amount=1, mode=1, token (+ planetId si donné), comme pour les autres
//     bâtiments ;
//   - le coût et la durée se lisent comme pour les autres bâtiments (technologydetails).
//
// Le lancement dépense de vraies ressources : il n'est jamais renvoyé automatiquement (SkipRetry),
// et la réponse du jeu est lue pour savoir s'il l'a accepté. Le lancement réel n'a pas été essayé
// pendant le développement (accord de l'utilisateur nécessaire).

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/taskRunner"
)

// ControlCenterBuilding est un bâtiment du centre de contrôle sur une planète.
type ControlCenterBuilding struct {
	ID      ogame.ID
	Level   int64
	Enabled bool // le jeu laisse développer maintenant (data-status="on")
}

// ControlCenter est ce que la page du centre de contrôle dit d'une planète.
type ControlCenter struct {
	Buildings map[ogame.ID]ControlCenterBuilding
	token     string
}

var reControlCenterToken = regexp.MustCompile(`window\.token\s*=\s*['"]([^'"]+)['"]`)

// parseControlCenter lit la réponse du jeu à l'onglet « Centre de contrôle ».
func parseControlCenter(by []byte) (ControlCenter, error) {
	out := ControlCenter{Buildings: map[ogame.ID]ControlCenterBuilding{}}
	var rep struct {
		Content struct {
			Orion string `json:"orion"`
		} `json:"content"`
	}
	if err := json.Unmarshal(by, &rep); err != nil {
		return out, fmt.Errorf("centre de contrôle illisible : %w", err)
	}
	if rep.Content.Orion == "" {
		return out, errors.New("la réponse du jeu ne contient pas le centre de contrôle")
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rep.Content.Orion))
	if err != nil {
		return out, fmt.Errorf("centre de contrôle illisible : %w", err)
	}
	doc.Find("#technologies li.technology").Each(func(_ int, s *goquery.Selection) {
		n, err := strconv.ParseInt(s.AttrOr("data-technology", ""), 10, 64)
		if err != nil {
			return
		}
		lvl, err := strconv.ParseInt(strings.TrimSpace(s.Find("span.level").AttrOr("data-value", "")), 10, 64)
		if err != nil {
			return
		}
		out.Buildings[ogame.ID(n)] = ControlCenterBuilding{ID: ogame.ID(n), Level: lvl, Enabled: s.AttrOr("data-status", "") == "on"}
	})
	if len(out.Buildings) == 0 {
		return out, errors.New("aucun bâtiment dans le centre de contrôle")
	}
	if m := reControlCenterToken.FindStringSubmatch(rep.Content.Orion); m != nil {
		out.token = m[1]
	}
	return out, nil
}

func (b *OGame) fetchControlCenter(celestialID ogame.CelestialID) (ControlCenter, error) {
	by, err := b.getPageContent(url.Values{
		"page": {"ingame"}, "component": {"orion"}, "action": {"fetchControlCenter"}, "ajax": {"1"},
	}, ChangePlanet(celestialID))
	if err != nil {
		return ControlCenter{}, err
	}
	return parseControlCenter(by)
}

// reponseConstruction est la réponse du jeu à une demande de construction.
type reponseConstruction struct {
	Status string `json:"status"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// refus donne la raison du refus du jeu, ou "" s'il a accepté.
func (r reponseConstruction) refus() string {
	if r.Status == "success" {
		return ""
	}
	if len(r.Errors) > 0 && r.Errors[0].Message != "" {
		return r.Errors[0].Message
	}
	return "réponse « " + r.Status + " »"
}

func (b *OGame) buildControlCenter(celestialID ogame.CelestialID, id ogame.ID) error {
	cc, err := b.fetchControlCenter(celestialID)
	if err != nil {
		return err
	}
	bat, ok := cc.Buildings[id]
	if !ok {
		return fmt.Errorf("le bâtiment %d n'est pas dans le centre de contrôle", id)
	}
	if !bat.Enabled {
		return errors.New("le jeu ne permet pas de développer ce bâtiment pour l'instant")
	}
	if cc.token == "" {
		return errors.New("jeton du centre de contrôle introuvable")
	}
	by, err := b.postPageContent(
		url.Values{"page": {"componentOnly"}, "component": {"buildlistactions"}, "action": {"scheduleEntry"}, "asJson": {"1"}},
		url.Values{
			"technologyId": {strconv.FormatInt(int64(id), 10)},
			"amount":       {"1"},
			"mode":         {"1"},
			"token":        {cc.token},
			"planetId":     {strconv.FormatInt(int64(celestialID), 10)},
		}, ChangePlanet(celestialID), SkipRetry) // ne jamais renvoyer une construction
	if err != nil {
		return fmt.Errorf("réponse du jeu inconnue, vérifier dans le jeu (%w)", err)
	}
	var rep reponseConstruction
	if err := json.Unmarshal(by, &rep); err != nil {
		return fmt.Errorf("réponse du jeu illisible, vérifier dans le jeu (%w)", err)
	}
	if r := rep.refus(); r != "" {
		return fmt.Errorf("le jeu a refusé (%s)", r)
	}
	return nil
}

// GetControlCenter lit les niveaux des bâtiments du centre de contrôle d'une planète (lecture seule).
func (b *OGame) GetControlCenter(celestialID ogame.CelestialID) (ControlCenter, error) {
	p := b.withPriority(taskRunner.Normal)
	p.begin("GetControlCenter")
	defer p.done()
	return b.fetchControlCenter(celestialID)
}

// BuildControlCenter développe d'un niveau un bâtiment du centre de contrôle : dépense de vraies ressources.
func (b *OGame) BuildControlCenter(celestialID ogame.CelestialID, id ogame.ID) error {
	p := b.withPriority(taskRunner.Normal)
	p.begin("BuildControlCenter")
	defer p.done()
	return b.buildControlCenter(celestialID, id)
}

// Level donne le niveau d'un bâtiment du centre de contrôle (0 s'il n'est pas dans la liste).
func (c ControlCenter) Level(id ogame.ID) int64 { return c.Buildings[id].Level }
