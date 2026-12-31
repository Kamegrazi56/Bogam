package vaisseaux

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/labstack/echo/v4"
)

type param struct {
	actif    bool
	entiers  map[string]int
	textes   map[string]string
	booleens map[string]bool
}

func (p *param) Actif(string) bool          { return p.actif }
func (p *param) Entier(_, cle string) int   { return p.entiers[cle] }
func (p *param) Texte(_, cle string) string { return p.textes[cle] }
func (p *param) Booleen(_, cle string) bool { return p.booleens[cle] }

type volEnvoye struct {
	de      Planete
	vers    ogame.Coordinate
	ships   ogame.ShipsInfos
	vitesse ogame.Speed
}

type constructionFaite struct {
	sur Planete
	id  ogame.ID
	n   int64
}

type jeuFaux struct {
	planetes          []Planete
	etat              Etat
	quai              map[ogame.CelestialID]ogame.ShipsInfos
	prod              map[ogame.CelestialID]ogame.ShipsInfos
	ressources        map[ogame.CelestialID]ogame.Resources
	enTravaux         map[ogame.CelestialID]bool
	nonConstructibles map[ogame.ID]bool
	prix              map[ogame.ID]ogame.Resources
	carburantFn       func(de, vers ogame.Coordinate, ships ogame.ShipsInfos, v ogame.Speed) (fuel, soute int64)
	refuserStationner bool
	refuserConstruire bool

	vols          []volEnvoye
	constructions []constructionFaite
	lectures      int
	lecturesProd  int
}

func (j *jeuFaux) Planetes() ([]Planete, error) { return append([]Planete{}, j.planetes...), nil }
func (j *jeuFaux) Etat() (Etat, error) {
	enVol := map[[3]int64]ogame.ShipsInfos{}
	for k, v := range j.etat.EnVol {
		enVol[k] = v
	}
	return Etat{Utilises: j.etat.Utilises, Total: j.etat.Total, EnVol: enVol}, nil
}
func (j *jeuFaux) Vaisseaux(p Planete) (ogame.ShipsInfos, error) {
	j.lectures++
	return j.quai[p.ID], nil
}
func (j *jeuFaux) Production(p Planete) (ogame.ShipsInfos, error) {
	j.lecturesProd++
	return j.prod[p.ID], nil
}
func (j *jeuFaux) Deuterium(p Planete) (int64, error) {
	return j.ressources[p.ID].Deuterium, nil
}
func (j *jeuFaux) Chantier(p Planete) (Chantier, error) {
	cons := map[ogame.ID]bool{}
	for _, v := range Vaisseaux {
		cons[v.ID] = !j.nonConstructibles[v.ID]
	}
	return Chantier{
		Ressources:        j.ressources[p.ID],
		ChantierEnTravaux: j.enTravaux[p.ID],
		Constructibles:    cons,
	}, nil
}
func (j *jeuFaux) Prix(id ogame.ID) (ogame.Resources, error) {
	if p, ok := j.prix[id]; ok {
		return p, nil
	}
	if s := ogame.Objs.GetShip(id); s != nil {
		return s.GetPrice(1, ogame.LfBonuses{}), nil
	}
	return ogame.Resources{}, errors.New("inconnu")
}
func (j *jeuFaux) CarburantEtSoute(de, vers ogame.Coordinate, ships ogame.ShipsInfos, v ogame.Speed) (int64, int64, error) {
	if j.carburantFn != nil {
		f, s := j.carburantFn(de, vers, ships, v)
		return f, s, nil
	}
	// Par défaut : 100 de carburant, soute large sauf sondes seules (5 par sonde).
	var soute int64
	for id, nb := range ships.Iter() {
		if id == ogame.EspionageProbeID {
			soute += 5 * nb
		} else {
			soute += 10000 * nb
		}
	}
	return 100, soute, nil
}
func (j *jeuFaux) Distance(a, b ogame.Coordinate) int64 {
	dg := a.Galaxy - b.Galaxy
	if dg < 0 {
		dg = -dg
	}
	ds := a.System - b.System
	if ds < 0 {
		ds = -ds
	}
	dp := a.Position - b.Position
	if dp < 0 {
		dp = -dp
	}
	return dg*20000 + ds*95 + dp*5
}
func (j *jeuFaux) Stationner(de Planete, vers ogame.Coordinate, ships ogame.ShipsInfos, v ogame.Speed) error {
	if j.refuserStationner {
		return errors.New("refusé")
	}
	j.vols = append(j.vols, volEnvoye{de: de, vers: vers, ships: ships, vitesse: v})
	q := j.quai[de.ID]
	q.Sub(ships)
	j.quai[de.ID] = q
	return nil
}
func (j *jeuFaux) Construire(sur Planete, id ogame.ID, n int64) error {
	if j.refuserConstruire {
		return errors.New("refusé")
	}
	j.constructions = append(j.constructions, constructionFaite{sur: sur, id: id, n: n})
	p := j.prod[sur.ID]
	p.AddShips(id, n)
	j.prod[sur.ID] = p
	return nil
}

func pl(id, g, s, p int64) Planete {
	return Planete{ID: ogame.CelestialID(id), Coord: ogame.Coordinate{Galaxy: g, System: s, Position: p, Type: ogame.PlanetType}}
}

func reglagesDefaut() *param {
	return &param{
		actif: true,
		entiers: map[string]int{
			CleVitesse:       100,
			CleDeutLaisser:   0,
			CleMaxConstruire: 0,
			CleSlotsLibres:   1,
			CleIntervalleMin: 30,
			CleIntervalleMax: 30,
		},
		booleens: map[string]bool{
			CleToutes:     true,
			CleTransferer: true,
			CleConstruire: true,
		},
		textes: map[string]string{
			"cible_203": "5000",
			"cible_219": "10",
		},
	}
}

func nouveauJeu() *jeuFaux {
	return &jeuFaux{
		planetes: []Planete{pl(1, 1, 1, 1), pl(2, 1, 2, 1), pl(3, 2, 1, 1)},
		etat:     Etat{Utilises: 2, Total: 10, EnVol: map[[3]int64]ogame.ShipsInfos{}},
		quai: map[ogame.CelestialID]ogame.ShipsInfos{
			1: {LargeCargo: 4500, Pathfinder: 9},
			2: {LargeCargo: 5500, Pathfinder: 12},
			3: {LargeCargo: 5000, Pathfinder: 10},
		},
		prod: map[ogame.CelestialID]ogame.ShipsInfos{},
		ressources: map[ogame.CelestialID]ogame.Resources{
			1: {Metal: 50_000_000, Crystal: 50_000_000, Deuterium: 10_000_000},
			2: {Metal: 50_000_000, Crystal: 50_000_000, Deuterium: 10_000_000},
			3: {Metal: 50_000_000, Crystal: 50_000_000, Deuterium: 10_000_000},
		},
		enTravaux:         map[ogame.CelestialID]bool{},
		nonConstructibles: map[ogame.ID]bool{},
		prix:              map[ogame.ID]ogame.Resources{},
	}
}

func nouvelle(p *param, jeu *jeuFaux, dort func() bool) (*Tache, *time.Time) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	t := New(p, func() Jeu {
		if jeu == nil {
			return nil
		}
		return jeu
	}, dort)
	t.local = func() time.Time { return now }
	t.pause = func(time.Duration) {}
	return t, &now
}

func TestStationnerDepuisPlaneteEnSurplusAvantConstruire(t *testing.T) {
	jeu := nouveauJeu()
	tache, _ := nouvelle(reglagesDefaut(), jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 1 {
		t.Fatalf("%d vols au lieu de 1 : %+v", len(jeu.vols), jeu.vols)
	}
	v := jeu.vols[0]
	if v.de.ID != 2 || v.vers != pl(1, 1, 1, 1).Coord || v.vitesse != ogame.HundredPercent {
		t.Errorf("vol inattendu : %+v", v)
	}
	if v.ships.LargeCargo != 500 || v.ships.Pathfinder != 1 || v.ships.CountShips() != 501 {
		t.Errorf("flotte regroupée attendue (500 GT + 1 éclaireur) : %+v", v.ships)
	}
	if len(jeu.constructions) != 0 {
		t.Errorf("aucune construction attendue : %+v", jeu.constructions)
	}
}

func TestChoisitLeDonneurLePlusProchePuisCompleteParConstruction(t *testing.T) {
	jeu := nouveauJeu()
	jeu.quai[1] = ogame.ShipsInfos{LargeCargo: 4000, Pathfinder: 10} // manque 1000 GT
	jeu.quai[2] = ogame.ShipsInfos{LargeCargo: 5300, Pathfinder: 10} // proche : +300 GT
	jeu.quai[3] = ogame.ShipsInfos{LargeCargo: 5200, Pathfinder: 10} // loin : +200 GT
	tache, _ := nouvelle(reglagesDefaut(), jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 2 {
		t.Fatalf("%d vols au lieu de 2", len(jeu.vols))
	}
	if jeu.vols[0].de.ID != 2 || jeu.vols[0].ships.LargeCargo != 300 {
		t.Errorf("1er vol (donneur le plus proche) : %+v", jeu.vols[0])
	}
	if jeu.vols[1].de.ID != 3 || jeu.vols[1].ships.LargeCargo != 200 {
		t.Errorf("2e vol : %+v", jeu.vols[1])
	}
	if len(jeu.constructions) != 1 || jeu.constructions[0].sur.ID != 1 || jeu.constructions[0].id != ogame.LargeCargoID || jeu.constructions[0].n != 500 {
		t.Errorf("construction attendue (500 GT restants sur p1) : %+v", jeu.constructions)
	}
}

func TestFlottesEnVolCompteesPasDeDoublon(t *testing.T) {
	jeu := nouveauJeu()
	// p1 a 0 GT et 0 éclaireur à quai, mais son expédition (5000 GT + 10 éclaireurs) est en vol !
	jeu.quai[1] = ogame.ShipsInfos{}
	jeu.etat.EnVol[[3]int64{1, 1, 1}] = ogame.ShipsInfos{LargeCargo: 5000, Pathfinder: 10}
	tache, _ := nouvelle(reglagesDefaut(), jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 0 || len(jeu.constructions) != 0 {
		t.Errorf("rien ne devait partir ni être construit : vols=%+v cons=%+v", jeu.vols, jeu.constructions)
	}
	if jeu.lecturesProd != 0 {
		t.Errorf("file du chantier lue inutilement (%d fois) alors que rien ne manque", jeu.lecturesProd)
	}
}

func TestChantierEnCoursComptePourManqueMaisPasSurplus(t *testing.T) {
	jeu := nouveauJeu()
	// p1 : 4500 à quai + 500 en construction = 5000 -> pas de manque.
	jeu.quai[1] = ogame.ShipsInfos{LargeCargo: 4500, Pathfinder: 10}
	jeu.prod[1] = ogame.ShipsInfos{LargeCargo: 500}
	// p2 : 4800 à quai + 400 en construction = 5200 -> pas de surplus à donner !
	jeu.quai[2] = ogame.ShipsInfos{LargeCargo: 4800, Pathfinder: 10}
	jeu.prod[2] = ogame.ShipsInfos{LargeCargo: 400}
	// p3 : 4900 à quai, rien en prod -> manque 100 GT ; p2 ne doit PAS donner, donc p3 construit 100 GT.
	jeu.quai[3] = ogame.ShipsInfos{LargeCargo: 4900, Pathfinder: 10}
	tache, _ := nouvelle(reglagesDefaut(), jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 0 {
		t.Errorf("p2 n'avait pas de surplus réel : %+v", jeu.vols)
	}
	if len(jeu.constructions) != 1 || jeu.constructions[0].sur.ID != 3 || jeu.constructions[0].n != 100 {
		t.Errorf("seule p3 devait construire 100 GT : %+v", jeu.constructions)
	}
}

func TestSurplusPlafonneAuxVaisseauxAQuai(t *testing.T) {
	jeu := nouveauJeu()
	jeu.quai[1] = ogame.ShipsInfos{LargeCargo: 4000, Pathfinder: 10} // manque 1000
	// p2 a 5500 en expédition + 200 à quai = 5700 total -> surplus 700, mais seulement 200 à quai !
	jeu.quai[2] = ogame.ShipsInfos{LargeCargo: 200, Pathfinder: 10}
	jeu.etat.EnVol[[3]int64{1, 2, 1}] = ogame.ShipsInfos{LargeCargo: 5500}
	tache, _ := nouvelle(reglagesDefaut(), jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 1 || jeu.vols[0].ships.LargeCargo != 200 {
		t.Errorf("surplus plafonné à 200 à quai attendu : %+v", jeu.vols)
	}
	if len(jeu.constructions) != 1 || jeu.constructions[0].n != 800 {
		t.Errorf("800 GT restants à construire attendus : %+v", jeu.constructions)
	}
}

func TestPlusDPlaceDeFlotteReserveLeSurplusSansConstruire(t *testing.T) {
	jeu := nouveauJeu()
	jeu.etat.Utilises = 9 // Total 10, slots_libres 1 -> 0 place libre
	jeu.quai[1] = ogame.ShipsInfos{LargeCargo: 4000, Pathfinder: 10} // manque 1000
	jeu.quai[2] = ogame.ShipsInfos{LargeCargo: 5300, Pathfinder: 10} // surplus 300
	tache, _ := nouvelle(reglagesDefaut(), jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 0 {
		t.Errorf("aucun vol ne devait partir sans place libre : %+v", jeu.vols)
	}
	// 300 GT sont déjà en surplus sur p2 : on ne construit que les 700 GT vraiment manquants !
	if len(jeu.constructions) != 1 || jeu.constructions[0].sur.ID != 1 || jeu.constructions[0].n != 700 {
		t.Errorf("700 GT attendus à construire : %+v", jeu.constructions)
	}
	if !strings.Contains(tache.message, "emplacement de flotte libre") {
		t.Errorf("message attendu : %q", tache.message)
	}
}

func TestVaisseauxNonVolablesSeulementConstruits(t *testing.T) {
	jeu := nouveauJeu()
	p := reglagesDefaut()
	p.textes = map[string]string{"cible_212": "50"} // Satellites solaires
	jeu.quai[1] = ogame.ShipsInfos{SolarSatellite: 30}
	jeu.quai[2] = ogame.ShipsInfos{SolarSatellite: 100} // au-dessus de 50 mais non volable !
	jeu.quai[3] = ogame.ShipsInfos{SolarSatellite: 50}
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 0 {
		t.Errorf("un satellite solaire ne peut pas voler : %+v", jeu.vols)
	}
	if len(jeu.constructions) != 1 || jeu.constructions[0].sur.ID != 1 || jeu.constructions[0].id != ogame.SolarSatelliteID || jeu.constructions[0].n != 20 {
		t.Errorf("20 satellites à construire attendus : %+v", jeu.constructions)
	}
}

func TestPrerequisOuClasseNonRemplisTransfereMaisNeConstruitPas(t *testing.T) {
	jeu := nouveauJeu()
	// Faucheur (218) non constructible (classe Explorateur) :
	jeu.nonConstructibles[ogame.ReaperID] = true
	p := reglagesDefaut()
	p.textes = map[string]string{"cible_218": "10"}
	jeu.quai[1] = ogame.ShipsInfos{Reaper: 8}  // manque 2
	jeu.quai[2] = ogame.ShipsInfos{Reaper: 11} // surplus 1 -> peut être transféré !
	jeu.quai[3] = ogame.ShipsInfos{Reaper: 10}
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 1 || jeu.vols[0].ships.Reaper != 1 {
		t.Errorf("transfert du faucheur en surplus attendu : %+v", jeu.vols)
	}
	if len(jeu.constructions) != 0 {
		t.Errorf("le faucheur non constructible ne devait pas être lancé au chantier : %+v", jeu.constructions)
	}
}

func TestSondeSeuleTropLoinNeBloquePasConstruction(t *testing.T) {
	jeu := nouveauJeu()
	p := reglagesDefaut()
	p.textes = map[string]string{"cible_210": "100"}
	jeu.quai[1] = ogame.ShipsInfos{EspionageProbe: 99}  // manque 1 sonde
	jeu.quai[2] = ogame.ShipsInfos{EspionageProbe: 100} // pas de surplus
	jeu.quai[3] = ogame.ShipsInfos{EspionageProbe: 105} // surplus 5 mais en galaxie 2 : carburant 100 > soute 5 !
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 0 {
		t.Errorf("une sonde seule avec soute < carburant ne devait pas partir : %+v", jeu.vols)
	}
	if len(jeu.constructions) != 1 || jeu.constructions[0].id != ogame.EspionageProbeID || jeu.constructions[0].n != 1 {
		t.Errorf("construction locale de la sonde attendue : %+v", jeu.constructions)
	}
}

func TestDeuteriumEtReserveSurDonneur(t *testing.T) {
	jeu := nouveauJeu()
	p := reglagesDefaut()
	p.entiers[CleDeutLaisser] = 500
	jeu.quai[1] = ogame.ShipsInfos{LargeCargo: 4800, Pathfinder: 10} // manque 200
	jeu.quai[2] = ogame.ShipsInfos{LargeCargo: 5200, Pathfinder: 10} // proche mais seulement 550 deut (< 100 + 500)
	jeu.quai[3] = ogame.ShipsInfos{LargeCargo: 5200, Pathfinder: 10} // loin mais assez de deut
	jeu.ressources[2] = ogame.Resources{Deuterium: 550}
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 1 || jeu.vols[0].de.ID != 3 || jeu.vols[0].ships.LargeCargo != 200 {
		t.Errorf("p3 devait envoyer à la place de p2 : %+v", jeu.vols)
	}
}

func TestChantierEnTravauxNeConstruitPas(t *testing.T) {
	jeu := nouveauJeu()
	jeu.quai[1] = ogame.ShipsInfos{LargeCargo: 4800, Pathfinder: 10}
	jeu.quai[2] = ogame.ShipsInfos{LargeCargo: 5000, Pathfinder: 10}
	jeu.enTravaux[1] = true
	tache, _ := nouvelle(reglagesDefaut(), jeu, nil)
	tache.Controler()
	if len(jeu.constructions) != 0 {
		t.Errorf("aucune construction pendant les travaux : %+v", jeu.constructions)
	}
	if !strings.Contains(tache.message, "travaux") {
		t.Errorf("message : %q", tache.message)
	}
}

func TestMaxConstruireEtRessourcesLimitees(t *testing.T) {
	jeu := nouveauJeu()
	p := reglagesDefaut()
	p.entiers[CleMaxConstruire] = 50
	jeu.quai[1] = ogame.ShipsInfos{LargeCargo: 4000, Pathfinder: 0}
	jeu.quai[2] = ogame.ShipsInfos{LargeCargo: 5000, Pathfinder: 10}
	// Prix GT : 6k/6k. 50 GT coûtent 300k/300k.
	// Il reste 20k métal, 50k cristal, 50k deut -> prix Pathfinder 8k/15k/8k -> 2 Pathfinders abordables !
	jeu.ressources[1] = ogame.Resources{Metal: 320_000, Crystal: 350_000, Deuterium: 50_000}
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if len(jeu.constructions) != 2 {
		t.Fatalf("%d constructions : %+v", len(jeu.constructions), jeu.constructions)
	}
	if jeu.constructions[0].id != ogame.LargeCargoID || jeu.constructions[0].n != 50 {
		t.Errorf("1re construction : %+v", jeu.constructions[0])
	}
	if jeu.constructions[1].id != ogame.PathfinderID || jeu.constructions[1].n != 2 {
		t.Errorf("2e construction (ressources restantes après les 50 GT) : %+v", jeu.constructions[1])
	}
}

func TestModeParPlaneteEtExclusion(t *testing.T) {
	jeu := nouveauJeu()
	p := reglagesDefaut()
	p.booleens[CleToutes] = false
	p.textes = map[string]string{
		CleParPlanete: `{"1:1:1":{"203":"5000"},"1:2:1":{"203":"0"},"2:1:1":{"203":"5000"}}`,
		CleExclure:    "1:2:1", // p2 exclue : ne doit ni envoyer ni recevoir
	}
	jeu.quai[1] = ogame.ShipsInfos{LargeCargo: 4900} // manque 100
	jeu.quai[2] = ogame.ShipsInfos{LargeCargo: 900}  // exclue !
	jeu.quai[3] = ogame.ShipsInfos{LargeCargo: 5000}
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 0 {
		t.Errorf("p2 exclue ne devait pas envoyer : %+v", jeu.vols)
	}
	if len(jeu.constructions) != 1 || jeu.constructions[0].sur.ID != 1 || jeu.constructions[0].n != 100 {
		t.Errorf("p1 devait construire 100 GT : %+v", jeu.constructions)
	}
}

func TestInterrupteursTransfererEtConstruire(t *testing.T) {
	// Transfert seul : envoie le surplus, ne construit pas le reste.
	jeu := nouveauJeu()
	jeu.quai[1] = ogame.ShipsInfos{LargeCargo: 4000, Pathfinder: 10}
	jeu.quai[2] = ogame.ShipsInfos{LargeCargo: 5200, Pathfinder: 10}
	p := reglagesDefaut()
	p.booleens[CleConstruire] = false
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 1 || jeu.vols[0].ships.LargeCargo != 200 || len(jeu.constructions) != 0 {
		t.Errorf("transfert seul : vols=%+v cons=%+v", jeu.vols, jeu.constructions)
	}

	// Construction seule : n'envoie rien, construit tout.
	jeu2 := nouveauJeu()
	p2 := reglagesDefaut()
	p2.booleens[CleTransferer] = false
	tache2, _ := nouvelle(p2, jeu2, nil)
	tache2.Controler()
	if len(jeu2.vols) != 0 || len(jeu2.constructions) != 2 {
		t.Errorf("construction seule : vols=%+v cons=%+v", jeu2.vols, jeu2.constructions)
	}

	// Les deux éteints : aucune lecture du jeu.
	jeu3 := nouveauJeu()
	p3 := reglagesDefaut()
	p3.booleens[CleTransferer] = false
	p3.booleens[CleConstruire] = false
	tache3, _ := nouvelle(p3, jeu3, nil)
	tache3.Controler()
	if jeu3.lectures != 0 {
		t.Error("le jeu a été interrogé alors que transfert et construction sont éteints")
	}
}

func TestRienSiEteinteSansReglageSommeilOuInvalide(t *testing.T) {
	cas := map[string]func(*param) (func() bool, *param){
		"éteinte":         func(p *param) (func() bool, *param) { p.actif = false; return nil, p },
		"sommeil":         func(p *param) (func() bool, *param) { return func() bool { return true }, p },
		"sans cases":      func(p *param) (func() bool, *param) { p.textes = map[string]string{}; return nil, p },
		"cible invalide":  func(p *param) (func() bool, *param) { p.textes["cible_203"] = "-5"; return nil, p },
		"exclure invalide": func(p *param) (func() bool, *param) { p.textes[CleExclure] = "1:2"; return nil, p },
		"par_planete vide": func(p *param) (func() bool, *param) {
			p.booleens[CleToutes] = false
			p.textes = map[string]string{CleParPlanete: ""}
			return nil, p
		},
	}
	for nom, f := range cas {
		jeu := nouveauJeu()
		dort, p := f(reglagesDefaut())
		tache, _ := nouvelle(p, jeu, dort)
		tache.Controler()
		if jeu.lectures != 0 || len(jeu.vols) != 0 || len(jeu.constructions) != 0 {
			t.Errorf("%s : le jeu a été touché", nom)
		}
	}
}

func TestRefusDuJeuStoppeApresTroisEchecs(t *testing.T) {
	jeu := nouveauJeu()
	jeu.refuserConstruire = true
	p := reglagesDefaut()
	p.booleens[CleTransferer] = false
	p.textes = map[string]string{"cible_202": "10", "cible_203": "10", "cible_204": "10", "cible_205": "10"}
	jeu.quai[1] = ogame.ShipsInfos{}
	jeu.quai[2] = ogame.ShipsInfos{SmallCargo: 10, LargeCargo: 10, LightFighter: 10, HeavyFighter: 10}
	jeu.quai[3] = ogame.ShipsInfos{SmallCargo: 10, LargeCargo: 10, LightFighter: 10, HeavyFighter: 10}
	tache, _ := nouvelle(p, jeu, nil)
	tache.Controler()
	if !strings.Contains(tache.message, "3 refus") || !strings.Contains(tache.message, "Trop de refus") {
		t.Errorf("message attendu : %q", tache.message)
	}
}

func TestArretPendantLePassage(t *testing.T) {
	jeu := nouveauJeu()
	appels := 0
	tache, _ := nouvelle(reglagesDefaut(), jeu, func() bool { appels++; return appels > 1 })
	tache.Controler()
	if len(jeu.vols) != 0 || len(jeu.constructions) != 0 {
		t.Errorf("actions malgré l'arrêt : vols=%+v cons=%+v", jeu.vols, jeu.constructions)
	}
}

func TestRouteAPI(t *testing.T) {
	jeu := nouveauJeu()
	tache, _ := nouvelle(reglagesDefaut(), jeu, nil)
	tache.Controler()
	e := echo.New()
	tache.Routes(e)
	req := httptest.NewRequest(http.MethodGet, "/vaisseaux/api", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("code=%d cc=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}
	var got etatJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Actif || got.Transferes != 501 || got.Envois != 1 || got.Construits != 0 {
		t.Errorf("api inattendue : %+v", got)
	}
}

func TestStationnerEnCoursComptePourDestinationPasOrigine(t *testing.T) {
	jeu := nouveauJeu()
	// p2 a déjà envoyé 500 GT + 1 éclaireur en Stationner vers p1 (aller en vol) :
	jeu.quai[1] = ogame.ShipsInfos{LargeCargo: 4500, Pathfinder: 9}
	jeu.quai[2] = ogame.ShipsInfos{LargeCargo: 5000, Pathfinder: 10}
	jeu.etat.EnVol = FlottesEnVol([]ogame.Fleet{{
		Mission:      ogame.Park,
		ReturnFlight: false,
		Origin:       pl(2, 1, 2, 1).Coord,
		Destination:  pl(1, 1, 1, 1).Coord,
		Ships:        ogame.ShipsInfos{LargeCargo: 500, Pathfinder: 1},
	}})
	tache, _ := nouvelle(reglagesDefaut(), jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 0 || len(jeu.constructions) != 0 {
		t.Errorf("le Stationner en cours devait déjà couvrir p1 sans toucher p2 : vols=%+v cons=%+v", jeu.vols, jeu.constructions)
	}
}

func TestSecondPassageNeDupliquePasLesActions(t *testing.T) {
	jeu := nouveauJeu()
	jeu.quai[1] = ogame.ShipsInfos{LargeCargo: 4000, Pathfinder: 10} // manque 1000
	jeu.quai[2] = ogame.ShipsInfos{LargeCargo: 5300, Pathfinder: 10} // surplus 300
	tache, now := nouvelle(reglagesDefaut(), jeu, nil)
	tache.Controler()
	if len(jeu.vols) != 1 || len(jeu.constructions) != 1 || jeu.constructions[0].n != 700 {
		t.Fatalf("1er passage inattendu : vols=%+v cons=%+v", jeu.vols, jeu.constructions)
	}
	// Simuler que le vol Stationner parti de p2 est encore en route vers p1 (et les 700 GT encore au chantier) :
	jeu.etat.EnVol = FlottesEnVol([]ogame.Fleet{{
		Mission:      ogame.Park,
		ReturnFlight: false,
		Origin:       pl(2, 1, 2, 1).Coord,
		Destination:  pl(1, 1, 1, 1).Coord,
		Ships:        jeu.vols[0].ships,
	}})
	*now = now.Add(31 * time.Minute)
	tache.Controler()
	if len(jeu.vols) != 1 || len(jeu.constructions) != 1 {
		t.Errorf("le 2e passage a dupliqué une action : vols=%+v cons=%+v", jeu.vols, jeu.constructions)
	}
}

func TestDepensesVaisseaux(t *testing.T) {
	for _, n := range []int64{50, 500000} {
		j := nouveauJeu()
		p := reglagesDefaut()
		p.textes = map[string]string{"cible_212": fmt.Sprint(n)}
		tache, _ := nouvelle(p, j, nil)
		tache.Controler()
		if a, i := tache.Suivi.BilanDepenses(); a != (n > 50) || i {
			t.Fatal(n, a, i)
		}
	}
}
