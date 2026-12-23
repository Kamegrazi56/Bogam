package centrecontrole

import (
	"errors"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/batiments"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/transport"
)

type paramEchange struct {
	*param
	echange bool
}

func (p *paramEchange) Booleen(section, cle string) bool {
	return section == batiments.Section && cle == batiments.CleEchangeRessources && p.echange
}

type jeuEchange struct {
	*jeuFaux
	stock          ogame.Resources
	cargos, places int64
	attaque        int
	occupe         bool
	refus          int
	vols           []transport.Envoi
}

func (j *jeuEchange) Etat(c Cible) (Etat, error) {
	if c.ID == 1 {
		return j.etat, nil
	}
	return Etat{}, nil
}
func (j *jeuEchange) Flotte() batiments.JeuTransport    { return j }
func (j *jeuEchange) ChantierLibre(Cible) (bool, error) { return !j.occupe, nil }
func (j *jeuEchange) Stock(c batiments.Cible) (ogame.Resources, int64, error) {
	if c.ID == 1 {
		return j.etat.Dispo, 0, nil
	}
	return j.stock, j.cargos, nil
}
func (j *jeuEchange) CapaciteGT() int64                                         { return 25000 }
func (j *jeuEchange) Carburant(ogame.Coordinate, ogame.Coordinate, int64) int64 { return 100 }
func (j *jeuEchange) Duree(ogame.Coordinate, ogame.Coordinate) time.Duration    { return time.Hour }
func (j *jeuEchange) Attaques() (int, error)                                    { return j.attaque, nil }
func (j *jeuEchange) EmplacementsLibres() (int64, error)                        { return j.places, nil }
func (j *jeuEchange) Transporter(de, vers batiments.Cible, n int64, r ogame.Resources) error {
	if j.refus == len(j.vols)+1 {
		return errors.New("refus simulé")
	}
	j.vols = append(j.vols, transport.Envoi{De: transport.Planete{ID: de.ID}, Vers: transport.Planete{ID: vers.ID}, N: n, Charge: r})
	return nil
}

func scenarioEchange() (*Tache, *jeuEchange, *paramEchange, *time.Time) {
	p, f, dort := base()
	param := &paramEchange{p, true}
	f.cibles = append(f.cibles, Cible{ID: 2, Coord: ogame.Coordinate{Galaxy: 1, System: 3, Position: 4, Type: ogame.PlanetType}})
	f.etat.Dispo = ogame.Resources{Metal: 5000, Crystal: 400}
	f.etat.Autorise[4004] = false
	j := &jeuEchange{jeuFaux: f, stock: ogame.Resources{Crystal: 1600, Deuterium: 100}, cargos: 2, places: 2}
	t, now := nouvelle(p, f, dort)
	t.param = param
	t.jeu = func() Jeu { return j }
	t.Coordonner(transport.NewCoordinateur())
	return t, j, param, now
}

func TestCentreEchangeLivraison(t *testing.T) {
	a, j, _, now := scenarioEchange()
	a.Controler()
	if len(j.vols) != 1 {
		t.Fatalf("vol attendu, état %v", a.etats)
	}
	v := j.vols[0]
	if v.De.ID != 2 || v.Vers.ID != 1 || v.N != 2 || v.Charge != (ogame.Resources{Crystal: 1600}) {
		t.Fatal(v)
	}
	if src, ok := a.coord.BatimentReserve(1, ""); !ok || src != transport.SourceCentre {
		t.Fatal("réservation absente")
	}
	a.controlerPassage(true)
	if len(j.vols) != 1 || len(j.appels) != 0 {
		t.Fatal("doublon ou construction prématurée")
	}
	*now = now.Add(61 * time.Minute)
	j.etat.Dispo.Crystal = 2000
	j.etat.Autorise[4004] = true
	j.attaque = 1
	a.Controler()
	if len(j.appels) != 0 {
		t.Fatal("lancement sous attaque")
	}
	j.attaque = 0
	*now = now.Add(2 * time.Minute)
	a.Controler()
	if len(j.appels) != 1 || j.appels[0] != 4004 || len(j.vols) != 1 {
		t.Fatal(a.etats)
	}
	if _, ok := a.coord.BatimentReserve(1, ""); ok {
		t.Fatal("réservation non libérée")
	}
}

func TestCentreEchangeProtections(t *testing.T) {
	for _, cas := range []string{"désactivé", "sommeil", "exclusion", "lune", "attaque", "chantier", "places", "carburant", "cargos", "cristal", "réservé", "don réservé", "concurrence", "refus"} {
		t.Run(cas, func(t *testing.T) {
			a, j, p, _ := scenarioEchange()
			switch cas {
			case "désactivé":
				p.echange = false
			case "sommeil":
				a.dort = func() bool { return true }
			case "exclusion":
				p.exclure = "1:3:4"
			case "lune":
				j.cibles[1].Coord.Type = ogame.MoonType
			case "attaque":
				j.attaque = 1
			case "chantier":
				j.occupe = true
			case "places":
				j.places = 0
			case "carburant":
				j.stock.Deuterium--
			case "cargos":
				j.cargos = 1
			case "cristal":
				j.stock.Crystal--
			case "réservé":
				a.coord.Reserver(transport.Reservation{ID: "autre", Source: transport.SourceBatiments, CibleID: 1, OccupeBatiment: true})
			case "don réservé":
				a.coord.Reserver(transport.Reservation{ID: "autre", Source: transport.SourceRecherches, Ressources: map[ogame.CelestialID]ogame.Resources{2: {Crystal: 1}}})
			case "concurrence":
				a.coord.AcquerirEnvoi(transport.SourceBatiments)
			case "refus":
				j.refus = 1
			}
			a.Controler()
			if len(j.vols) != 0 || len(j.appels) != 0 || len(a.livraisons) != 0 {
				t.Fatalf("action inattendue %v %v", j.vols, a.etats)
			}
		})
	}
}

func TestCentreEchangePartiel(t *testing.T) {
	a, j, _, now := scenarioEchange()
	j.cibles = append(j.cibles, Cible{ID: 3, Coord: ogame.Coordinate{Galaxy: 1, System: 4, Position: 4, Type: ogame.PlanetType}})
	j.stock.Crystal = 800
	j.refus = 2
	a.Controler()
	if len(j.vols) != 1 || len(a.livraisons) != 1 {
		t.Fatal(a.etats)
	}
	j.refus = 0
	a.controlerPassage(true)
	if len(j.vols) != 1 {
		t.Fatal("deuxième financement pendant le vol")
	}
	*now = now.Add(67 * time.Minute)
	j.etat.Dispo.Crystal += 800
	a.Controler()
	if len(j.vols) != 2 || j.vols[1].Charge.Crystal != 800 {
		t.Fatal(j.vols, a.etats)
	}
}

func TestCentreEchangeSeptBatiments(t *testing.T) {
	for _, b := range Batiments {
		t.Run(b.Cle, func(t *testing.T) {
			a, j, p, now := scenarioEchange()
			p.entiers = map[string]int{b.Cle: 3}
			j.couts[b.ID] = ogame.Resources{Metal: 5000, Crystal: 2000}
			j.etat.Autorise[b.ID] = false
			a.Controler()
			if len(j.vols) != 1 || a.livraisons[1].id != b.ID {
				t.Fatal(a.etats)
			}
			lune := j.cibles[0].Coord
			lune.Type = ogame.MoonType
			if a.FinancerEscale(lune, func(transport.Planete, ogame.Resources) (time.Duration, bool) {
				t.Fatal("double financement par la Banque")
				return 0, false
			}) {
				t.Fatal("escale inattendue")
			}
			*now = now.Add(61 * time.Minute)
			j.etat.Dispo = j.couts[b.ID]
			j.etat.Autorise[b.ID] = true
			a.Controler()
			if len(j.appels) != 1 || j.appels[0] != b.ID || len(j.vols) != 1 {
				t.Fatal(a.etats)
			}
		})
	}
}

func TestCentreRepriseEnVol(t *testing.T) {
	for _, cas := range []string{"désactivation", "exclusion", "maxima", "planète absente", "partiel", "banque"} {
		t.Run(cas, func(t *testing.T) {
			a, j, p, now := scenarioEchange()
			lune := j.cibles[0].Coord
			lune.Type = ogame.MoonType
			j.stock.Crystal, j.stock.Deuterium, j.cargos = 3200, 200, 4
			if cas == "partiel" {
				j.cibles = append(j.cibles, Cible{ID: 3, Coord: ogame.Coordinate{Galaxy: 1, System: 4, Position: 4, Type: ogame.PlanetType}})
				j.stock.Crystal, j.refus = 800, 2
			}
			attendus := 1
			if cas == "banque" {
				attendus = 0
				if !a.FinancerEscale(lune, func(transport.Planete, ogame.Resources) (time.Duration, bool) {
					return time.Hour, true
				}) {
					t.Fatal("apport initial refusé")
				}
			} else {
				a.Controler()
				if len(j.vols) != 1 {
					t.Fatal("un seul départ attendu")
				}
				j.stock.Crystal -= j.vols[0].Charge.Crystal
				j.stock.Deuterium, j.cargos, j.places, j.refus = 100, 2, 1, 0
			}
			maxima, cibles := p.entiers, j.cibles
			switch cas {
			case "exclusion":
				p.exclure = "1:2:3"
			case "maxima":
				p.entiers = nil
			case "planète absente":
				j.cibles = cibles[1:]
			default:
				p.actif = false
			}
			a.Controler()
			p.actif, p.exclure, p.entiers, j.cibles = true, "", maxima, cibles
			if _, ok := a.coord.BatimentReserve(1, ""); !ok {
				t.Fatal("réservation perdue en vol")
			}
			a.FinancerEscale(lune, func(transport.Planete, ogame.Resources) (time.Duration, bool) {
				t.Fatal("second financement par la Banque")
				return 0, false
			})
			a.controlerPassage(true)
			if len(j.vols) != attendus || len(j.appels) != 0 || len(a.livraisons) != 1 {
				t.Fatal("doublon ou perte du suivi", j.vols)
			}
			p.actif = false
			*now = now.Add(61 * time.Minute)
			a.Controler()
			if _, ok := a.coord.BatimentReserve(1, ""); ok || len(a.livraisons) != 0 || len(j.appels) != 0 {
				t.Fatal("réservation persistante ou construction après désactivation")
			}
		})
	}
}
