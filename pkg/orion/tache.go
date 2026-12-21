package orion

import (
	"errors"
	"log"
	"math"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

const Section = "orion"

type Parametres interface {
	Actif(section string) bool
	Booleen(section, cle string) bool
	Entier(section, cle string) int
	Texte(section, cle string) string
}

type Jeu interface {
	GetFleets(...wrapper.Option) ([]ogame.Fleet, ogame.Slots, error)
	Distance(ogame.Coordinate, ogame.Coordinate) int64
	CheckOrionDeparture(ogame.CelestialID, wrapper.OrionDelivery) error
	GetCachedCelestial(wrapper.IntoCelestial) (wrapper.Celestial, error)
	GetOrionMissions(ogame.CelestialID) ([]wrapper.OrionMission, error)
	GetOrionOffers(ogame.CelestialID) ([]wrapper.OrionOffer, error)
	GetOrionDeliveries(ogame.CelestialID) ([]wrapper.OrionDelivery, error)
	ServerTime() (time.Time, error)
	ScanOrion(ogame.CelestialID, func() (bool, error)) error
	ActivateOrionDelivery(ogame.CelestialID, int64, int64, func(string) bool) error
	SendOrionDelivery(ogame.CelestialID, int64, func(string) bool) (ogame.Fleet, error)
	CollectTrackedOrionDelivery(ogame.CelestialID, int64, func() error) (bool, error)
	CollectOrionDelivery(ogame.CelestialID, int64, int64) error
}

type Tache struct {
	Suivi          passage.Suivi
	param          Parametres
	jeu            func() Jeu
	auRepos        func() bool
	prochainScan   time.Time
	departEnCours  ogame.CelestialID
	quotaPath      string
	retourPath     string
	retourNonSauve *suiviRetour
	absence        ogame.FleetID
}

func New(dataDir string, param Parametres, jeu func() Jeu, auRepos func() bool) *Tache {
	return &Tache{
		param: param, jeu: jeu, auRepos: auRepos,
		quotaPath:  filepath.Join(dataDir, "orion-scans.json"),
		retourPath: filepath.Join(dataDir, "orion-retour.json"),
	}
}

func (t *Tache) Lancer(done, manuel <-chan struct{}) {
	passage.Boucle(done, manuel, nil, time.Minute, func(force bool) {
		if err := t.controlerPassage(force); err != nil {
			log.Println("Orion :", err)
		}
	})
}

// controler effectue au plus une action par passage. Le jeu reste la source
// de l'état des missions, y compris au redémarrage du bot.
func (t *Tache) controler() error { return t.controlerPassage(false) }

func (t *Tache) controlerPassage(force bool) error {
	var echeance *time.Time
	defer func() { t.Suivi.Fin(echeance) }()
	if !t.peutAgir() {
		return nil
	}
	jeu := t.jeu()
	if jeu == nil {
		return nil
	}
	t.Suivi.Debut()
	echeance = &t.prochainScan
	suivi, err := t.lireRetour()
	if err != nil {
		return err
	}
	if suivi != nil {
		return t.controlerRetour(jeu, *suivi, time.Now())
	}
	id := t.choisirDepart(jeu)
	if id == 0 {
		return nil
	}
	missions, err := jeu.GetOrionMissions(id)
	if err != nil {
		return err
	}
	for _, mission := range missions {
		if mission.CanCollect && t.peutAgir() {
			return jeu.CollectOrionDelivery(id, mission.ID, math.MaxInt64)
		}
	}
	if t.param.Entier("slots", Section) == 0 {
		return nil
	}
	// After a restart the first selected planet may differ from the actual origin.
	for _, mission := range missions {
		if !mission.CanSend {
			for _, p := range planetes(jeu, t.param.Texte(Section, "origine")) {
				if p.coord.Equal(mission.Origin) {
					t.departEnCours = p.id
					break
				}
			}
			return nil
		}
	}
	for _, mission := range missions {
		if mission.CanSend && t.autoriseLivraisonJcE(mission.Name) {
			return t.avecDepart(jeu, mission.Target, func(depart ogame.CelestialID) error {
				flotte, err := jeu.SendOrionDelivery(depart, mission.ID, t.autorisationDepart(jeu, depart))
				if err != nil {
					return err
				}
				return t.enregistrerRetour(suiviRetour{Depart: depart, Mission: mission.ID, Flotte: flotte.ID, Prevu: heureRetour(flotte, time.Now())})
			})
		}
	}
	if !t.selectionActive() {
		return nil
	}
	if len(missions) > 0 {
		t.departEnCours = id
		return nil
	}
	if t.departEnCours != 0 {
		t.departEnCours = 0
		return nil
	}
	livraisons, err := jeu.GetOrionDeliveries(id)
	if err != nil {
		return err
	}
	for _, livraison := range livraisons {
		if t.autoriseLivraisonJcE(livraison.Name) {
			return t.avecDepart(jeu, livraison.Target, func(depart ogame.CelestialID) error {
				if err := jeu.CheckOrionDeparture(depart, livraison); err != nil {
					return err
				}
				return jeu.ActivateOrionDelivery(depart, livraison.ID, livraison.RewardLithiumCost, t.autorisationDepart(jeu, depart))
			})
		}
	}
	if (!force && time.Now().Before(t.prochainScan)) || !t.peutAgir() {
		return nil
	}
	t.prochainScan = time.Now().Add(15 * time.Minute)
	serverTime, err := jeu.ServerTime()
	if err != nil {
		return err
	}
	started := time.Now()
	return jeu.ScanOrion(id, func() (bool, error) {
		if !t.peutAgir() || !t.selectionActive() {
			return false, nil
		}
		return reserveScan(t.quotaPath, serverTime.Add(time.Since(started)), t.param.Entier(Section, "scans_par_jour"))
	})
}

func (t *Tache) peutAgir() bool {
	return t.param.Actif(Section) && t.param.Entier(Section, "scans_par_jour") > 0 && !t.auRepos()
}

func (t *Tache) choisirDepart(jeu Jeu) ogame.CelestialID {
	id := choisirPlanete(jeu, t.param.Texte(Section, "origine"), t.departEnCours)
	if id != t.departEnCours {
		t.departEnCours = 0
	}
	return id
}

func choisirPlanete(jeu Jeu, origine string, enCours ogame.CelestialID) ogame.CelestialID {
	planets := planetes(jeu, origine)
	for _, p := range planets {
		if p.id == enCours {
			return enCours
		}
	}
	if len(planets) == 0 {
		return 0
	}
	return planets[0].id
}

type planete struct {
	id    ogame.CelestialID
	coord ogame.Coordinate
}

func (t *Tache) autorisationDepart(jeu Jeu, id ogame.CelestialID) func(string) bool {
	return func(nom string) bool {
		return t.param.Entier("slots", Section) > 0 && t.autoriseLivraisonJcE(nom) && choisirPlanete(jeu, t.param.Texte(Section, "origine"), id) == id
	}
}

func (t *Tache) avecDepart(jeu Jeu, cible ogame.Coordinate, action func(ogame.CelestialID) error) error {
	choix := planetes(jeu, t.param.Texte(Section, "origine"))
	sort.SliceStable(choix, func(i, j int) bool {
		return jeu.Distance(choix[i].coord, cible) < jeu.Distance(choix[j].coord, cible)
	})
	var err error = wrapper.ErrOrionDeparture
	for _, p := range choix {
		err = action(p.id)
		if err == nil {
			t.departEnCours = p.id
			return nil
		}
		// Un refus incertain après envoi ne doit jamais provoquer un second départ.
		if !errors.Is(err, wrapper.ErrOrionDeparture) {
			return err
		}
	}
	return err
}

func planetes(jeu Jeu, origine string) []planete {
	var ids []planete
	vus := make(map[ogame.CelestialID]bool)
	for _, texte := range strings.FieldsFunc(origine, func(r rune) bool { return r == ';' || r == '\n' }) {
		coord, err := ogame.ParseCoord(strings.TrimSpace(texte))
		if err != nil || !coord.IsPlanet() {
			continue
		}
		celeste, err := jeu.GetCachedCelestial(coord)
		if err != nil || celeste == nil {
			continue
		}
		id := celeste.GetID()
		if id != 0 && !vus[id] {
			vus[id] = true
			ids = append(ids, planete{id, coord})
		}
	}
	return ids
}
