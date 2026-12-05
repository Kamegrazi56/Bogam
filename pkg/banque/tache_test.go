package banque

import (
	"errors"
	"testing"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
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

type envoi struct {
	de      Cible
	dest    ogame.Coordinate
	flotte  ogame.ShipsInfos
	vitesse ogame.Speed
	charge  ogame.Resources
}

// jeuFaux : aucune requête réelle ; compte les lectures et les envois demandés.
type jeuFaux struct {
	lunes     []Cible
	etat      Etat
	inv       map[ogame.CelestialID]Inventaire
	carburant int64
	refuser   bool
	envois    []envoi
	lectures  int // lectures de lunes (Inventaire)
	etats     int
}

func (j *jeuFaux) Lunes() ([]Cible, error) { return append([]Cible{}, j.lunes...), nil }
func (j *jeuFaux) Etat() (Etat, error)     { j.etats++; return j.etat, nil }
func (j *jeuFaux) Inventaire(c Cible, types []ogame.ID) (Inventaire, error) {
	j.lectures++
	inv := j.inv[c.ID]
	inv.Vaisseaux = Flotte(inv.Vaisseaux, types) // comme le vrai jeu : seuls les types cochés
	return inv, nil
}
func (j *jeuFaux) Vol(Cible, ogame.Coordinate, ogame.ShipsInfos, ogame.Speed) (time.Duration, int64) {
	return 2 * time.Hour, j.carburant
}
func (j *jeuFaux) Envoyer(c Cible, dest ogame.Coordinate, f ogame.ShipsInfos, v ogame.Speed, charge ogame.Resources) error {
	if j.refuser {
		return errors.New("refusé")
	}
	j.envois = append(j.envois, envoi{c, dest, f, v, charge})
	return nil
}

func cible(id int, s int64) Cible { return Cible{ID: ogame.CelestialID(id), Coord: lune(3, s, 8)} }

func flotte(grands int64) ogame.ShipsInfos {
	var f ogame.ShipsInfos
	f.Set(ogame.LargeCargoID, grands)
	return f
}

// nouveau : tâche allumée, trois lunes (3:100, 3:200, 3:300), grands transporteurs cochés, la banque
// est posée sur la première lune avec des ressources.
func nouveau() (*Tache, *param, *jeuFaux) {
	p := &param{actif: true,
		entiers:  map[string]int{CleVitesseMin: 10, CleVitesseMax: 100, CleControleMin: 30, CleControleMax: 90},
		textes:   map[string]string{CleLunes: "3:100:8 lune ; 3:200:8 lune ; 3:300:8 lune"},
		booleens: map[string]bool{CleVaisseau(ogame.LargeCargoID): true, CleSommeil: true}}
	j := &jeuFaux{
		lunes:     []Cible{cible(1, 100), cible(2, 200), cible(3, 300)},
		etat:      Etat{Utilises: 2, Total: 10},
		carburant: 1000,
		inv: map[ogame.CelestialID]Inventaire{
			1: {Vaisseaux: flotte(1_000_000), Capacite: 5_000_000_000, Ressources: ogame.Resources{Metal: 4_000_000, Crystal: 2_000_000, Deuterium: 1_000_000}},
			2: {},
			3: {},
		},
	}
	t := New(p, func() Jeu { return j }, nil, nil)
	t.tirer = func(int) int { return 0 }
	return t, p, j
}

func TestEteinteNeFaitRien(t *testing.T) {
	tache, p, j := nouveau()
	p.actif = false
	tache.Controler()
	if j.lectures != 0 || j.etats != 0 || len(j.envois) != 0 {
		t.Fatal("la tâche éteinte a agi")
	}
}

func TestSansLunesOuSansVaisseauNeFaitRien(t *testing.T) {
	for nom, regler := range map[string]func(*param){
		"aucune lune":     func(p *param) { p.textes[CleLunes] = "" },
		"une seule lune":  func(p *param) { p.textes[CleLunes] = "3:100:8 lune" },
		"aucun vaisseau":  func(p *param) { p.booleens = map[string]bool{} },
		"lune non valide": func(p *param) { p.textes[CleLunes] = "n'importe quoi" },
		"une planète":     func(p *param) { p.textes[CleLunes] = "3:100:8 ; 3:200:8 lune" },
	} {
		tache, p, j := nouveau()
		regler(p)
		tache.Controler()
		if j.lectures != 0 || j.etats != 0 || len(j.envois) != 0 {
			t.Errorf("%s : la tâche a agi", nom)
		}
		if tache.message == "" {
			t.Errorf("%s : pas de message", nom)
		}
	}
}

func TestPauseEtSommeil(t *testing.T) {
	tache, p, j := nouveau()
	pause := true
	tache.enPause = func() bool { return pause }
	tache.Controler()
	if len(j.envois) != 0 || j.etats != 0 {
		t.Fatal("la banque a bougé en pause")
	}
	pause = false
	tache.dort = func() bool { return true }
	p.booleens[CleSommeil] = false
	tache.Controler()
	if len(j.envois) != 0 || j.etats != 0 {
		t.Fatal("la banque a bougé pendant le sommeil alors que le réglage dit non")
	}
	p.booleens[CleSommeil] = true // « continuer pendant le sommeil »
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatalf("la banque aurait dû partir pendant le sommeil : %d envoi(s)", len(j.envois))
	}
}

func TestBanquePoseeRepartVersUneAutreLune(t *testing.T) {
	tache, _, j := nouveau()
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatalf("%d envoi(s)", len(j.envois))
	}
	e := j.envois[0]
	if e.de.ID != 1 || MemeLune(e.dest, lune(3, 100, 8)) || e.dest.Type != ogame.MoonType {
		t.Errorf("de %v vers %v : doit être une AUTRE lune", e.de, e.dest)
	}
	if e.flotte.ByID(ogame.LargeCargoID) != 1_000_000 {
		t.Errorf("tous les vaisseaux cochés doivent partir : %+v", e.flotte)
	}
	// Toutes les ressources de la lune partent, moins le carburant pris sur le deutérium.
	if e.charge != (ogame.Resources{Metal: 4_000_000, Crystal: 2_000_000, Deuterium: 999_000}) {
		t.Errorf("charge = %v", e.charge)
	}
	if e.vitesse != ogame.TenPercent { // tirage « 0 » : la vitesse la plus basse
		t.Errorf("vitesse = %v", e.vitesse)
	}
}

func TestSeulsLesTypesCochesPartent(t *testing.T) {
	tache, _, j := nouveau()
	inv := j.inv[1]
	inv.Vaisseaux.Set(ogame.LightFighterID, 500) // non coché
	j.inv[1] = inv
	tache.Controler()
	if len(j.envois) != 1 || j.envois[0].flotte.ByID(ogame.LightFighterID) != 0 {
		t.Fatalf("un type non coché est parti : %+v", j.envois)
	}
}

func TestBanqueEnVolOnAttendSonArrivee(t *testing.T) {
	tache, _, j := nouveau()
	j.etat.Vols = []Vol{{Origine: lune(3, 100, 8), Destination: lune(3, 200, 8), Dans: 40 * time.Minute}}
	tache.Controler()
	if j.lectures != 0 || len(j.envois) != 0 {
		t.Fatal("une banque en vol : aucune lune ne doit être lue ni aucun envoi fait")
	}
	attente := tache.prochaine.Sub(tache.local())
	if attente > attenteMax+time.Second || attente < attenteMax-time.Second {
		t.Errorf("attente %v : doit être plafonnée à %v", attente, attenteMax)
	}
	// Une arrivée proche : on repasse juste après.
	tache2, _, j2 := nouveau()
	j2.etat.Vols = []Vol{{Origine: lune(3, 100, 8), Destination: lune(3, 200, 8), Dans: 2 * time.Minute}}
	tache2.Controler()
	a := tache2.prochaine.Sub(tache2.local())
	if a < 2*time.Minute || a > 2*time.Minute+10*time.Second {
		t.Errorf("attente %v : arrivée + quelques secondes attendus", a)
	}
}

func TestVolVersUnePlaneteOuUneLuneHorsListeNEstPasLaBanque(t *testing.T) {
	tache, _, j := nouveau()
	j.etat.Vols = []Vol{{Origine: lune(3, 100, 8), Destination: lune(9, 9, 9), Dans: time.Hour}}
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatalf("un vol vers une lune hors de la liste ne doit pas retenir la banque posée : %d envoi(s)", len(j.envois))
	}
}

func TestRienAFaireSiLaBanqueNEstNullePart(t *testing.T) {
	tache, _, j := nouveau()
	j.inv[1] = Inventaire{}
	tache.Controler()
	if len(j.envois) != 0 || j.lectures != 3 {
		t.Fatalf("%d envoi(s), %d lecture(s)", len(j.envois), j.lectures)
	}
}

func TestAucunEmplacementLibre(t *testing.T) {
	tache, _, j := nouveau()
	j.etat.Utilises = j.etat.Total
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatal("envoi sans emplacement de flotte libre")
	}
	if tache.prochaine.Sub(tache.local()) > time.Minute {
		t.Error("la banque est posée : nouvel essai rapide attendu")
	}
}

func TestPasAssezDeDeuterium(t *testing.T) {
	tache, _, j := nouveau()
	j.carburant = 5_000_000
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatal("envoi sans deutérium pour le vol")
	}
}

func TestRefusDuJeuArreteLePassageEtReessaieVite(t *testing.T) {
	tache, _, j := nouveau()
	j.refuser = true
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatal("envoi alors que le jeu refuse")
	}
	if a := tache.prochaine.Sub(tache.local()); a > time.Minute {
		t.Errorf("après un refus, nouvel essai dans %v : trop long pour une banque posée", a)
	}
	j.refuser = false
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatal("la banque devait repartir au passage suivant")
	}
}

func TestNeRevientPasSurSesPas(t *testing.T) {
	tache, _, j := nouveau()
	tache.Controler() // 1 -> 2 (tirage 0 : la première autre lune)
	if len(j.envois) != 1 || !MemeLune(j.envois[0].dest, lune(3, 200, 8)) {
		t.Fatalf("premier envoi : %+v", j.envois)
	}
	// La banque est posée sur la lune 2 : elle ne doit pas retourner sur la lune 1 d'où elle vient.
	j.inv[1], j.inv[2] = Inventaire{}, j.inv[1]
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.envois) != 2 || !MemeLune(j.envois[1].dest, lune(3, 300, 8)) {
		t.Fatalf("deuxième envoi : %+v", j.envois)
	}
}

func TestLuneInconnueDuRobot(t *testing.T) {
	tache, _, j := nouveau()
	j.lunes = []Cible{cible(1, 100)} // le robot ne connaît qu'une des lunes choisies
	tache.Controler()
	if len(j.envois) != 0 || j.lectures != 0 {
		t.Fatal("la tâche a agi avec moins de deux lunes connues")
	}
}
