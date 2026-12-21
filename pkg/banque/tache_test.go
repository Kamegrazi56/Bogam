package banque

import (
	"errors"
	"strings"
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
	rappels      []ogame.FleetID
	lunes        []Cible
	etat         Etat
	inv          map[ogame.CelestialID]Inventaire
	carburant    int64
	carburantVol func(dest ogame.Coordinate, v ogame.Speed) int64 // si nil : utilise carburant
	duree        func(dest ogame.Coordinate, v ogame.Speed) time.Duration
	avantEnvoi   func(c Cible, dest ogame.Coordinate, v ogame.Speed) // exécuté juste avant la lecture live des ressources
	heure        time.Time                                           // heure du serveur
	heureErr     error
	refuser      bool
	envois       []envoi
	lectures     int // lectures de vaisseaux sur les lunes (Vaisseaux)
	lecturesRes  int // lectures de ressources (uniquement dans EnvoyerTout)
	appelsVols   int // nombre d'appels à Vols (doit être 1 par lune destination, pas 10)
	etats        int
}

func (j *jeuFaux) Lunes() ([]Cible, error) { return append([]Cible{}, j.lunes...), nil }
func (j *jeuFaux) Etat() (Etat, error)     { j.etats++; return j.etat, nil }
func (j *jeuFaux) Vaisseaux(c Cible, types []ogame.ID) (ogame.ShipsInfos, error) {
	j.lectures++
	return Flotte(j.inv[c.ID].Vaisseaux, types), nil
}
func (j *jeuFaux) fuelPour(dest ogame.Coordinate, v ogame.Speed) int64 {
	if j.carburantVol != nil {
		return j.carburantVol(dest, v)
	}
	return j.carburant
}
func (j *jeuFaux) Vols(_ Cible, dest ogame.Coordinate, _ ogame.ShipsInfos) []Option {
	j.appelsVols++
	out := make([]Option, 0, len(Vitesses()))
	for _, v := range Vitesses() {
		d := 2 * time.Hour
		if j.duree != nil {
			d = j.duree(dest, v)
		}
		out = append(out, Option{Destination: dest, Vitesse: v, Duree: d, Carburant: j.fuelPour(dest, v)})
	}
	return out
}
func (j *jeuFaux) HeureServeur() (time.Time, error) { return j.heure, j.heureErr }
func (j *jeuFaux) EnvoyerTout(c Cible, dest ogame.Coordinate, f ogame.ShipsInfos, v ogame.Speed) (ogame.Fleet, error) {
	if j.avantEnvoi != nil {
		j.avantEnvoi(c, dest, v)
	}
	j.lecturesRes++
	if j.refuser {
		return ogame.Fleet{}, errors.New("refusé")
	}
	inv := j.inv[c.ID]
	fuel := j.fuelPour(dest, v)
	if inv.Ressources.Deuterium < fuel {
		return ogame.Fleet{}, ogame.ErrNotEnoughDeuterium
	}
	charge, _, _ := Charge(inv.Ressources, inv.Capacite, fuel)
	j.envois = append(j.envois, envoi{c, dest, f, v, charge})
	return ogame.Fleet{ID: ogame.FleetID(len(j.envois)), Resources: charge}, nil
}

func (j *jeuFaux) Rappeler(id ogame.FleetID) error {
	j.rappels = append(j.rappels, id)
	return nil
}

func cible(id int, s int64) Cible { return Cible{ID: ogame.CelestialID(id), Coord: lune(3, s, 8)} }

func flotte(grands int64) ogame.ShipsInfos {
	var f ogame.ShipsInfos
	f.Set(ogame.LargeCargoID, grands)
	return f
}

// Lundi 7 décembre 2026, 10 h 00, heure du serveur (UTC+1).
var lundi10h = time.Date(2026, 12, 7, 10, 0, 0, 0, time.FixedZone("serveur", 3600))

// planningJour : toutes les journées ont la même plage d'heures autorisées.
func planningJour(debut, fin string) string {
	plage := `[{"start":"` + debut + `","end":"` + fin + `"}]`
	return `{"lun":` + plage + `,"mar":` + plage + `,"mer":` + plage + `,"jeu":` + plage + `,"ven":` + plage + `,"sam":` + plage + `,"dim":` + plage + `}`
}

// avancer fait passer le temps (horloge du robot et heure du serveur).
func avancer(t *Tache, j *jeuFaux, d time.Duration) {
	h := t.local().Add(d)
	t.local = func() time.Time { return h }
	j.heure = h
}

// nouveau : tâche allumée, trois lunes (3:100, 3:200, 3:300), grands transporteurs cochés, la banque
// est posée sur la première lune avec des ressources.
func nouveau() (*Tache, *param, *jeuFaux) {
	p := &param{actif: true,
		entiers:  map[string]int{},
		textes:   map[string]string{CleLunes: "3:100:8 lune ; 3:200:8 lune ; 3:300:8 lune", CleSemaine: planningJour("08:00", "22:00")},
		booleens: map[string]bool{CleVaisseau(ogame.LargeCargoID): true, CleSommeil: true}}
	j := &jeuFaux{
		lunes:     []Cible{cible(1, 100), cible(2, 200), cible(3, 300)},
		etat:      Etat{Utilises: 2, Total: 10},
		carburant: 1000,
		heure:     lundi10h,
		inv: map[ogame.CelestialID]Inventaire{
			1: {Vaisseaux: flotte(1_000_000), Capacite: 5_000_000_000, Ressources: ogame.Resources{Metal: 4_000_000, Crystal: 2_000_000, Deuterium: 1_000_000}},
			2: {},
			3: {},
		},
	}
	t := New(p, func() Jeu { return j }, nil, nil)
	t.tirer = func(int) int { return 0 }
	t.local = func() time.Time { return lundi10h }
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

func TestPlanningVideOuIllisibleNeFaitRien(t *testing.T) {
	for nom, planning := range map[string]string{"vide": "", "aucune plage": `{"lun":[]}`, "illisible": "pas du json", "jour inconnu": `{"xxx":[]}`} {
		tache, p, j := nouveau()
		p.textes[CleSemaine] = planning
		tache.Controler()
		if j.lectures != 0 || j.etats != 0 || len(j.envois) != 0 {
			t.Errorf("%s : la tâche a agi", nom)
		}
		if tache.message == "" {
			t.Errorf("%s : pas de message", nom)
		}
	}
}

func TestHeureDuServeurIllisibleRienNePart(t *testing.T) {
	tache, _, j := nouveau()
	j.heureErr = errors.New("page illisible")
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatal("envoi sans connaître l'heure du serveur")
	}
}

// Seule une vitesse fait arriver la flotte dans la plage 12 h - 13 h : le robot la trouve.
func TestChoisitLaVitesseQuiArriveDansLaPlage(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleSemaine] = planningJour("12:00", "13:00")
	// 10 % = 10 h, 20 % = 9 h … 100 % = 1 h : à 10 h 00, seule la durée de 2 h (90 %) arrive à 12 h 00.
	j.duree = func(_ ogame.Coordinate, v ogame.Speed) time.Duration { return time.Duration(11-int(v)) * time.Hour }
	tache.Controler()
	if len(j.envois) != 1 || j.envois[0].vitesse != ogame.NinetyPercent {
		t.Fatalf("envois : %+v", j.envois)
	}
}

// La destination influe aussi : seule la lune 3:300 est assez loin pour arriver dans la plage.
func TestChoisitLaLuneQuiArriveDansLaPlage(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleSemaine] = planningJour("14:00", "15:00")
	j.duree = func(d ogame.Coordinate, _ ogame.Speed) time.Duration {
		if d.System == 300 {
			return 4*time.Hour + 30*time.Minute // arrivée à 14 h 30
		}
		return 2 * time.Hour // arrivée à 12 h 00 : hors plage
	}
	tache.Controler()
	if len(j.envois) != 1 || !MemeLune(j.envois[0].dest, lune(3, 300, 8)) {
		t.Fatalf("envois : %+v", j.envois)
	}
}

// Aucune durée ne convient : la flotte reste posée, le robot cherche le prochain créneau, puis part
// à l'heure où l'arrivée tombe dans la plage.
func TestAucuneDureeNeConvientOnChercheLeProchainCreneau(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleSemaine] = planningJour("18:00", "20:00")
	tache.Controler() // vol de 2 h : arriverait à 12 h, hors plage
	if len(j.envois) != 0 {
		t.Fatalf("envoi hors des heures autorisées : %+v", j.envois)
	}
	if !strings.Contains(tache.message, "16:00") || !strings.Contains(tache.message, "18:00") {
		t.Errorf("le message doit annoncer le départ de 16 h et l'arrivée de 18 h : %q", tache.message)
	}
	if a := tache.prochaine.Sub(tache.local()); a > attenteMax {
		t.Errorf("attente %v : plafonnée à %v pour relire les flottes", a, attenteMax)
	}
	avancer(tache, j, 59*time.Minute) // 10 h 59 : le créneau est hors de portée
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatalf("envoi à 10 h 59 : %+v", j.envois)
	}
	avancer(tache, j, 5*time.Hour+2*time.Minute) // 16 h 01 : l'arrivée tombe à 18 h 01
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatalf("la flotte devait partir à 16 h : %+v", j.envois)
	}
}

// La plage est trop loin pour tous les vols : le départ prévu est celui du plus proche créneau.
func TestProchainDepartLeJourSuivant(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleSemaine] = `{"mar":[{"start":"08:00","end":"09:00"}]}` // mardi seulement
	tache.Controler()
	if len(j.envois) != 0 || !strings.Contains(tache.message, "06:00") {
		t.Fatalf("départ attendu mardi à 06 h : %q %+v", tache.message, j.envois)
	}
}

// Des cargos ont lancé un rapatriement vers la lune : la flotte attend que les ressources arrivent.
func TestAttendLesRessourcesDuRapatriement(t *testing.T) {
	tache, _, j := nouveau()
	j.etat.Rapatriements = []Vol{
		{Origine: lune(3, 200, 8), Destination: lune(3, 100, 8), Dans: 10 * time.Minute},
		{Origine: lune(3, 300, 8), Destination: lune(3, 100, 8), Dans: 25 * time.Minute},
	}
	tache.Controler()
	if len(j.envois) != 0 {
		t.Fatal("la flotte est partie avant l'arrivée des ressources")
	}
	if a := tache.prochaine.Sub(tache.local()); a != attenteMax { // 25 min d'attente, relues au plus tard toutes les 15 min
		t.Errorf("attente %v : plafonnée à %v", a, attenteMax)
	}
	if !strings.Contains(tache.message, "2 rapatriement") {
		t.Errorf("message : %q", tache.message)
	}
	// Tout est arrivé : la flotte repart tout de suite.
	j.etat.Rapatriements = nil
	tache.prochaine = time.Time{}
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatalf("la flotte devait repartir : %+v", j.envois)
	}
}

// Un rapatriement vers une autre lune que celle où la flotte est posée ne la retient pas.
func TestRapatriementVersUneAutreLuneNeRetientPas(t *testing.T) {
	tache, _, j := nouveau()
	j.etat.Rapatriements = []Vol{{Origine: lune(3, 100, 8), Destination: lune(3, 300, 8), Dans: time.Hour}}
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatalf("envois : %+v", j.envois)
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

// Les ressources ne sont lues qu'APRÈS le choix de destination et de vitesse, en direct au moment
// de l'envoi : des ressources arrivées juste avant le départ sont bien emportées, et le carburant
// exact de la vitesse choisie est retiré.
func TestRessourcesLuesApresChoixDestinationEtVitesse(t *testing.T) {
	tache, _, j := nouveau()
	j.carburantVol = func(_ ogame.Coordinate, v ogame.Speed) int64 {
		return int64(v) * 10_000 // 10 % -> 10 000, 100 % -> 100 000
	}
	// Au moment de l'envoi (après le choix destination + vitesse), un rapatriement vient d'ajouter des ressources.
	j.avantEnvoi = func(c Cible, _ ogame.Coordinate, _ ogame.Speed) {
		inv := j.inv[c.ID]
		inv.Ressources.Metal += 500_000
		inv.Ressources.Crystal += 250_000
		inv.Ressources.Deuterium += 100_000
		j.inv[c.ID] = inv
	}
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatalf("envois : %+v", j.envois)
	}
	if j.lecturesRes != 1 {
		t.Errorf("lecturesRes = %d, attendu 1 (uniquement au moment de l'envoi)", j.lecturesRes)
	}
	// 3 lunes choisies -> 2 autres lunes -> exactement 2 appels Vols (1 par lune, pas 20).
	if j.appelsVols != 2 {
		t.Errorf("appelsVols = %d, attendu 2", j.appelsVols)
	}
	// Vitesse choisie = 10 % (carburant = 10 000) ; toutes les ressources à jour partent moins 10 000 deut.
	attendu := ogame.Resources{Metal: 4_500_000, Crystal: 2_250_000, Deuterium: 1_090_000}
	if j.envois[0].charge != attendu {
		t.Errorf("charge = %+v, attendu %+v", j.envois[0].charge, attendu)
	}
}

// Quand aucun créneau n'est ouvert maintenant, le robot attend sans même lire les ressources.
func TestAucuneLectureRessourcesSiHorsCreneau(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleSemaine] = planningJour("18:00", "20:00")
	tache.Controler()
	if len(j.envois) != 0 || j.lecturesRes != 0 {
		t.Fatalf("envois = %d, lecturesRes = %d : aucune ressource ne devait être lue hors créneau", len(j.envois), j.lecturesRes)
	}
}

// Si la vitesse tirée consomme plus de deutérium que disponible sur la lune, le robot se replie sur
// un vol autorisé moins gourmand au lieu d'abandonner.
func TestRepliSurVitesseMoinsGourmandeSiManqueDeuterium(t *testing.T) {
	tache, _, j := nouveau()
	// On tire la dernière option d'abord (vitesse 100 %, la plus gourmande).
	tache.tirer = func(n int) int { return n - 1 }
	inv := j.inv[1]
	inv.Ressources.Deuterium = 50_000
	j.inv[1] = inv
	j.carburantVol = func(_ ogame.Coordinate, v ogame.Speed) int64 {
		if v == ogame.TenPercent {
			return 10_000 // seule la vitesse 10 % passe avec 50 000 deut
		}
		return 200_000
	}
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatalf("la banque devait se replier sur la vitesse 10 %% : %+v", j.envois)
	}
	if j.envois[0].vitesse != ogame.TenPercent {
		t.Errorf("vitesse = %v, attendu 10 %%", j.envois[0].vitesse)
	}
	if j.envois[0].charge.Deuterium != 40_000 {
		t.Errorf("deutérium embarqué = %d, attendu 40000", j.envois[0].charge.Deuterium)
	}
}

func TestRappelQuandAucunAllerDirectNeConvient(t *testing.T) {
	tache, p, j := nouveau()
	p.textes[CleSemaine] = planningJour("13:00", "14:00")
	tache.Controler() // à 10 h, un aller de 2 h se poserait avant le créneau.
	if len(j.envois) != 1 || !tache.rappelPrevu(1) {
		t.Fatalf("un vol à rappeler était attendu : %s", tache.message)
	}
	envoi := j.envois[0]
	j.etat.Vols = []Vol{{ID: 1, Origine: j.lunes[0].Coord, Destination: envoi.dest, Depart: lundi10h, Dans: 2 * time.Hour}}
	avancer(tache, j, 89*time.Minute)
	j.etat.Vols[0].Dans = 31 * time.Minute
	tache.Controler()
	if len(j.rappels) != 0 || !strings.Contains(tache.message, "11:30") {
		t.Fatalf("rappel attendu à 11 h 30 : %s", tache.message)
	}
	avancer(tache, j, time.Minute)
	j.etat.Vols[0].Dans = 30 * time.Minute
	tache.Controler()
	if len(j.rappels) != 1 || j.rappels[0] != 1 {
		t.Fatalf("rappel attendu pour la banque : %v", j.rappels)
	}
	avancer(tache, j, intervalle)
	j.etat.Vols[0].Retour = true
	j.etat.Vols[0].Dans = 89 * time.Minute
	tache.Controler()
	if len(j.rappels) != 1 || len(j.envois) != 1 {
		t.Fatalf("la banque en retour devait être surveillée sans envoi ni rappel supplémentaire")
	}
}

func TestEscaleRelitLaFlotteApresUnApportAConstruire(t *testing.T) {
	tache, _, j := nouveau()
	inventaire := j.inv[1]
	appels := 0
	tache.FinancerConstruction(func(id ogame.CelestialID, lune ogame.Coordinate, carburant, garderGT int64, f ogame.ShipsInfos) bool {
		appels++
		if id != j.lunes[0].ID || lune != j.lunes[0].Coord || carburant != j.carburant || garderGT != 1 {
			t.Fatalf("mauvaise escale : %d %v %d %d", id, lune, carburant, garderGT)
		}
		if appels == 1 {
			inventaire.Vaisseaux.LargeCargo -= 2
			j.inv[id] = inventaire
			j.etat.Utilises++
			return true
		}
		if f.LargeCargo != inventaire.Vaisseaux.LargeCargo {
			t.Fatalf("flotte non relue : %+v", f)
		}
		return false
	})
	tache.Controler()
	if appels != 1 || len(j.envois) != 0 {
		t.Fatalf("le premier passage doit livrer puis relire : %d, %v", appels, j.envois)
	}
	avancer(tache, j, intervalle)
	tache.Controler()
	if len(j.envois) != 1 || j.envois[0].flotte != inventaire.Vaisseaux {
		t.Fatalf("le départ doit utiliser la flotte restante : %v", j.envois)
	}
}

func TestSlotsBanque(t *testing.T) {
	tache, p, j := nouveau()
	p.entiers[Section] = 1
	j.inv[2] = j.inv[1]
	tache.Controler()
	if len(j.envois) != 1 {
		t.Fatal(j.envois)
	}
}
