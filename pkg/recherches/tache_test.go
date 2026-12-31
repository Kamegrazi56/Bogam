package recherches

import (
	"errors"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

type param struct {
	actif   bool
	echange bool
	entiers map[string]int
	planete string
}

func (p *param) Actif(string) bool { return p.actif }
func (p *param) Booleen(_, cle string) bool {
	if cle == CleEchangeRessources {
		return p.echange
	}
	return false
}
func (p *param) Entier(_, cle string) int {
	return p.entiers[cle]
}
func (p *param) Texte(_, cle string) string {
	if cle == ClePlanete {
		return p.planete
	}
	return ""
}

type jeuFaux struct {
	cibles    []Cible
	labos     map[ogame.CelestialID]int64
	etat      Etat
	cout      ogame.Resources
	erreurLnc error
	appels    []ogame.ID // recherches dont le lancement a été demandé
	sur       []ogame.CelestialID
	etats     int
	labosLus  int
}

func (j *jeuFaux) Cibles() ([]Cible, error) { return j.cibles, nil }
func (j *jeuFaux) Laboratoire(c Cible) (int64, error) {
	j.labosLus++
	return j.labos[c.ID], nil
}
func (j *jeuFaux) Etat(c Cible) (Etat, error) {
	j.etats++
	e := j.etat
	e.Laboratoire = j.labos[c.ID]
	return e, nil
}
func (j *jeuFaux) Cout(Cible, ogame.ID) (ogame.Resources, time.Duration, error) {
	return j.cout, 5 * time.Minute, nil
}
func (j *jeuFaux) Lancer(c Cible, id ogame.ID) error {
	j.appels = append(j.appels, id)
	j.sur = append(j.sur, c.ID)
	return j.erreurLnc
}

func nouvelle(p *param, j *jeuFaux, dort *bool) (*Tache, *time.Time) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t := New(p, func() Jeu { return j }, func() bool { return *dort })
	t.local = func() time.Time { return now }
	t.pause = nil
	return t, &now
}

func coord(p int64) ogame.Coordinate {
	return ogame.Coordinate{Galaxy: 1, System: 2, Position: p, Type: ogame.PlanetType}
}

func base() (*param, *jeuFaux, *bool) {
	p := &param{actif: true, entiers: map[string]int{"energie": 5, CleIntervalleMin: 10, CleIntervalleMax: 10}}
	j := &jeuFaux{
		cibles: []Cible{{ID: 1, Coord: coord(3)}, {ID: 2, Coord: coord(4)}},
		labos:  map[ogame.CelestialID]int64{1: 3, 2: 8},
		etat: Etat{Recherches: map[ogame.ID]int64{},
			Dispo: ogame.Resources{Metal: 1000, Crystal: 1000, Deuterium: 1000}},
		cout: ogame.Resources{Metal: 500, Crystal: 100},
	}
	dort := false
	return p, j, &dort
}

func TestEteinteNeFaitRien(t *testing.T) {
	p, j, dort := base()
	p.actif = false
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 || j.etats != 0 || j.labosLus != 0 {
		t.Errorf("tâche éteinte : aucun appel au jeu attendu (%v, %d lectures)", j.appels, j.etats)
	}
}

func TestToutAZeroNeLitMemePasLeJeu(t *testing.T) {
	p, j, dort := base()
	p.entiers = map[string]int{CleIntervalleMin: 10, CleIntervalleMax: 10}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 || j.etats != 0 || j.labosLus != 0 {
		t.Errorf("tous les maxima à 0 : aucun appel au jeu attendu (%v, %d lectures)", j.appels, j.etats)
	}
}

func TestDortNeFaitRien(t *testing.T) {
	p, j, dort := base()
	*dort = true
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 || j.etats != 0 {
		t.Errorf("le robot dort : aucun appel attendu (%v, %d lectures)", j.appels, j.etats)
	}
}

func TestLancePlusGrosLaboratoire(t *testing.T) {
	p, j, dort := base()
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 1 || j.appels[0] != ogame.EnergyTechnologyID || j.sur[0] != 2 {
		t.Fatalf("énergie attendue sur la planète 2 (labo 8), obtenu %v sur %v", j.appels, j.sur)
	}
	tache.Controler()
	if len(j.appels) != 1 {
		t.Errorf("pas de deuxième lancement avant la fin : %v", j.appels)
	}
	*now = now.Add(6 * time.Minute)
	tache.Controler()
	if len(j.appels) != 2 {
		t.Errorf("après la durée, un nouveau contrôle est attendu : %v", j.appels)
	}
}

func TestPlaneteChoisie(t *testing.T) {
	p, j, dort := base()
	p.planete = "1:2:3"
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.sur) != 1 || j.sur[0] != 1 || j.labosLus != 0 {
		t.Fatalf("planète 1 attendue sans lecture de laboratoires : %v (%d)", j.sur, j.labosLus)
	}
}

func TestPlaneteChoisieInconnue(t *testing.T) {
	p, j, dort := base()
	p.planete = "9:9:9"
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 || j.etats != 0 {
		t.Errorf("planète inconnue : rien ne doit être lancé (%v)", j.appels)
	}
}

func TestPlaneteInvalide(t *testing.T) {
	p, j, dort := base()
	p.planete = "n'importe quoi"
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 || j.etats != 0 {
		t.Errorf("réglage invalide : rien ne doit être lancé (%v)", j.appels)
	}
}

func TestRechercheDejaEnCours(t *testing.T) {
	p, j, dort := base()
	j.etat.Recherche, j.etat.ResteRecherche = ogame.LaserTechnologyID, 600
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Fatalf("recherche en cours : rien à lancer (%v)", j.appels)
	}
	*now = now.Add(5 * time.Minute)
	tache.Controler()
	if j.etats != 1 {
		t.Errorf("pas de relecture avant la fin de la recherche : %d lectures", j.etats)
	}
	*now = now.Add(6 * time.Minute)
	j.etat.Recherche = 0
	tache.Controler()
	if len(j.appels) != 1 {
		t.Errorf("après la fin, la recherche doit partir : %v", j.appels)
	}
}

func TestLaboratoireEnConstruction(t *testing.T) {
	p, j, dort := base()
	j.etat.LaboEnHausse, j.etat.ResteLabo = true, 300
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Errorf("laboratoire en construction : rien à lancer (%v)", j.appels)
	}
}

func TestRessourcesInsuffisantesNeDepensePas(t *testing.T) {
	p, j, dort := base()
	j.cout = ogame.Resources{Metal: 5000}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Errorf("ressources insuffisantes : rien ne doit être lancé (%v)", j.appels)
	}
}

func TestRefusDuJeuNeBoucle(t *testing.T) {
	p, j, dort := base()
	j.erreurLnc = errors.New("refusé")
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	tache.Controler()
	if len(j.appels) != 1 {
		t.Errorf("un seul essai avant le prochain contrôle : %v", j.appels)
	}
}

func TestAucunLaboratoire(t *testing.T) {
	p, j, dort := base()
	j.labos = map[ogame.CelestialID]int64{}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 || j.etats != 0 {
		t.Errorf("sans laboratoire : rien ne doit être lancé (%v)", j.appels)
	}
}

func TestEteindreRemetLaTacheAZero(t *testing.T) {
	p, j, dort := base()
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	p.actif = false
	tache.Controler()
	p.actif = true
	tache.Controler()
	if len(j.appels) != 2 {
		t.Errorf("après extinction puis rallumage, un contrôle immédiat est attendu : %v", j.appels)
	}
}

func TestDepensesSansRessources(t *testing.T) {
	p, j, dort := base()
	j.etat.Dispo = ogame.Resources{}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if a, i := tache.Suivi.BilanDepenses(); !a || i {
		t.Fatal(a, i)
	}
}
