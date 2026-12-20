package wrapper

import (
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/parser"
	"github.com/alaingilbert/ogame/pkg/taskRunner"
)

// NiveauVie conserve le libellé dans la langue du compte.
type NiveauVie struct {
	ID     ogame.ID
	Nom    string
	Niveau int64
}

func niveauxVie(doc *goquery.Document, recherches bool) []NiveauVie {
	var lignes []NiveauVie
	doc.Find("li.technology[data-technology]").Each(func(_ int, s *goquery.Selection) {
		num, err := strconv.ParseInt(s.AttrOr("data-technology", ""), 10, 64)
		id := ogame.ID(num)
		if err != nil || (recherches && !id.IsLfTech()) || (!recherches && !id.IsLfBuilding()) {
			return
		}
		niveau, err := strconv.ParseInt(s.Find("span.level").First().AttrOr("data-value", ""), 10, 64)
		if err != nil {
			return
		} // Un emplacement vide ne vaut pas un niveau zéro.
		nom := strings.TrimSpace(s.AttrOr("aria-label", s.AttrOr("title", "")))
		if nom == "" {
			nom = id.String()
			if obj := ogame.Objs.ByID(id); obj != nil {
				nom = obj.GetName()
			}
		}
		lignes = append(lignes, NiveauVie{id, nom, niveau})
	})
	return lignes
}

// NiveauxVie lit une seule page, bâtiments ou recherches, sans changer les choix de l'arbre.
func (b *OGame) NiveauxVie(id ogame.CelestialID, recherches bool) ([]NiveauVie, error) {
	p := b.withPriority(taskRunner.Normal)
	p.begin("NiveauxVie")
	defer p.done()
	if recherches {
		page, err := getPage[parser.LfResearchPage](b, ChangePlanet(id))
		if err != nil {
			return nil, err
		}
		return niveauxVie(page.GetDoc(), true), nil
	}
	page, err := getPage[parser.LfBuildingsPage](b, ChangePlanet(id))
	if err != nil {
		return nil, err
	}
	return niveauxVie(page.GetDoc(), false), nil
}
