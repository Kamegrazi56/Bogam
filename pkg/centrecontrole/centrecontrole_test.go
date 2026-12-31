package centrecontrole

import (
	"errors"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/reglage"
	"github.com/alaingilbert/ogame/pkg/transport"
)

func TestCandidatsEtMoinsCher(t *testing.T) {
	e := Etat{Niveaux: map[ogame.ID]int64{4001: 0, 4002: 5, 4003: 10, 4004: 0}}
	max := Maxima{4001: 3, 4002: 5, 4003: 20, 4004: 0}
	got := Candidats(e, max)
	if len(got) != 2 || got[0] != 4001 || got[1] != 4003 {
		t.Fatalf("candidats : %v", got)
	}
	couts := map[ogame.ID]ogame.Resources{4001: {Metal: 1000}, 4003: {Metal: 300, Crystal: 100}}
	if id, ok := MoinsCher(got, couts); !ok || id != 4003 {
		t.Errorf("le moins cher doit être 4003, obtenu %v %v", id, ok)
	}
	if _, ok := MoinsCher(got, map[ogame.ID]ogame.Resources{}); ok {
		t.Error("sans coût connu, rien ne doit être choisi")
	}
	if _, ok := MoinsCher(nil, couts); ok {
		t.Error("sans candidat, rien ne doit être choisi")
	}
}

func TestBatimentsDansLOrdreDuJeu(t *testing.T) {
	if len(Batiments) != 7 {
		t.Fatalf("%d bâtiments", len(Batiments))
	}
	for i, b := range Batiments {
		if b.ID != ogame.ID(4001+i) || b.Cle == "" || b.Nom == "" {
			t.Errorf("bâtiment %d : %+v", i, b)
		}
	}
}

// Les clés de la tâche et celles du catalogue de l'onglet Réglage doivent être les mêmes, et tout
// doit être à 0 par défaut (rien ne se construit tant que l'utilisateur ne choisit pas).
func TestCatalogueCoherent(t *testing.T) {
	var champs map[string]reglage.Champ
	for _, s := range reglage.Catalogue() {
		if s.Cle != Section {
			continue
		}
		if !s.Disponible {
			t.Fatal("la section doit être disponible")
		}
		champs = map[string]reglage.Champ{}
		for _, c := range s.Champs {
			champs[c.Cle] = c
		}
	}
	if champs == nil {
		t.Fatal("section absente du catalogue")
	}
	for _, b := range Batiments {
		c, ok := champs[b.Cle]
		if !ok {
			t.Errorf("clé %q absente du catalogue", b.Cle)
			continue
		}
		if c.Defaut != 0 {
			t.Errorf("%q : défaut %v, attendu 0", b.Cle, c.Defaut)
		}
		delete(champs, b.Cle)
	}
	for _, k := range []string{CleIntervalleMin, CleIntervalleMax, CleExclure} {
		if _, ok := champs[k]; !ok {
			t.Errorf("clé %q absente du catalogue", k)
		}
		delete(champs, k)
	}
	for k := range champs {
		t.Errorf("clé %q du catalogue inconnue de la tâche", k)
	}
}

// --- tâche ---

type param struct {
	actif   bool
	entiers map[string]int
	exclure string
}

func (p *param) Booleen(string, string) bool { return false }
func (p *param) Actif(string) bool           { return p.actif }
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
	couts     map[ogame.ID]ogame.Resources
	erreurCst error
	appels    []ogame.ID // bâtiments dont la construction a été demandée
	etats     int
}

func (j *jeuFaux) Cibles() ([]Cible, error) { return j.cibles, nil }
func (j *jeuFaux) Etat(Cible) (Etat, error) { j.etats++; return j.etat, nil }
func (j *jeuFaux) Cout(_ Cible, id ogame.ID) (ogame.Resources, time.Duration, error) {
	return j.couts[id], 5 * time.Minute, nil
}
func (j *jeuFaux) Construire(_ Cible, id ogame.ID) error {
	j.appels = append(j.appels, id)
	return j.erreurCst
}

func nouvelle(p *param, j *jeuFaux, dort *bool) (*Tache, *time.Time) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	t := New(p, func() Jeu { return j }, func() bool { return *dort })
	t.local = func() time.Time { return now }
	t.pause = nil
	return t, &now
}

func base() (*param, *jeuFaux, *bool) {
	p := &param{actif: true, entiers: map[string]int{"lithium": 5, "cristaux": 5, CleIntervalleMin: 10, CleIntervalleMax: 10}}
	j := &jeuFaux{
		cibles: []Cible{{ID: 1, Coord: ogame.Coordinate{Galaxy: 1, System: 2, Position: 3, Type: ogame.PlanetType}}},
		etat: Etat{
			Niveaux:  map[ogame.ID]int64{4001: 0, 4002: 1, 4003: 0, 4004: 0, 4005: 0, 4006: 0, 4007: 0},
			Autorise: map[ogame.ID]bool{4001: true, 4002: true, 4003: true, 4004: true, 4005: true, 4006: true, 4007: true},
			Dispo:    ogame.Resources{Metal: 100000, Crystal: 100000, Deuterium: 100000},
		},
		couts: map[ogame.ID]ogame.Resources{4002: {Metal: 78750, Crystal: 56250, Deuterium: 56250}, 4004: {Metal: 5000, Crystal: 2000}},
	}
	dort := false
	return p, j, &dort
}

func TestEteinteNeFaitRien(t *testing.T) {
	p, j, dort := base()
	p.actif = false
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if j.etats != 0 || len(j.appels) != 0 {
		t.Errorf("tâche éteinte : %d lectures, %d constructions", j.etats, len(j.appels))
	}
}

func TestToutAZeroNeLitRien(t *testing.T) {
	p, j, dort := base()
	p.entiers = map[string]int{}
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if j.etats != 0 || len(j.appels) != 0 {
		t.Errorf("tout à 0 : %d lectures, %d constructions", j.etats, len(j.appels))
	}
}

func TestSommeilNeFaitRien(t *testing.T) {
	p, j, dort := base()
	*dort = true
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if j.etats != 0 || len(j.appels) != 0 {
		t.Errorf("sommeil : %d lectures, %d constructions", j.etats, len(j.appels))
	}
}

func TestConstruitLeMoinsCher(t *testing.T) {
	p, j, dort := base()
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 1 || j.appels[0] != 4004 {
		t.Fatalf("construction attendue : 4004 seul, obtenu %v", j.appels)
	}
	if !tache.prochaine[1].After(*now) {
		t.Error("le prochain contrôle doit être dans le futur")
	}
	// Tant que le prochain contrôle n'est pas arrivé, rien de plus n'est lu ni lancé.
	tache.Controler()
	if len(j.appels) != 1 || j.etats != 1 {
		t.Errorf("deuxième tour trop tôt : %d constructions, %d lectures", len(j.appels), j.etats)
	}
}

func TestAttendLesRessources(t *testing.T) {
	p, j, dort := base()
	j.etat.Dispo = ogame.Resources{Metal: 100}
	j.etat.Production = ogame.Resources{Metal: 1000, Crystal: 1000}
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Fatalf("construction sans ressources : %v", j.appels)
	}
	if d := tache.prochaine[1].Sub(*now); d < attenteMin || d > 10*time.Minute {
		t.Errorf("attente %v hors des bornes", d)
	}
}

func TestLeJeuNeLaissePasDevelopper(t *testing.T) {
	p, j, dort := base()
	j.etat.Autorise[4004] = false
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Fatalf("construction alors que le jeu ne l'autorise pas : %v", j.appels)
	}
	if d := tache.prochaine[1].Sub(*now); d != attenteOccup {
		t.Errorf("attente %v, attendu %v", d, attenteOccup)
	}
}

func TestRefusDuJeu(t *testing.T) {
	p, j, dort := base()
	j.erreurCst = errors.New("non")
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 1 {
		t.Fatalf("une demande attendue : %v", j.appels)
	}
	if d := tache.prochaine[1].Sub(*now); d != 10*time.Minute {
		t.Errorf("après un refus, attendu l'intervalle réglé (10 min), obtenu %v", d)
	}
}

func TestPlaneteExclue(t *testing.T) {
	p, j, dort := base()
	p.exclure = "1:2:3"
	tache, _ := nouvelle(p, j, dort)
	tache.Controler()
	if j.etats != 0 || len(j.appels) != 0 {
		t.Errorf("planète exclue touchée : %d lectures, %d constructions", j.etats, len(j.appels))
	}
}

func TestNiveauxMaximumAtteints(t *testing.T) {
	p, j, dort := base()
	j.etat.Niveaux[4002], j.etat.Niveaux[4004] = 5, 5
	tache, now := nouvelle(p, j, dort)
	tache.Controler()
	if len(j.appels) != 0 {
		t.Fatalf("niveaux maximum atteints : %v", j.appels)
	}
	if d := tache.prochaine[1].Sub(*now); d != 10*time.Minute {
		t.Errorf("attente %v, attendu 10 min", d)
	}
}

func TestEscaleCentre(t *testing.T) {
	for _, b := range Batiments {
		t.Run(b.Cle, func(t *testing.T) {
			p, j, dort := base()
			p.entiers = map[string]int{b.Cle: 3}
			j.couts[b.ID] = ogame.Resources{Metal: 5000}
			j.etat.Dispo = ogame.Resources{}
			j.etat.Autorise[b.ID] = false
			tache, now := nouvelle(p, j, dort)
			coord := transport.NewCoordinateur()
			tache.Coordonner(coord)
			lune := j.cibles[0].Coord
			lune.Type = ogame.MoonType
			appels := 0
			apporter := func(c transport.Planete, cout ogame.Resources) (time.Duration, bool) {
				appels++
				if c.ID != 1 || cout.Metal != 5000 {
					t.Fatal("mauvaise demande")
				}
				return time.Minute, true
			}
			p.actif = false
			if tache.FinancerEscale(lune, apporter) {
				t.Fatal("désactivé")
			}
			p.actif = true
			p.exclure = "1:2:3"
			if tache.FinancerEscale(lune, apporter) {
				t.Fatal("exclusion")
			}
			p.exclure = ""
			if !tache.FinancerEscale(lune, apporter) || tache.FinancerEscale(lune, apporter) || appels != 1 {
				t.Fatal("une livraison attendue")
			}
			tache.Controler()
			if len(j.appels) > 0 || coord.RessourcesProtegees(1).Metal != 5000 {
				t.Fatal("livraison non protégée")
			}
			*now = now.Add(2 * time.Minute)
			j.etat.Dispo = j.couts[b.ID]
			j.etat.Autorise[b.ID] = true
			tache.Controler()
			if len(j.appels) != 1 || j.appels[0] != b.ID || transport.Positif(coord.RessourcesProtegees(1)) {
				t.Fatalf("lancement : %v", j.appels)
			}
		})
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
