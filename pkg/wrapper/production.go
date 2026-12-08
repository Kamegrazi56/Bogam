package wrapper

// Lecture de deux pages du jeu qui servent à la page « Construire » (GRAZI-208) :
//
//  1. « Paramétrage de la production » (component=resourcesettings, avec cp=<planète>) : le détail
//     de la production par heure d'une planète, une ligne par source. Observé sur le vrai jeu
//     (univers Galileo, 08/12/2026), en lecture seule :
//     - chaque ligne est un <tr data-techid="…"> dont la première cellule (td.label) donne le nom et
//     « (Niveau n) » ou « (Nombre : n/m) », suivie de quatre cellules td[data-resourceidx] =
//     metal, crystal, deuterium, energy ; la valeur exacte est dans l'attribut title du <span>
//     (le texte affiché est abrégé : « 1M ») ;
//     - nombres au format du jeu : points pour les milliers, virgule pour les décimales
//     (« 152.498,360 ») ;
//     - tous les bonus (Plasma, Géologue, officiers, foreuses, bonus technologique de forme de
//     vie, certains bâtiments de forme de vie…) sont des parts de la ligne de la mine : le
//     Géologue vaut 10 % de la mine, un niveau de Plasma 1 % (métal), etc. ;
//     - la ligne « Total par heure » n'a pas de data-techid.
//  2. « Tous les bonus forme de vie » (component=lfbonuses) : pour chaque ressource, chaque planète
//     et chaque technologie de forme de vie posée dans un emplacement : case, niveau, nom et bonus
//     total en pourcentage (« 1,29% »). Ce bonus est global : la somme de toutes les planètes
//     s'applique à la production de toutes les planètes.
//
// Rien n'est écrit dans le jeu : ce sont deux lectures.

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/taskRunner"
)

// LigneProduction est une source de la production d'une planète (par heure).
type LigneProduction struct {
	ID        ogame.ID // data-techid : 1 mine de métal, 2 cristal, 3 deutérium, 122 Plasma, 1006 bonus de forme de vie…
	Libelle   string
	Niveau    int64 // « (Niveau n) » ; 0 si la ligne n'en a pas
	APalier   bool  // la ligne a un niveau (« Niveau n ») : sinon c'est un nombre (foreuses, satellites) ou rien
	Metal     float64
	Cristal   float64
	Deuterium float64
	Energie   float64
}

// ProductionPlanete est le détail de la production d'une planète.
type ProductionPlanete struct {
	Lignes []LigneProduction
}

// Ligne donne la ligne d'une source (ok=false si la page ne la montre pas).
func (p ProductionPlanete) Ligne(id ogame.ID) (LigneProduction, bool) {
	for _, l := range p.Lignes {
		if l.ID == id {
			return l, true
		}
	}
	return LigneProduction{}, false
}

// Ressource donne la valeur de la ligne pour une ressource : "metal", "crystal" ou "deuterium".
func (l LigneProduction) Ressource(r string) float64 {
	switch r {
	case "metal":
		return l.Metal
	case "crystal":
		return l.Cristal
	case "deuterium":
		return l.Deuterium
	}
	return 0
}

var (
	reNiveauLigne = regexp.MustCompile(`\(Niveau\s+([\d.]+)\)`)
	reAvantParen  = regexp.MustCompile(`\s*\(.*$`)
)

// nombreJeu lit un nombre écrit à la manière du jeu : « 1.558.065,501 » → 1558065.501.
func nombreJeu(s string) (float64, error) {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, ".", "")
	s = strings.ReplaceAll(s, ",", ".")
	return strconv.ParseFloat(s, 64)
}

// parseProduction lit la page « Paramétrage de la production » d'une planète.
func parseProduction(by []byte) (ProductionPlanete, error) {
	var out ProductionPlanete
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(by)))
	if err != nil {
		return out, fmt.Errorf("production illisible : %w", err)
	}
	var erreur error
	doc.Find("tr[data-techid]").Each(func(_ int, tr *goquery.Selection) {
		id, err := strconv.ParseInt(tr.AttrOr("data-techid", ""), 10, 64)
		if err != nil {
			return
		}
		l := LigneProduction{ID: ogame.ID(id)}
		libelle := strings.Join(strings.Fields(tr.Find("td.label").Text()), " ")
		if m := reNiveauLigne.FindStringSubmatch(libelle); m != nil {
			if n, err := nombreJeu(m[1]); err == nil {
				l.Niveau, l.APalier = int64(n), true
			}
		}
		l.Libelle = reAvantParen.ReplaceAllString(libelle, "")
		vus := 0
		tr.Find("td[data-resourceidx]").Each(func(_ int, td *goquery.Selection) {
			txt, ok := td.Find("span").Attr("title")
			if !ok {
				txt = td.Text()
			}
			v, err := nombreJeu(txt)
			if err != nil {
				erreur = fmt.Errorf("valeur illisible « %s » (ligne %d)", strings.TrimSpace(txt), id)
				return
			}
			vus++
			switch td.AttrOr("data-resourceidx", "") {
			case "metal":
				l.Metal = v
			case "crystal":
				l.Cristal = v
			case "deuterium":
				l.Deuterium = v
			case "energy":
				l.Energie = v
			default:
				vus--
			}
		})
		if vus > 0 {
			out.Lignes = append(out.Lignes, l)
		}
	})
	if erreur != nil {
		return out, erreur
	}
	if len(out.Lignes) == 0 {
		return out, fmt.Errorf("aucune ligne de production dans la page")
	}
	return out, nil
}

// GetProductionPlanete lit le détail de la production par heure d'une planète (lecture seule).
func (b *OGame) GetProductionPlanete(celestialID ogame.CelestialID) (ProductionPlanete, error) {
	p := b.withPriority(taskRunner.Normal)
	p.begin("GetProductionPlanete")
	defer p.done()
	by, err := b.getPageContent(url.Values{"page": {"ingame"}, "component": {"resourcesettings"}}, ChangePlanet(celestialID))
	if err != nil {
		return ProductionPlanete{}, err
	}
	return parseProduction(by)
}

// BonusTech est une technologie de forme de vie posée dans un emplacement d'une planète, avec son
// bonus sur une ressource.
type BonusTech struct {
	Planete   ogame.CelestialID
	Ressource string // "metal", "crystal", "deuterium" ou RessourceExpedition
	Case      int64
	Niveau    int64
	ID        ogame.ID
	Nom       string
	Total     float64 // bonus total de cette technologie, en fraction (0,0129 = 1,29 %)
}

var (
	reTechLf   = regexp.MustCompile(`(?i)^lifeformtech(\d+)$`)
	rePourcent = regexp.MustCompile(`^-?[\d.,]+\s*%$`)
)

// RessourceExpedition : valeur de BonusTech.Ressource pour les technologies qui augmentent les
// ressources trouvées en expédition (page « Tous les bonus forme de vie », « Technologie
// d'expédition » > « Bonus en trouvant des ressources », clé ResultBooster).
const RessourceExpedition = "expedition"

// parseBonusTechs lit la page « Tous les bonus forme de vie » : la partie « Bonus de ressources »
// (métal, cristal, deutérium) et, si elle est là, la partie « Technologie d'expédition » >
// « Bonus en trouvant des ressources ».
func parseBonusTechs(by []byte) ([]BonusTech, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(by)))
	if err != nil {
		return nil, fmt.Errorf("bonus de forme de vie illisibles : %w", err)
	}
	categorie := func(cle string) *goquery.Selection {
		return doc.Find(`technology-bonus-category`).FilterFunction(func(_ int, s *goquery.Selection) bool {
			return s.Find(`bonus-item-heading[data-toggable="`+cle+`"]`).Length() > 0
		}).First()
	}
	cat := categorie("resources")
	if cat.Length() == 0 {
		return nil, fmt.Errorf("la page ne contient pas les bonus de ressources")
	}
	var out []BonusTech
	for _, res := range []string{"metal", "crystal", "deuterium"} {
		out = append(out, lireBonusSection(cat, res, res)...)
	}
	if exp := categorie("expedition"); exp.Length() > 0 {
		out = append(out, lireBonusSection(exp, "ResultBooster", RessourceExpedition)...)
	}
	return out, nil
}

// lireBonusSection lit une sous-partie (clé data-toggable) d'une catégorie : pour chaque planète,
// les technologies posées avec leur case, leur niveau et leur bonus.
func lireBonusSection(cat *goquery.Selection, cle, ressource string) []BonusTech {
	var out []BonusTech
	bloc := cat.Find(`bonus-item-content[data-toggable-target="` + cle + `"]`).First()
	bloc.Find(`inner-bonus-item-heading`).Each(func(_ int, ent *goquery.Selection) {
		pid, err := strconv.ParseInt(ent.AttrOr("data-toggable", ""), 10, 64)
		if err != nil {
			return // l'en-tête de la sous-partie elle-même
		}
		contenu := bloc.Find(`bonus-item-content[data-toggable-target="` + strconv.FormatInt(pid, 10) + `"]`).First()
		contenu.Find("space-object-technology").Each(func(_ int, ligne *goquery.Selection) {
			cases := ligne.Find("space-object-technology-item")
			if cases.Length() < 4 {
				return
			}
			// Dans la page, l'identifiant est un nom d'attribut : <technology-icon lifeform lifeformTech11202 …>.
			var id int64
			for _, n := range ligne.Find("technology-icon").First().Nodes {
				for _, a := range n.Attr {
					if m := reTechLf.FindStringSubmatch(a.Key); m != nil {
						id, _ = strconv.ParseInt(m[1], 10, 64)
					}
				}
			}
			if id == 0 {
				return // ligne d'en-tête (Case, Niveau, Technologie, Total)
			}
			cs, e1 := nombreJeu(cases.Eq(0).Text())
			niv, e2 := nombreJeu(cases.Eq(1).Text())
			totalTxt := strings.TrimSpace(cases.Eq(cases.Length() - 1).Text())
			if !rePourcent.MatchString(totalTxt) {
				return
			}
			tot, e3 := nombreJeu(strings.TrimSuffix(totalTxt, "%"))
			if e1 != nil || e2 != nil || e3 != nil {
				return
			}
			nom := strings.Join(strings.Fields(cases.Eq(2).Find("div").First().Text()), " ")
			out = append(out, BonusTech{
				Planete: ogame.CelestialID(pid), Ressource: ressource, Case: int64(cs), Niveau: int64(niv),
				ID: ogame.ID(id), Nom: nom, Total: tot / 100,
			})
		})
	})
	return out
}

// GetBonusTechsRessources lit les technologies de forme de vie qui augmentent la production, avec
// leur niveau et leur bonus actuel (lecture seule).
func (b *OGame) GetBonusTechsRessources() ([]BonusTech, error) {
	p := b.withPriority(taskRunner.Normal)
	p.begin("GetBonusTechsRessources")
	defer p.done()
	by, err := b.getPageContent(url.Values{"page": {"ingame"}, "component": {"lfbonuses"}})
	if err != nil {
		return nil, err
	}
	return parseBonusTechs(by)
}

// ParseProduction et ParseBonusTechs : lecture d'une page déjà chargée (pour les tests d'autres paquets).
func ParseProduction(by []byte) (ProductionPlanete, error) { return parseProduction(by) }
func ParseBonusTechs(by []byte) ([]BonusTech, error)       { return parseBonusTechs(by) }
