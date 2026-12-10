// Package construire : page « Construire » de Bogam (GRAZI-208). Elle classe les améliorations de
// production par temps d'amortissement, sur le modèle du tableur d'optimisation Ogame : pour chaque
// amélioration possible, coût (converti en « équivalent métal ») divisé par le gain de production
// par jour. Plus le temps est court, plus l'amélioration est rentable.
//
// Le classement ne lance AUCUNE construction ni recherche : il lit le jeu et affiche une liste. Le
// bouton « Construire » d'une ligne (plan.go, execution.go) agit dès le clic, quand les ressources suffisent.
//
// Méthode : au lieu de recopier des tables, le bot lit dans le jeu les chiffres exacts de chaque
// planète (page « Paramétrage de la production ») et les bonus de forme de vie (page « Tous les
// bonus forme de vie »), puis applique des règles simples :
//
//   - tous les bonus de production (Plasma, Géologue, officiers, foreuses, forme de vie…) sont des
//     parts de la ligne de la mine. Une mine qui passe du niveau n à n+1 gagne donc
//     (n+1)·1,1^(n+1) / (n·1,1^n) − 1 de sa ligne, multiplié par (1 + somme des bonus) ;
//   - un niveau de Plasma ajoute, sur chaque planète, la ligne Plasma divisée par le niveau ;
//   - un bâtiment de forme de vie qui produit ajoute la part de mine mesurée par niveau ;
//   - une technologie de forme de vie ajoute son bonus par niveau (bonus actuel / niveau) à la
//     production de toutes les planètes (le bonus est global).
//
// Les coûts ne sont PAS lus dans le jeu : ils viennent de la formule du jeu (bibliothèque ogame).
// Comparée au jeu sur une planète réelle (08/12/2026), elle est exacte au chiffre près pour les mines
// et les bâtiments de forme de vie ; pour les recherches, le jeu demande moins : 95 % de la formule
// pour les recherches de forme de vie, 91,35 % pour le Plasma (réductions de forme de vie). Ces
// recherches sont donc légèrement surestimées, ce que la page dit (voir NoteRecherche).
//
// Ce qui n'est pas pris en compte (dit sur la page) : l'énergie consommée en plus, la limite des
// foreuses qui monte avec les mines, les bâtiments de forme de vie qui améliorent le bonus
// technologique (effet indirect), les technologies jamais montées (effet inconnu), et la
// population demandée par les bâtiments de forme de vie.
package construire

import (
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// Parametres sont les réglages saisis à la main sur la page.
type Parametres struct {
	// Taux d'échange du marchand (métal : cristal : deutérium), comme dans le tableur (3 : 2 : 1).
	// Ils servent à convertir cristal et deutérium en « équivalent métal ».
	TauxMetal     float64 `json:"tauxMetal"`
	TauxCristal   float64 `json:"tauxCristal"`
	TauxDeuterium float64 `json:"tauxDeuterium"`
	// BonusExpeditionAutre : bonus de ressources d'expédition qui ne viennent PAS de la forme de vie
	// (classe du personnage, objets…), en pourcentage, additionnés à ceux de la forme de vie. Le jeu ne
	// les donne pas dans la page des bonus : à saisir à la main (0 si aucun).
	BonusExpeditionAutre float64 `json:"bonusExpeditionAutre"`
	// RepriseH : heures entre deux essais pour les planètes d'un plan qui attendent des
	// ressources (0 : pas de nouvel essai).
	RepriseH int `json:"repriseH"`
}

// ParDefaut : les taux du tableur d'origine (3 : 2 : 1), un nouvel essai toutes les 2 heures.
func ParDefaut() Parametres {
	return Parametres{TauxMetal: 3, TauxCristal: 2, TauxDeuterium: 1, RepriseH: 2}
}

// Valider refuse les taux absents, négatifs ou absurdes.
func (p Parametres) Valider() error {
	for _, t := range []float64{p.TauxMetal, p.TauxCristal, p.TauxDeuterium} {
		if math.IsNaN(t) || math.IsInf(t, 0) || t <= 0 || t > 1000 {
			return errors.New("les taux d'échange doivent être des nombres entre 0 et 1000 (par exemple 3, 2 et 1)")
		}
	}
	if b := p.BonusExpeditionAutre; math.IsNaN(b) || math.IsInf(b, 0) || b < 0 || b > 1000 {
		return errors.New("les autres bonus d'expédition doivent être un pourcentage entre 0 et 1000 (0 s'il n'y en a pas)")
	}
	if p.RepriseH < 0 || p.RepriseH > 48 {
		return errors.New("le délai entre deux essais doit être un nombre d'heures entre 0 et 48 (0 : pas de nouvel essai)")
	}
	return nil
}

// Equivalent convertit des ressources en équivalent métal.
func (p Parametres) Equivalent(m, c, d float64) float64 {
	return m + c*p.TauxMetal/p.TauxCristal + d*p.TauxMetal/p.TauxDeuterium
}

// Planete est une planète du joueur (les lunes n'ont ni mines ni forme de vie).
type Planete struct {
	ID    ogame.CelestialID
	Nom   string
	Coord ogame.Coordinate
}

// Jeu est ce que le calcul lit dans le jeu (lecture seule).
type Jeu interface {
	Planetes() ([]Planete, error)
	Production(id ogame.CelestialID) (wrapper.ProductionPlanete, error)
	BonusTechs() ([]wrapper.BonusTech, error)
	// Expeditions lit les derniers résultats d'expédition (messages du jeu).
	Expeditions() (wrapper.ResultatsExpedition, error)
	// EnConstruction donne les améliorations en cours sur une planète (bâtiment, recherche, forme de vie).
	EnConstruction(id ogame.CelestialID) ([]ogame.ID, error)
}

// Ligne est une amélioration classée.
type Ligne struct {
	Type          string            `json:"type"` // mine, plasma, batiment_lf, tech_lf
	Planete       ogame.CelestialID `json:"planete"`
	PlaneteNom    string            `json:"planeteNom"`
	Coord         string            `json:"coord"`
	ID            ogame.ID          `json:"id"`
	Nom           string            `json:"nom"`
	Niveau        int64             `json:"niveau"` // niveau actuel ; l'amélioration le monte d'un
	Cout          ogame.Resources   `json:"-"`
	CoutM         int64             `json:"coutM"`
	CoutC         int64             `json:"coutC"`
	CoutD         int64             `json:"coutD"`
	CoutEq        float64           `json:"coutEq"`
	GainJourM     float64           `json:"gainJourM"`
	GainJourC     float64           `json:"gainJourC"`
	GainJourD     float64           `json:"gainJourD"`
	GainJourEq    float64           `json:"gainJourEq"`
	GainExpeEq    float64           `json:"gainExpeJourEq,omitempty"` // part du gain qui vient des expéditions (équivalent métal par jour)
	Amortissement float64           `json:"amortissement"`            // en jours
	Note          string            `json:"note,omitempty"`
	// EnConstruction : cette amélioration est déjà en cours sur cette planète.
	EnConstruction bool `json:"enConstruction,omitempty"`
}

// NonClasse est une amélioration qu'on n'a pas pu chiffrer, avec la raison.
type NonClasse struct {
	Nom        string `json:"nom"`
	PlaneteNom string `json:"planeteNom,omitempty"`
	Raison     string `json:"raison"`
}

// Resultat est le classement, du plus rentable au moins rentable.
type Resultat struct {
	Date   time.Time `json:"date"`
	Lignes []Ligne   `json:"lignes"`
	// Groupes : une ligne par amélioration, toutes planètes confondues (c'est ce que la page affiche).
	Groupes    []Groupe    `json:"groupes"`
	NonClasses []NonClasse `json:"nonClasses"`
	// Planetes et Appels : nombre de planètes lues et d'appels au jeu faits.
	Planetes int `json:"planetes"`
	Appels   int `json:"appels"`
	// Expedition : ce qui a été mesuré sur les expéditions (nil si la lecture a échoué).
	Expedition *ResumeExpedition `json:"expedition,omitempty"`
}

// ResumeExpedition : le revenu d'expédition mesuré et les bonus qui servent au calcul.
type ResumeExpedition struct {
	Expeditions  int     `json:"expeditions"`  // résultats lus
	Heures       float64 `json:"heures"`       // période couverte
	RevenuJourEq float64 `json:"revenuJourEq"` // butin moyen par jour, en équivalent métal
	RevenuJourM  float64 `json:"revenuJourM"`
	RevenuJourC  float64 `json:"revenuJourC"`
	RevenuJourD  float64 `json:"revenuJourD"`
	BonusLf      float64 `json:"bonusLf"`    // bonus de forme de vie sur les ressources trouvées (0,13 = 13 %)
	BonusAutre   float64 `json:"bonusAutre"` // autres bonus saisis à la main
}

// Seuils sous lesquels la mesure du revenu d'expédition n'est pas jugée fiable.
const (
	ExpeditionsMin = 20
	HeuresMin      = 12.0
)

// Progres est appelé pendant le calcul : étape en cours, faites, total prévu.
type Progres func(etape string, faites, total int)

const (
	idMineMetal   = ogame.MetalMineID
	idMineCristal = ogame.CrystalMineID
	idMineDeut    = ogame.DeuteriumSynthesizerID
)

// Lignes de la page de production qui ne sont PAS des bonus proportionnels à la mine : les mines
// elles-mêmes, les centrales d'énergie (la fusion consomme du deutérium) et les satellites.
func estSourceNonBonus(id ogame.ID) bool {
	switch id {
	case ogame.MetalMineID, ogame.CrystalMineID, ogame.DeuteriumSynthesizerID,
		ogame.SolarPlantID, ogame.FusionReactorID, ogame.SolarSatelliteID:
		return true
	}
	return false
}

var ressources = []string{"metal", "crystal", "deuterium"}

// g est la forme de la production d'une mine selon son niveau : niveau × 1,1^niveau.
func g(n int64) float64 { return float64(n) * math.Pow(1.1, float64(n)) }

// planeteCalc garde ce qu'on sait d'une planète pendant le calcul.
type planeteCalc struct {
	Planete
	prod wrapper.ProductionPlanete
	// ligneMine[r] : ligne de la mine de la ressource r (production brute par heure).
	ligneMine  map[string]float64
	niveauMine map[string]int64
	enCours    map[ogame.ID]bool // améliorations en construction
}

func idMine(r string) ogame.ID {
	switch r {
	case "metal":
		return idMineMetal
	case "crystal":
		return idMineCristal
	}
	return idMineDeut
}

// multiplicateur : 1 + somme des bonus de la planète pour la ressource r, divisée par la mine.
func (p *planeteCalc) multiplicateur(r string) float64 {
	mine := p.ligneMine[r]
	if mine <= 0 {
		return 1
	}
	somme := 0.0
	for _, l := range p.prod.Lignes {
		if estSourceNonBonus(l.ID) {
			continue
		}
		if v := l.Ressource(r); v > 0 {
			somme += v
		}
	}
	return 1 + somme/mine
}

// Analyser lit le jeu et classe les améliorations. Rien n'est lancé dans le jeu.
func Analyser(jeu Jeu, par Parametres, progres Progres) (Resultat, error) {
	res := Resultat{Date: time.Now()}
	if err := par.Valider(); err != nil {
		return res, err
	}
	if progres == nil {
		progres = func(string, int, int) {}
	}
	liste, err := jeu.Planetes()
	if err != nil {
		return res, err
	}
	if len(liste) == 0 {
		return res, errors.New("aucune planète connue du robot")
	}
	faites, total := 0, len(liste)+3
	avance := func(etape string) { faites++; progres(etape, faites, total) }
	progres("Lecture des planètes", 0, total)

	planetes := make([]*planeteCalc, 0, len(liste))
	for _, pl := range liste {
		prod, err := jeu.Production(pl.ID)
		res.Appels++
		if err != nil {
			res.NonClasses = append(res.NonClasses, NonClasse{PlaneteNom: nomPlanete(pl), Nom: "Toute la planète", Raison: "production illisible : " + err.Error()})
			avance("Planète " + nomPlanete(pl))
			continue
		}
		pc := &planeteCalc{Planete: pl, prod: prod, ligneMine: map[string]float64{}, niveauMine: map[string]int64{}, enCours: map[ogame.ID]bool{}}
		for _, r := range ressources {
			if l, ok := prod.Ligne(idMine(r)); ok {
				pc.ligneMine[r] = l.Ressource(r)
				pc.niveauMine[r] = l.Niveau
			}
		}
		// File de construction illisible : la planète est comptée comme libre, le plan revérifie avant d'agir.
		if ids, err := jeu.EnConstruction(pl.ID); err != nil {
			log.Printf("Construire : constructions en cours illisibles sur %s : %v", nomPlanete(pl), err)
		} else {
			for _, id := range ids {
				pc.enCours[id] = true
			}
		}
		res.Appels++
		planetes = append(planetes, pc)
		avance("Planète " + nomPlanete(pl))
	}
	res.Planetes = len(planetes)
	if len(planetes) == 0 {
		return res, errors.New("aucune planète lisible : vérifier la connexion du robot")
	}
	techs, err := jeu.BonusTechs()
	res.Appels++
	if err != nil {
		res.NonClasses = append(res.NonClasses, NonClasse{Nom: "Technologies de forme de vie", Raison: "page des bonus illisible : " + err.Error()})
		techs = nil
	}
	avance("Bonus de forme de vie")

	// Revenu d'expédition mesuré sur les derniers résultats : il sert à chiffrer ce que rapportent les
	// recherches de forme de vie qui augmentent les ressources trouvées.
	resume, gainExpe, nonExpe := mesurerExpeditions(jeu, par, techs, &res.Appels)
	res.Expedition = resume
	res.NonClasses = append(res.NonClasses, nonExpe...)
	avance("Résultats d'expédition")

	// Somme des lignes de mine de toutes les planètes, par ressource : un bonus global de 1 %
	// ajoute 1 % de cette somme à la production.
	sommeMines := map[string]float64{}
	for _, p := range planetes {
		for _, r := range ressources {
			sommeMines[r] += p.ligneMine[r]
		}
	}

	var candidats []candidat
	candidats = append(candidats, candidatsMines(planetes)...)
	cp, np := candidatPlasma(planetes)
	candidats = append(candidats, cp...)
	res.NonClasses = append(res.NonClasses, np...)
	cb, nb := candidatsBatimentsLf(planetes)
	candidats = append(candidats, cb...)
	res.NonClasses = append(res.NonClasses, nb...)
	ct, nt := candidatsTechsLf(planetes, techs, sommeMines, gainExpe)
	candidats = append(candidats, ct...)
	res.NonClasses = append(res.NonClasses, nt...)

	progres("Calcul des coûts", faites, total)
	for _, c := range candidats {
		cout, err := coutFormule(c.ligne.ID, c.ligne.Niveau)
		if err != nil {
			res.NonClasses = append(res.NonClasses, NonClasse{Nom: c.ligne.Nom, PlaneteNom: nomPlanete(c.planete.Planete), Raison: err.Error()})
			continue
		}
		l := c.ligne
		l.Cout = cout
		l.EnConstruction = c.planete.enCours[l.ID]
		l.CoutM, l.CoutC, l.CoutD = cout.Metal, cout.Crystal, cout.Deuterium
		l.CoutEq = par.Equivalent(float64(cout.Metal), float64(cout.Crystal), float64(cout.Deuterium))
		l.GainJourEq = 24 * par.Equivalent(c.gainH[0], c.gainH[1], c.gainH[2])
		l.GainJourM, l.GainJourC, l.GainJourD = 24*c.gainH[0], 24*c.gainH[1], 24*c.gainH[2]
		l.GainExpeEq = 24 * par.Equivalent(c.gainExpeH[0], c.gainExpeH[1], c.gainExpeH[2])
		if l.GainJourEq <= 0 || l.CoutEq <= 0 {
			res.NonClasses = append(res.NonClasses, NonClasse{Nom: l.Nom, PlaneteNom: nomPlanete(c.planete.Planete), Raison: "gain ou coût nul"})
			continue
		}
		l.Amortissement = l.CoutEq / l.GainJourEq
		res.Lignes = append(res.Lignes, l)
	}
	sort.SliceStable(res.Lignes, func(i, j int) bool { return res.Lignes[i].Amortissement < res.Lignes[j].Amortissement })
	res.Groupes = Grouper(res.Lignes)
	avance("Classement")
	return res, nil
}

// NoteRecherche est dite sur chaque recherche : sa formule ne connaît pas la réduction de coût du jeu.
const NoteRecherche = "Coût calculé par la formule : le jeu demande un peu moins (environ 5 % pour une recherche de forme de vie, environ 9 % pour le Plasma), le temps d'amortissement est donc légèrement surestimé."

// coutFormule donne le prix du niveau suivant par la formule du jeu (bibliothèque ogame), sans
// réduction de forme de vie : exact pour les mines et les bâtiments de forme de vie.
func coutFormule(id ogame.ID, niveau int64) (ogame.Resources, error) {
	o := ogame.Objs.ByID(id)
	if o == nil {
		return ogame.Resources{}, fmt.Errorf("formule de coût inconnue pour l'identifiant %d", int64(id))
	}
	return o.GetPrice(niveau+1, ogame.LfBonuses{}), nil
}

// candidat : une amélioration dont on connaît le gain ; son coût est calculé ensuite.
type candidat struct {
	planete *planeteCalc
	ligne   Ligne
	gainH   [3]float64 // gain par heure : métal, cristal, deutérium
	// gainExpeH : la part de gainH qui vient des expéditions.
	gainExpeH [3]float64
}

func nomPlanete(p Planete) string {
	if p.Nom != "" {
		return p.Nom
	}
	return coordTexte(p.Coord)
}

// coordTexte écrit les coordonnées comme le jeu : [galaxie:système:position].
func coordTexte(c ogame.Coordinate) string {
	if c.Galaxy == 0 && c.System == 0 && c.Position == 0 {
		return ""
	}
	return fmt.Sprintf("[%d:%d:%d]", c.Galaxy, c.System, c.Position)
}

func candidatsMines(planetes []*planeteCalc) []candidat {
	var out []candidat
	for _, p := range planetes {
		for i, r := range ressources {
			n := p.niveauMine[r]
			ligne := p.ligneMine[r]
			if n <= 0 || ligne <= 0 {
				continue // niveau 0 : la ligne ne dit rien du gain, on ne devine pas
			}
			gain := ligne * (g(n+1)/g(n) - 1) * p.multiplicateur(r)
			var v [3]float64
			v[i] = gain
			out = append(out, candidat{planete: p, gainH: v, ligne: Ligne{
				Type: "mine", Planete: p.ID, PlaneteNom: nomPlanete(p.Planete), Coord: coordTexte(p.Coord),
				ID: idMine(r), Nom: nomLigne(p, idMine(r), "Mine"), Niveau: n,
			}})
		}
	}
	return out
}

func nomLigne(p *planeteCalc, id ogame.ID, defaut string) string {
	if l, ok := p.prod.Ligne(id); ok && l.Libelle != "" {
		return l.Libelle
	}
	return defaut
}

// candidatPlasma : la recherche Plasma, une seule ligne (la moins chère des planètes sera choisie
// au moment du coût : ici on prend la première planète lisible, et la note le dit).
func candidatPlasma(planetes []*planeteCalc) ([]candidat, []NonClasse) {
	var niveau int64
	var gain [3]float64
	for _, p := range planetes {
		l, ok := p.prod.Ligne(ogame.PlasmaTechnologyID)
		if !ok || !l.APalier || l.Niveau <= 0 {
			continue
		}
		niveau = l.Niveau
		for i, r := range ressources {
			gain[i] += l.Ressource(r) / float64(l.Niveau)
		}
	}
	if niveau <= 0 {
		return nil, []NonClasse{{Nom: "Technologie Plasma", Raison: "niveau 0 : le gain par niveau ne peut pas être mesuré"}}
	}
	return []candidat{{planete: planetes[0], gainH: gain, ligne: Ligne{
		Type: "plasma", Planete: planetes[0].ID, PlaneteNom: "Toutes (recherche)", ID: ogame.PlasmaTechnologyID,
		Nom: nomLigne(planetes[0], ogame.PlasmaTechnologyID, "Technologie Plasma"), Niveau: niveau,
		Note: NoteRecherche,
	}}}, nil
}

// candidatsBatimentsLf : les bâtiments de forme de vie qui produisent (le métal, le cristal ou le
// deutérium de leur ligne). Ceux qui n'ont aucun effet mesurable sur la production sont rangés
// dans les « non classés » avec la raison.
func candidatsBatimentsLf(planetes []*planeteCalc) ([]candidat, []NonClasse) {
	type cle struct {
		id ogame.ID
		r  string
	}
	somLigne := map[cle]float64{} // somme des lignes
	somBase := map[cle]float64{}  // somme de niveau × ligne de mine
	connus := map[ogame.ID]string{}
	mesure := map[ogame.ID]bool{}
	for _, p := range planetes {
		for _, l := range p.prod.Lignes {
			if !l.ID.IsLfBuilding() {
				continue
			}
			connus[l.ID] = l.Libelle
			for _, r := range ressources {
				if l.Niveau > 0 && p.ligneMine[r] > 0 {
					somLigne[cle{l.ID, r}] += l.Ressource(r)
					somBase[cle{l.ID, r}] += float64(l.Niveau) * p.ligneMine[r]
					if l.Ressource(r) != 0 {
						mesure[l.ID] = true
					}
				}
			}
		}
	}
	var out []candidat
	var non []NonClasse
	vus := map[ogame.ID]bool{}
	for _, p := range planetes {
		for _, l := range p.prod.Lignes {
			if !l.ID.IsLfBuilding() || !mesure[l.ID] {
				continue
			}
			vus[l.ID] = true
			var gain [3]float64
			for i, r := range ressources {
				k := cle{l.ID, r}
				if somBase[k] > 0 {
					gain[i] = somLigne[k] / somBase[k] * p.ligneMine[r]
				}
			}
			out = append(out, candidat{planete: p, gainH: gain, ligne: Ligne{
				Type: "batiment_lf", Planete: p.ID, PlaneteNom: nomPlanete(p.Planete), Coord: coordTexte(p.Coord),
				ID: l.ID, Nom: l.Libelle, Niveau: l.Niveau,
				Note: "Effet supposé proportionnel au niveau (mesuré sur le niveau actuel).",
			}})
		}
	}
	ids := make([]ogame.ID, 0, len(connus))
	for id := range connus {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		if !vus[id] {
			non = append(non, NonClasse{Nom: connus[id], Raison: "n'augmente pas directement la production (population, énergie, bonus technologique, vaisseaux…) : effet non chiffré"})
		}
	}
	return out, non
}

// candidatsTechsLf : les technologies de forme de vie posées dans un emplacement et qui
// augmentent une ressource. Bonus par niveau = bonus actuel / niveau, moyenné sur toutes les
// planètes ; gain d'un niveau = ce bonus × la somme des lignes de mine de toutes les planètes.
func candidatsTechsLf(planetes []*planeteCalc, techs []wrapper.BonusTech, sommeMines map[string]float64, gainExpe map[ogame.ID][3]float64) ([]candidat, []NonClasse) {
	type cle struct {
		id ogame.ID
		r  string
	}
	somT := map[cle]float64{}
	somN := map[cle]float64{}
	for _, t := range techs {
		if t.Niveau > 0 {
			somT[cle{t.ID, t.Ressource}] += t.Total
			somN[cle{t.ID, t.Ressource}] += float64(t.Niveau)
		}
	}
	parID := map[ogame.CelestialID]*planeteCalc{}
	for _, p := range planetes {
		parID[p.ID] = p
	}
	type pt struct {
		planete ogame.CelestialID
		id      ogame.ID
	}
	groupes := map[pt]*candidat{}
	var ordre []pt
	for _, t := range techs {
		p := parID[t.Planete]
		if p == nil || t.Niveau <= 0 {
			continue
		}
		cle2 := pt{t.Planete, t.ID}
		c := groupes[cle2]
		nouveau := func() *candidat {
			return &candidat{planete: p, ligne: Ligne{
				Type: "tech_lf", Planete: p.ID, PlaneteNom: nomPlanete(p.Planete), Coord: coordTexte(p.Coord),
				ID: t.ID, Nom: t.Nom, Niveau: t.Niveau,
				Note: "Effet supposé proportionnel au niveau ; bonus global, il joue sur toutes les planètes. " + NoteRecherche,
			}}
		}
		if t.Ressource == wrapper.RessourceExpedition {
			// Gain d'expédition : bonus par niveau (mesuré) appliqué au revenu d'expédition mesuré.
			g, ok := gainExpe[t.ID]
			if !ok {
				continue
			}
			if c == nil {
				c = nouveau()
				groupes[cle2] = c
				ordre = append(ordre, cle2)
			}
			for i := range g {
				c.gainH[i] += g[i]
				c.gainExpeH[i] += g[i]
			}
			c.ligne.Note += " Compte aussi les gains d'expédition (revenu mesuré sur tes derniers résultats d'expédition)."
			continue
		}
		k := cle{t.ID, t.Ressource}
		if somN[k] <= 0 {
			continue
		}
		i := indiceRessource(t.Ressource)
		if i < 0 {
			continue
		}
		if c == nil {
			c = nouveau()
			groupes[cle2] = c
			ordre = append(ordre, cle2)
		}
		c.gainH[i] += somT[k] / somN[k] * sommeMines[t.Ressource]
	}
	out := make([]candidat, 0, len(ordre))
	for _, k := range ordre {
		out = append(out, *groupes[k])
	}
	return out, nil
}

// mesurerExpeditions lit les derniers résultats d'expédition et en tire, pour chaque recherche de forme
// de vie qui augmente les ressources trouvées, le gain d'UN niveau en plus (par heure : métal, cristal,
// deutérium).
//
// Méthode : le butin moyen par jour est MESURÉ sur les résultats lus (il contient déjà tout ce qui joue
// sur ton compte : classe, forme de vie, flotte, plafond du jeu). Le butin vaut « base × (1 + bonus) » ;
// un niveau de plus ajoute e (bonus actuel de la recherche ÷ son niveau) à la somme des bonus, donc le
// gain est butin × e ÷ (1 + bonus de forme de vie + autres bonus saisis à la main). Hypothèses dites sur
// la page : bonus additionnés, effet proportionnel au niveau. Les vaisseaux trouvés et l'antimatière ne
// sont pas comptés. Propulsion, vaisseaux et emplacements ne sont pas pris en compte.
func mesurerExpeditions(jeu Jeu, par Parametres, techs []wrapper.BonusTech, appels *int) (*ResumeExpedition, map[ogame.ID][3]float64, []NonClasse) {
	r, err := jeu.Expeditions()
	if r.Pages < 1 {
		r.Pages = 1
	}
	*appels += r.Pages
	if err != nil {
		return nil, nil, []NonClasse{{Nom: "Gains d'expédition", Raison: "résultats d'expédition illisibles : " + err.Error()}}
	}
	n := r.Messages
	resume := &ResumeExpedition{Expeditions: n, BonusAutre: par.BonusExpeditionAutre / 100}
	if n >= 2 {
		// n résultats couvrent n−1 intervalles : on corrige pour ne pas surestimer le débit.
		resume.Heures = r.Duree().Hours() * float64(n) / float64(n-1)
	}
	if n < ExpeditionsMin || resume.Heures < HeuresMin {
		return resume, nil, []NonClasse{{Nom: "Gains d'expédition", Raison: fmt.Sprintf("pas assez de résultats récents pour mesurer le revenu (%d résultats sur %.1f h ; il en faut au moins %d sur %.0f h)", n, resume.Heures, ExpeditionsMin, HeuresMin)}}
	}
	jours := resume.Heures / 24
	resume.RevenuJourM, resume.RevenuJourC, resume.RevenuJourD = r.Metal/jours, r.Cristal/jours, r.Deuterium/jours
	resume.RevenuJourEq = par.Equivalent(resume.RevenuJourM, resume.RevenuJourC, resume.RevenuJourD)

	somT, somN := map[ogame.ID]float64{}, map[ogame.ID]float64{}
	for _, t := range techs {
		if t.Ressource != wrapper.RessourceExpedition {
			continue
		}
		resume.BonusLf += t.Total
		if t.Niveau > 0 {
			somT[t.ID] += t.Total
			somN[t.ID] += float64(t.Niveau)
		}
	}
	denom := 1 + resume.BonusLf + resume.BonusAutre
	gains := map[ogame.ID][3]float64{}
	for id, tot := range somT {
		e := tot / somN[id]
		gains[id] = [3]float64{resume.RevenuJourM / 24 * e / denom, resume.RevenuJourC / 24 * e / denom, resume.RevenuJourD / 24 * e / denom}
	}
	return resume, gains, nil
}

func indiceRessource(r string) int {
	for i, x := range ressources {
		if x == r {
			return i
		}
	}
	return -1
}
