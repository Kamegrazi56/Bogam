package formesdevie

import (
	"errors"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

type param struct {
	actif   bool
	entiers map[string]int
	exclure string
}

func (p *param) Actif(string) bool { return p.actif }
func (p *param) Entier(_, cle string) int {
	return p.entiers[cle]
}
func (p *param) Texte(_, cle string) string {
	if cle == CleExclure {
		return p.exclure
	}
	return ""
}

type jeuFaux struct {
	cibles    []Cible
	etat      Etat
	cout      ogame.Resources
	erreurLnc error
	appels    []ogame.ID // bâtiments ou recherches dont le lancement a été demandé
	etats     int
}

func (j *jeuFaux) Cibles() ([]Cible, error) { return j.cibles, nil }
func (j *jeuFaux) Etat(Cible) (Etat, error) { j.etats++; return j.etat, nil }
func (j *jeuFaux) Cout(Cible, ogame.ID) (ogame.Resources, time.Duration, error) {
	return j.cout, 5 * time.Minute, nil
}
func (j *jeuFaux) Lancer(_ Cible, id ogame.ID) error {
	j.appels = append(j.appels, id)
	return j.erreurLnc
}

func nouvelle(p *param, j *jeuFaux, dort *bool) (*Tache, *time.Time) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t := New(p, func() Jeu { return j }, func() bool { return *dort })
	t.local = func() time.Time { return now }
	t.pause = nil
	return t, &now
}

const planete = ogame.CelestialID(1)

func base() (*param, *jeuFaux, *bool) {
	p := &param{actif: true, entiers: map[string]int{CleBatiment(1): 10, CleIntervalleMin: 10, CleIntervalleMax: 10}}
	j := &jeuFaux{
		cibles: []Cible{{ID: planete, Coord: ogame.Coordinate{Galaxy: 1, System: 2, Position: 3, Type: ogame.PlanetType}}},
		etat: Etat{Type: ogame.Humans, Batiments: map[ogame.ID]int64{ogame.ResidentialSectorID: 3},
			Techs: map[ogame.ID]int64{ogame.IntergalacticEnvoysID: 2}, Population: 1e9,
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
	if len(j.appels) != 0 || j.etats != 0 {
		t.Errorf("tâche éteinte : aucun appel au jeu attendu (%v, %d lectures)", j.appels, j.etats)
	}
}

func TestToutAZeroNeLitMemePasLeJeu(t *testing.T) {
	p, j, dort := base()
	p.entiers = map[string]int{CleIntervalleMin: 10, CleIntervalleMax: 10}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 || j.etats != 0 {
		t.Errorf("tous les maxima à 0 : aucun appel au jeu attendu (%v, %d lectures)", j.appels, j.etats)
	}
}

func TestLanceLeBatimentChoisi(t *testing.T) {
	p, j, dort := base()
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 1 || j.appels[0] != ogame.ResidentialSectorID {
		t.Fatalf("une construction du secteur résidentiel attendue, obtenu %v", j.appels)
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

func TestLanceLaRecherche(t *testing.T) {
	p, j, dort := base()
	p.entiers = map[string]int{CleRecherche(1): 5, CleIntervalleMin: 10, CleIntervalleMax: 10}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 1 || j.appels[0] != ogame.IntergalacticEnvoysID {
		t.Fatalf("une recherche attendue, obtenu %v", j.appels)
	}
}

func TestBatimentEtRechercheDansLeMemeTour(t *testing.T) {
	p, j, dort := base()
	p.entiers[CleRecherche(1)] = 5
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 2 || j.appels[0] != ogame.ResidentialSectorID || j.appels[1] != ogame.IntergalacticEnvoysID {
		t.Fatalf("bâtiment puis recherche attendus, obtenu %v", j.appels)
	}
}

func TestRessourcesDejaDepenseesParLeBatiment(t *testing.T) {
	p, j, dort := base()
	p.entiers[CleRecherche(1)] = 5
	j.cout = ogame.Resources{Metal: 700} // 1000 de métal : un seul des deux peut partir
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 1 {
		t.Errorf("le métal ne suffit que pour un lancement, obtenu %v", j.appels)
	}
}

func TestPasAssezDeRessources(t *testing.T) {
	p, j, dort := base()
	j.cout = ogame.Resources{Metal: 5000}
	j.etat.Production = ogame.Resources{Metal: 600}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Errorf("pas assez de ressources : aucun lancement, obtenu %v", j.appels)
	}
	if d := tache.prochaineB[planete].Sub(tache.local()); d != 10*time.Minute {
		t.Errorf("attente bornée à l'intervalle maximum, obtenu %v", d)
	}
}

func TestPopulationInsuffisanteSelonLeJeu(t *testing.T) {
	p, j, dort := base()
	j.cout = ogame.Resources{Metal: 1, Population: 5000}
	j.etat.Population = 100
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Errorf("population insuffisante : aucun lancement, obtenu %v", j.appels)
	}
}

func TestSommeilBloque(t *testing.T) {
	p, j, dort := base()
	*dort = true
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 || j.etats != 0 {
		t.Error("le robot dort : aucun appel attendu")
	}
	*dort = false
	tache.Controler()
	if len(j.appels) != 1 {
		t.Error("au réveil, le lancement doit partir")
	}
}

func TestConstructionEtRechercheDejaEnCours(t *testing.T) {
	p, j, dort := base()
	p.entiers[CleRecherche(1)] = 5
	j.etat.BatimentLf, j.etat.ResteBatimentLf = ogame.BiosphereFarmID, 120
	j.etat.RechercheLf, j.etat.ResteRechercheLf = ogame.HighPerformanceExtractorsID, 300
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Error("une construction et une recherche sont déjà en cours")
	}
	if d := tache.prochaineB[planete].Sub(tache.local()); d != 120*time.Second+margeFin {
		t.Errorf("attente jusqu'à la fin de la construction, obtenu %v", d)
	}
	if d := tache.prochaineR[planete].Sub(tache.local()); d != 300*time.Second+margeFin {
		t.Errorf("attente jusqu'à la fin de la recherche, obtenu %v", d)
	}
}

func TestUsineDeRobotsEnConstructionBloqueLesBatiments(t *testing.T) {
	p, j, dort := base()
	j.etat.Batiment, j.etat.ResteBatiment = ogame.RoboticsFactoryID, 60
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Error("l'usine de robots est en construction : règle de TBot, on attend")
	}
}

func TestSansFormeDeVie(t *testing.T) {
	p, j, dort := base()
	j.etat = Etat{Type: ogame.NoneLfType}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Error("pas de forme de vie : rien à lancer")
	}
}

func TestPlaneteExclue(t *testing.T) {
	p, j, dort := base()
	p.exclure = "1:2:3"
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 || j.etats != 0 {
		t.Error("planète exclue : aucun appel attendu")
	}
}

func TestExclusionInvalideBloqueTout(t *testing.T) {
	p, j, dort := base()
	p.exclure = "n'importe quoi"
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Error("liste d'exclusions invalide : rien ne doit être lancé")
	}
}

func TestRefusDuJeu(t *testing.T) {
	p, j, dort := base()
	j.erreurLnc = errors.New("non")
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 1 {
		t.Fatalf("une tentative attendue, obtenu %v", j.appels)
	}
	tache.Controler()
	if len(j.appels) != 1 {
		t.Error("après un refus, attendre l'intervalle avant de réessayer")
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
