package orion

import (
	"errors"
	"log"
	"math/rand/v2"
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
	GalaxyInfos(int64, int64, ...wrapper.Option) (ogame.SystemInfos, error)
	GetShips(ogame.CelestialID, ...wrapper.Option) (ogame.ShipsInfos, error)
	SendOrionRecyclers(ogame.CelestialID, ogame.Coordinate, int64, func() error) error
	GetFleets(...wrapper.Option) ([]ogame.Fleet, ogame.Slots, error)
	Distance(ogame.Coordinate, ogame.Coordinate) int64
	CheckOrionMissionDeparture(ogame.CelestialID, wrapper.OrionDelivery, ogame.ShipsInfos) error
	GetCachedCelestial(wrapper.IntoCelestial) (wrapper.Celestial, error)
	GetOrionOverview(ogame.CelestialID) ([]wrapper.OrionMission, bool, error)
	GetOrionMissions(ogame.CelestialID) ([]wrapper.OrionMission, error)
	GetOrionOffers(ogame.CelestialID) ([]wrapper.OrionOffer, error)
	GetOrionCandidates(ogame.CelestialID, bool) ([]wrapper.OrionDelivery, error)
	GetOrionDeliveries(ogame.CelestialID) ([]wrapper.OrionDelivery, error)
	ScanOrion(ogame.CelestialID, int, func() int64) error
	ActivateOrionMission(ogame.CelestialID, wrapper.OrionDelivery, func(string) bool, func() int64) error
	SendOrionMission(ogame.CelestialID, wrapper.OrionMission, ogame.ShipsInfos, func(string) bool) (ogame.Fleet, error)
	CollectTrackedOrionMission(ogame.CelestialID, int64, bool, bool, func() int64, func() error) (bool, error)
	CollectOrionDelivery(ogame.CelestialID, int64, func() int64) error
}

type Tache struct {
	Suivi          passage.Suivi
	SommeilPrevu   func(time.Duration) bool
	param          Parametres
	jeu            func() Jeu
	auRepos        func() bool
	prochainScan   time.Time
	scansSerie     int
	lireResultats  bool
	departEnCours  ogame.CelestialID
	retourPath     string
	retourNonSauve *suiviRetour
	actionSuivi    bool
	absences       map[ogame.FleetID]bool
}

func New(dataDir string, param Parametres, jeu func() Jeu, auRepos func() bool) *Tache {
	return &Tache{
		param: param, jeu: jeu, auRepos: auRepos,
		absences:   make(map[ogame.FleetID]bool),
		retourPath: filepath.Join(dataDir, "orion-retour.json"),
	}
}

func (t *Tache) Lancer(done, manuel <-chan struct{}) {
	force := false
	for {
		select {
		case <-done:
			return
		default:
		}
		if err := t.controlerPassage(force); err != nil {
			log.Println("Orion :", err)
		}
		force = false
		select {
		case <-done:
			return
		case <-manuel:
			force = true
		case <-time.After(t.attente()):
		}
	}
}

// Conserver le suivi des vols chaque minute et lire rapidement le dernier
// résultat, même quand la pause entre séries a déjà commencé.
func (t *Tache) attente() time.Duration {
	if t.lireResultats && t.scansSerie == 0 {
		return 5 * time.Second
	}
	if d := time.Until(t.prochainScan); d > 0 && d < time.Minute {
		return d
	}
	return time.Minute
}

func (t *Tache) pauseScans() time.Duration {
	mini := max(1, t.param.Entier(Section, "intervalle_min"))
	maxi := max(mini, t.param.Entier(Section, "intervalle_max"))
	return time.Duration(mini)*time.Minute + rand.N(time.Duration(maxi-mini)*time.Minute+1)
}

func (t *Tache) finSerie() {
	t.scansSerie = 0
	t.prochainScan = time.Now().Add(t.pauseScans())
}

// controler effectue au plus une action par passage. Le jeu reste la source
// de l'état des missions, y compris au redémarrage du bot.
func (t *Tache) controler() error { return t.controlerPassage(false) }

func (t *Tache) controlerPassage(force bool) error {
	t.lireResultats = false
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
	suivis, err := t.lireRetours()
	if err != nil {
		return err
	}
	t.actionSuivi = false
	connus := make(map[int64]bool, len(suivis))
	var erreurs error
	for _, suivi := range suivis {
		connus[suivi.Mission] = true
		if len(suivi.Vagues) > 0 {
			attempted, err := t.recycler(jeu, &suivi, time.Now())
			if attempted || t.retourNonSauve != nil {
				return errors.Join(erreurs, err)
			}
			if err != nil {
				log.Println("Orion : contrôle des débris", err)
			}
		}
		if suivi.Flotte == 0 {
			err = t.suivreVolManuel(jeu, suivi, time.Now())
		} else {
			err = t.controlerRetour(jeu, suivi, time.Now())
		}
		erreurs = errors.Join(erreurs, err)
		if t.actionSuivi || t.retourNonSauve != nil {
			return erreurs
		}
	}
	if erreurs != nil {
		return erreurs
	}
	id := t.choisirDepart(jeu)
	if id == 0 {
		return nil
	}
	missions, libre, err := jeu.GetOrionOverview(id)
	if err != nil {
		return err
	}
	// Ignorer les combats non autorisés et les livraisons JcJ désactivées.
	visibles := make([]wrapper.OrionMission, 0, len(missions))
	for _, m := range missions {
		if connus[m.ID] {
			continue
		}
		if m.Defense {
			if t.combatActif(m.PvP) && m.Name == wrapper.OrionCombatName(m.PvP) {
				visibles = append(visibles, m)
			}
			continue
		}
		if !m.PvP || t.secteurActif(true) {
			visibles = append(visibles, m)
		}
	}
	missions = visibles
	if !libre {
		t.scansSerie = 0
	}
	// Mémoriser l’origine pendant que la fiche de la livraison l’affiche.
	// Après la dernière vague il ne reste que l’identifiant et le devis.
	for _, m := range missions {
		if m.Defense || !m.HasFleet || m.LastWaveIn <= 0 {
			continue
		}
		for _, p := range planetes(jeu, t.param.Texte(Section, "origine")) {
			if !p.coord.Equal(m.Origin) {
				continue
			}
			suivi := suiviRetour{PvP: m.PvP, Depart: p.id, Mission: m.ID, FinVagues: finVagues(m)}
			if err := t.enregistrerRetour(suivi); err != nil {
				return err
			}
			connus[m.ID] = true
			if err := t.relayer(jeu, suivi, m); err != nil || t.actionSuivi {
				return err
			}
			break
		}
	}
	for _, mission := range missions {
		if !connus[mission.ID] && !mission.Defense && !mission.PvP && mission.CanCollect && t.peutAgir() {
			return jeu.CollectOrionDelivery(id, mission.ID, t.reserveLithium)
		}
	}
	// Après redémarrage, revenir sur la planète de retrait sans bloquer
	// les autres missions disponibles depuis cette page.
	for _, m := range missions {
		if m.CanSend || connus[m.ID] || m.Defense || m.PvP {
			continue
		}
		for _, p := range planetes(jeu, t.param.Texte(Section, "origine")) {
			if p.coord.Equal(m.Origin) {
				t.departEnCours = p.id
				break
			}
		}
	}
	if t.param.Entier("slots", Section) == 0 || t.coucherProche() {
		return nil
	}
	// Une mission déjà activée peut recevoir sa flotte même à capacité pleine.
	for _, mission := range missions {
		if connus[mission.ID] || mission.HasFleet || !mission.CanSend {
			continue
		}
		if t.peutAgir() && t.autorise(mission.PvP, mission.Defense, mission.Resources) {
			return t.envoyer(jeu, mission, suiviRetour{Defense: mission.Defense, PvP: mission.PvP, Mission: mission.ID, FinVagues: finVagues(mission)})
		}
	}
	if !libre || !t.selectionActive() {
		return nil
	}
	offres, err := jeu.GetOrionCandidates(id, t.combatActif(false) || t.combatActif(true))
	if err != nil {
		return err
	}
	for _, offre := range offres {
		if t.peutAgir() && t.autorise(offre.PvP, offre.Defense, offre.Resources) {
			ships := t.flotte(offre.Defense, offre.PvP)
			err := t.avecDepart(jeu, offre.Target, func(depart ogame.CelestialID) error {
				if err := jeu.CheckOrionMissionDeparture(depart, offre, ships); err != nil {
					return err
				}
				return jeu.ActivateOrionMission(depart, offre, t.nouveauDepart(t.autorisationDepart(jeu, depart, offre.PvP, offre.Defense, offre.Resources, ships)), t.reserveLithium)
			})
			if err == nil {
				t.scansSerie = 0
			}
			if !errors.Is(err, wrapper.ErrOrionReserve) {
				return err
			}
		}
	}
	if ((!force || t.scansSerie > 0) && time.Now().Before(t.prochainScan)) || !t.peutAgir() || t.coucherProche() {
		return nil
	}
	portee := t.param.Entier(Section, "portee_scan")
	err = jeu.ScanOrion(id, portee, func() int64 {
		if t.coucherProche() || t.param.Entier(Section, "portee_scan") != portee || !t.selectionActive() || t.param.Entier("slots", Section) <= 0 {
			return -1
		}
		return t.reserveLithium()
	})
	if err != nil {
		t.finSerie()
		if errors.Is(err, wrapper.ErrOrionReserve) {
			return nil
		}
		return err
	}
	t.scansSerie++
	t.lireResultats = true
	if t.scansSerie == 3 {
		t.finSerie()
	} else {
		t.prochainScan = time.Now().Add(5*time.Second + rand.N(15*time.Second+1))
	}
	return nil
}

// Relire le réglage juste avant le débit. Une valeur négative annule l’action.
func (t *Tache) reserveLithium() int64 {
	if !t.peutAgir() {
		return -1
	}
	return int64(t.param.Entier(Section, "reserve_lithium"))
}

func (t *Tache) coucherProche() bool {
	heures := t.param.Entier(Section, "heures_avant_sommeil")
	return heures > 0 && (t.SommeilPrevu == nil || t.SommeilPrevu(time.Duration(heures)*time.Hour))
}

// Revérifier après les simulations, juste avant l’activation ou le premier envoi.
func (t *Tache) nouveauDepart(autorise func(string) bool) func(string) bool {
	return func(nom string) bool { return !t.coucherProche() && autorise(nom) }
}

func (t *Tache) peutAgir() bool {
	return t.param.Actif(Section) && !t.auRepos()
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

func (t *Tache) autorisationDepart(jeu Jeu, id ogame.CelestialID, pvp, defense bool, ressources wrapper.OrionResources, ships ogame.ShipsInfos) func(string) bool {
	return func(name string) bool {
		if defense && (name != wrapper.OrionCombatName(pvp) || t.flotte(true, pvp) != ships) {
			return false
		}
		return t.param.Entier("slots", Section) > 0 && t.peutAgir() && t.autorise(pvp, defense, ressources) && choisirPlanete(jeu, t.param.Texte(Section, "origine"), id) == id
	}
}

func (t *Tache) departsProches(jeu Jeu, cible ogame.Coordinate) []planete {
	choix := planetes(jeu, t.param.Texte(Section, "origine"))
	sort.SliceStable(choix, func(i, j int) bool {
		return jeu.Distance(choix[i].coord, cible) < jeu.Distance(choix[j].coord, cible)
	})
	return choix
}
func (t *Tache) avecDepart(jeu Jeu, cible ogame.Coordinate, action func(ogame.CelestialID) error) error {
	choix := t.departsProches(jeu, cible)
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

func (t *Tache) flotte(defense, pvp bool) ogame.ShipsInfos {
	if !defense {
		return ogame.ShipsInfos{}
	}
	var flotte ogame.ShipsInfos
	for _, navire := range NaviresDefense(pvp) {
		flotte.Set(navire.ID, int64(t.param.Entier(Section, navire.Cle)))
	}
	return flotte
}

func (t *Tache) combatActif(pvp bool) bool {
	cle := "combats_jce"
	if pvp {
		cle = "combats_jcj"
	}
	return t.param.Booleen(Section, cle) && t.flotte(true, pvp).HasCombatShips()
}

func (t *Tache) autorise(pvp, defense bool, ressources wrapper.OrionResources) bool {
	if defense {
		return t.combatActif(pvp)
	}
	// Une fiche illisible ne convient que si aucun filtre ne limite le secteur.
	if ressources == 0 {
		ressources = wrapper.OrionAllResources
	}
	return t.ressourcesAutorisees(pvp)&ressources == ressources
}
