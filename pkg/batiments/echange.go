package batiments

// Échange de ressources entre planètes pour la tâche Bâtiments (GRAZI-255) :
// partage le moteur de transport (pkg/transport) et le coordinateur avec l'onglet Construire.
//
// Règles appliquées :
//   - planètes uniquement (les lunes ne donnent et ne reçoivent jamais de ressources) ;
//   - grands transporteurs uniquement, mission Transporter, minimum 2 par envoi ;
//   - aucun envoi si l'ensemble des planètes ne couvre pas le coût complet (carburant compris) ;
//   - contrôles avant envoi et à l'arrivée (état réel relu, emplacements libres, pause, sommeil, attaque) ;
//   - coordination et priorité avec Construire : premier payable, puis le plus coûteux en ressources
//     (total métal + cristal + deutérium) en cas d'égalité.

import (
	"fmt"
	"log"
	"math/rand"
	"sort"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/transport"
)

const (
	margeArrivee = 30 * time.Second // après l'arrivée prévue des transporteurs
	graceArrivee = 5 * time.Minute  // au-delà, les ressources manquantes ne viendront plus
	graceFile    = 15 * time.Minute // file occupée à l'arrivée : attente au plus
)

// livraison suit des ressources envoyées vers une planète jusqu'au lancement du bâtiment à l'arrivée.
type livraison struct {
	Escale  bool
	Cible   Cible
	BatID   ogame.ID
	De      int64
	Vers    int64
	Cout    ogame.Resources
	Duree   time.Duration
	Arrivee time.Time
	Envois  int
}

type candidatBatiment struct {
	Cible Cible
	BatID ogame.ID
	De    int64
	Vers  int64
	Cout  ogame.Resources
	Duree time.Duration
	Etat  Etat
}

func versPlaneteTransport(c Cible) transport.Planete {
	coord := c.Coord
	if c.Lune {
		coord.Type = ogame.MoonType
	} else if coord.Type == 0 {
		coord.Type = ogame.PlanetType
	}
	return transport.Planete{ID: c.ID, Nom: c.Nom, Coord: coord}
}

func resIDBatiments(id ogame.CelestialID) string {
	return fmt.Sprintf("batiments:%d", id)
}

func (t *Tache) syncCoord() {
	if t.coord == nil {
		return
	}
	reservations := make([]transport.Reservation, 0, len(t.livraisons))
	for _, liv := range t.livraisons {
		if liv.Cible.Lune {
			continue
		}
		reservations = append(reservations, transport.Reservation{
			ID:             resIDBatiments(liv.Cible.ID),
			Source:         transport.SourceBatiments,
			CibleID:        liv.Cible.ID,
			OccupeBatiment: true,
			OccupeLabo:     liv.BatID == ogame.ResearchLabID,
			Ressources:     map[ogame.CelestialID]ogame.Resources{liv.Cible.ID: transport.Res3(liv.Cout)},
		})
	}
	intentions := make([]transport.Intention, 0, len(t.attentes))
	for _, it := range t.attentes {
		intentions = append(intentions, it)
	}
	t.coord.RemplacerReservations(transport.SourceBatiments, reservations)
	t.coord.DefinirIntentions(transport.SourceBatiments, intentions)
}

// controlerAvecEchange exécute un tour complet quand « Échanger des ressources entre planètes » est actif.
func (t *Tache) controlerAvecEchange(force bool, jeu Jeu, cibles []Cible, exclus map[[3]int64]bool, maxP, maxL Maxima) {
	if t.prendreReveil() {
		// Un réveil du coordinateur (priorité gagnée face à Construire) réévalue aussitôt les besoins en attente.
		for id := range t.attentes {
			delete(t.prochaine, id)
		}
	}

	var planetes []Cible
	planeteParID := map[ogame.CelestialID]Cible{}
	premier := true

	// 1. Exclusions et lunes (les lunes restent strictement locales : aucun échange de ressources).
	for _, c := range cibles {
		if exclus[c.cle()] {
			delete(t.attentes, c.ID)
			delete(t.livraisons, c.ID)
			t.direCible(c, "Exclue dans les réglages.")
			continue
		}
		if c.Lune {
			if !force && t.local().Before(t.prochaine[c.ID]) {
				continue
			}
			if t.dort() || !t.param.Actif(Section) {
				t.syncCoord()
				return
			}
			if !premier && t.pause != nil {
				t.pause(pauseCibles)
			}
			premier = false
			t.Suivi.Debut()
			attente, msg := t.passe(jeu, c, maxL)
			t.direCible(c, msg)
			t.prochaine[c.ID] = t.local().Add(attente)
			continue
		}
		planetes = append(planetes, c)
		planeteParID[c.ID] = c
	}

	jt, okTransport := jeu.(JeuTransport)
	if !okTransport {
		// Faux jeu sans transport : repli propre sur le comportement local habituel.
		for _, p := range planetes {
			if !force && t.local().Before(t.prochaine[p.ID]) {
				continue
			}
			if t.dort() || !t.param.Actif(Section) {
				return
			}
			if !premier && t.pause != nil {
				t.pause(pauseCibles)
			}
			premier = false
			t.Suivi.Debut()
			attente, msg := t.passe(jeu, p, maxP)
			t.direCible(p, msg)
			t.prochaine[p.ID] = t.local().Add(attente)
		}
		return
	}

	// 2. Livraisons en route : contrôle à l'arrivée et lancement automatique de la construction.
	t.traiterLivraisons(jeu, jt, planeteParID, maxP)
	if t.dort() || !t.param.Actif(Section) {
		t.syncCoord()
		return
	}

	// 3. Planètes dont le contrôle est arrivé : choix du prochain bâtiment et de son coût.
	var candidats []candidatBatiment
	for _, p := range planetes {
		if t.livraisons[p.ID] != nil {
			continue
		}
		if !force && t.local().Before(t.prochaine[p.ID]) {
			continue
		}
		if t.dort() || !t.param.Actif(Section) {
			t.syncCoord()
			return
		}
		if !premier && t.pause != nil {
			t.pause(pauseCibles)
		}
		premier = false
		t.Suivi.Debut()
		e, err := jeu.Etat(p)
		if err != nil {
			t.Suivi.Depense(int64(p.ID), passage.Inconnue)
			t.erreur("etat"+p.String(), fmt.Sprintf("Bâtiments : %s illisible (%v).", p, err))
			t.direCible(p, "État illisible, nouvel essai dans quelques minutes.")
			t.prochaine[p.ID] = t.local().Add(attenteErr)
			continue
		}
		t.depenses(p, e, maxP, e.Construction)
		if e.Construction != 0 {
			delete(t.attentes, p.ID)
			d := time.Duration(e.ResteConstruct)*time.Second + margeFin
			t.direCible(p, fmt.Sprintf("Construction en cours : %s.", Nom(e.Construction)))
			t.prochaine[p.ID] = t.local().Add(d)
			continue
		}
		id, ok := t.prochain(e, maxP, false)
		if !ok {
			delete(t.attentes, p.ID)
			if e.ChampsLibres <= 0 {
				t.direCible(p, "Plus de champs libres.")
			} else {
				t.direCible(p, "Rien à construire (niveaux maximum atteints, à 0 ou prérequis manquants).")
			}
			t.prochaine[p.ID] = t.local().Add(t.intervalleAlea())
			continue
		}
		niv := e.niveau(id) + 1
		cout, duree, err := jeu.Cout(p, id)
		if err != nil {
			t.erreur("cout"+p.String(), fmt.Sprintf("Bâtiments : coût de %s illisible sur %s (%v).", Nom(id), p, err))
			t.direCible(p, "Coût illisible, nouvel essai dans quelques minutes.")
			t.prochaine[p.ID] = t.local().Add(attenteErr)
			continue
		}
		cout = transport.Res3(cout)
		if !transport.Positif(cout) {
			delete(t.attentes, p.ID)
			t.direCible(p, "Coût illisible dans le jeu.")
			t.prochaine[p.ID] = t.local().Add(t.intervalleAlea())
			continue
		}
		disponible := e.Dispo
		if t.coord != nil {
			disponible = transport.Deduit(disponible, t.coord.RessourcesReservees(p.ID, ""))
		}
		t.Suivi.Prix(int64(p.ID), id, cout, disponible)
		candidats = append(candidats, candidatBatiment{
			Cible: p, BatID: id, De: e.niveau(id), Vers: niv, Cout: cout, Duree: duree, Etat: e,
		})
		t.attentes[p.ID] = transport.Intention{
			ID:             resIDBatiments(p.ID),
			Source:         transport.SourceBatiments,
			Planete:        versPlaneteTransport(p),
			Nom:            Nom(id),
			Cout:           cout,
			OccupeBatiment: true,
			OccupeLabo:     id == ogame.ResearchLabID,
			Maj:            t.local(),
		}
	}
	t.syncCoord()
	if len(candidats) == 0 {
		return
	}

	// 4. Tri par coût total (métal + cristal + deutérium) décroissant : si plusieurs constructions sont
	// payables ensemble, la plus coûteuse en ressources passe devant.
	sort.SliceStable(candidats, func(i, j int) bool {
		return transport.Total(candidats[i].Cout) > transport.Total(candidats[j].Cout)
	})

	if t.dort() || !t.param.Actif(Section) {
		return
	}
	// Contrôle attaque avant tout envoi ou lancement.
	nAtt, err := jt.Attaques()
	if err != nil {
		t.erreur("attaques", "Bâtiments : liste des événements illisible ("+err.Error()+").")
		for _, cand := range candidats {
			t.direCible(cand.Cible, "Liste des événements illisible : aucun envoi ni lancement.")
			t.prochaine[cand.Cible.ID] = t.local().Add(attenteErr)
		}
		return
	}
	if nAtt > 0 {
		msg := fmt.Sprintf("%d flotte(s) hostile(s) en route : aucun envoi ni lancement.", nAtt)
		for _, cand := range candidats {
			t.direCible(cand.Cible, msg)
			t.prochaine[cand.Cible.ID] = t.local().Add(attenteMin)
		}
		return
	}

	// Verrou d'envoi partagé avec Construire et Recherches : une seule tâche vérifie les stocks et envoie à la fois.
	if t.coord != nil {
		if !t.coord.AcquerirEnvoi(transport.SourceBatiments) {
			msg := "Un autre transport est en cours : attente."
			if src := t.coord.EnvoiEnCours(); src != "" {
				msg = fmt.Sprintf("Un transport de %s est en cours : attente.", transport.NomSource(src))
			}
			for _, cand := range candidats {
				t.direCible(cand.Cible, msg)
				t.prochaine[cand.Cible.ID] = t.local().Add(attenteMin)
			}
			return
		}
		defer t.coord.LibererEnvoi(transport.SourceBatiments)
	}

	// Lecture des stocks planétaires (uniquement si un candidat a besoin d'un transport ou si Construire
	// a déclaré une intention susceptible de l'emporter à l'arbitrage).
	besoinDonneurs := false
	for _, cand := range candidats {
		dispoLocal := cand.Etat.Dispo
		if t.coord != nil {
			dispoLocal = transport.Deduit(dispoLocal, t.coord.RessourcesReservees(cand.Cible.ID, ""))
		}
		if transport.Positif(transport.Manque(cand.Cout, dispoLocal)) {
			besoinDonneurs = true
			break
		}
		if t.coord != nil && t.coord.AutrePlusCouteux(transport.SourceBatiments, cand.Cout) {
			besoinDonneurs = true
			break
		}
	}

	var donneurs []transport.Donneur
	donneurLisible := map[ogame.CelestialID]bool{}
	if besoinDonneurs {
		donneurs, donneurLisible = t.lireDonneurs(jt, planetes)
	}

	// 5. Évaluation et exécution de chaque candidat.
	for idx, cand := range candidats {
		if t.dort() || !t.param.Actif(Section) {
			return
		}
		if t.coord != nil {
			if src, ok := t.coord.BatimentReserve(cand.Cible.ID, ""); ok {
				t.direCible(cand.Cible, fmt.Sprintf("Une livraison de %s est déjà en route vers cette planète : attente.", transport.NomSource(src)))
				t.prochaine[cand.Cible.ID] = t.local().Add(attenteMin)
				continue
			}
			if cand.BatID == ogame.ResearchLabID {
				if src, ok := t.coord.RechercheReservee(""); ok {
					t.direCible(cand.Cible, fmt.Sprintf("Une livraison de recherche (%s) est en route : amélioration du laboratoire différée.", transport.NomSource(src)))
					t.prochaine[cand.Cible.ID] = t.local().Add(attenteMin)
					continue
				}
			}
		}

		var res transport.Resultat
		if besoinDonneurs {
			if !donneurLisible[cand.Cible.ID] {
				t.direCible(cand.Cible, "Stock illisible, nouvel essai dans quelques minutes.")
				t.prochaine[cand.Cible.ID] = t.local().Add(attenteErr)
				continue
			}
			donneursLibres := t.coord.AppliquerReservations("", donneurs)
			res = transport.SimulerEnvois(versPlaneteTransport(cand.Cible), cand.Cout, donneursLibres, jt)
		} else {
			dispoLocal := cand.Etat.Dispo
			if t.coord != nil {
				dispoLocal = transport.Deduit(dispoLocal, t.coord.RessourcesReservees(cand.Cible.ID, ""))
			}
			if m := transport.Manque(cand.Cout, dispoLocal); transport.Positif(m) {
				res = transport.Resultat{Couvert: false, Raison: "manque " + transport.TexteRes(m)}
			} else {
				res = transport.Resultat{Couvert: true, Propre: cand.Cout}
			}
		}

		if !res.Couvert {
			t.direCible(cand.Cible, fmt.Sprintf("Attend les ressources pour %s niveau %d (%s).", Nom(cand.BatID), cand.Vers, res.Raison))
			t.prochaine[cand.Cible.ID] = t.local().Add(t.attenteRessources(cand.Cout, cand.Etat))
			continue
		}

		// Arbitrage de priorité avec Construire (uniquement si un candidat est payable).
		if t.coord != nil && besoinDonneurs {
			dec := t.coord.Arbitrer(transport.Candidat{
				Source:  transport.SourceBatiments,
				Planete: versPlaneteTransport(cand.Cible),
				Nom:     Nom(cand.BatID),
				Cout:    cand.Cout,
				Payable: true,
			}, donneurs, jt, "")
			if !dec.Autorise {
				msg := "Différé : " + dec.Raison + "."
				for _, reste := range candidats[idx:] {
					t.direCible(reste.Cible, msg)
					t.prochaine[reste.Cible.ID] = t.local().Add(attenteMin)
				}
				return
			}
		}

		// Payable sur place : lancement direct.
		if len(res.Envois) == 0 {
			if err := jeu.Construire(cand.Cible, cand.BatID); err != nil {
				t.Suivi.Blocage(int64(cand.Cible.ID), cand.BatID, "Lancement refusé")
				t.erreur("construire"+cand.Cible.String(), fmt.Sprintf("Bâtiments : %s niveau %d refusé sur %s (%v).", Nom(cand.BatID), cand.Vers, cand.Cible, err))
				t.direCible(cand.Cible, fmt.Sprintf("Le jeu a refusé %s niveau %d.", Nom(cand.BatID), cand.Vers))
				t.prochaine[cand.Cible.ID] = t.local().Add(t.intervalleAlea())
				delete(t.attentes, cand.Cible.ID)
				t.syncCoord()
				continue
			}
			t.depenses(cand.Cible, cand.Etat, maxP, cand.BatID)
			log.Printf("Bâtiments : %s niveau %d lancé sur %s (métal %d, cristal %d, deutérium %d).",
				Nom(cand.BatID), cand.Vers, cand.Cible, cand.Cout.Metal, cand.Cout.Crystal, cand.Cout.Deuterium)
			delete(t.attentes, cand.Cible.ID)
			t.syncCoord()
			deduireLocalDonneurs(donneurs, cand.Cible.ID, cand.Cout)
			duree := cand.Duree
			if duree <= 0 {
				duree = attenteMin
			}
			t.direCible(cand.Cible, fmt.Sprintf("Construction lancée : %s niveau %d.", Nom(cand.BatID), cand.Vers))
			t.prochaine[cand.Cible.ID] = t.local().Add(duree + margeFin + time.Duration(rand.Int63n(int64(10*time.Second))))
			continue
		}

		// Transports nécessaires : contrôles réels des donneurs et des emplacements avant tout envoi.
		verif := transport.VerifierDonneursEtSlots(
			res.Envois,
			func(p transport.Planete) (ogame.Resources, int64, error) {
				c, ok := planeteParID[p.ID]
				if !ok || c.Lune {
					return ogame.Resources{}, 0, fmt.Errorf("planète %d introuvable", p.ID)
				}
				return jt.Stock(c)
			},
			jt.EmplacementsLibres,
			t.coord,
			"",
		)
		switch verif.Etat {
		case transport.VerifErreur:
			t.erreur("verif"+cand.Cible.String(), fmt.Sprintf("Bâtiments : %s (%s).", cand.Cible, verif.Message))
			t.direCible(cand.Cible, verif.Message)
			t.prochaine[cand.Cible.ID] = t.local().Add(attenteErr)
			continue
		case transport.VerifRessources, transport.VerifCargos:
			t.direCible(cand.Cible, verif.Message)
			t.prochaine[cand.Cible.ID] = t.local().Add(attenteMin)
			continue
		case transport.VerifSlots:
			// Éviter de retenir Construire tant qu'aucun emplacement de flotte n'est libre.
			delete(t.attentes, cand.Cible.ID)
			t.syncCoord()
			t.direCible(cand.Cible, verif.Message)
			t.prochaine[cand.Cible.ID] = t.local().Add(attenteMin)
			continue
		}

		// Envoi des grands transporteurs (tous les contrôles sont passés).
		var arrivee time.Time
		envoyes := 0
		refuse := false
		var msgRefus string
		for i, env := range res.Envois {
			deCible, ok := planeteParID[env.De.ID]
			if !ok || deCible.Lune {
				refuse = true
				msgRefus = "donneur invalide"
				break
			}
			if err := jt.Transporter(deCible, cand.Cible, env.N, env.Charge); err != nil {
				refuse = true
				msgRefus = fmt.Sprintf("le jeu a refusé l'envoi depuis %s (%v)", env.DeNom, err)
				log.Printf("Bâtiments : %s pour %s niveau %d sur %s.", msgRefus, Nom(cand.BatID), cand.Vers, cand.Cible)
				if i == 0 {
					break
				}
				break
			}
			envoyes++
			arr := t.local().Add(env.Duree)
			if arr.After(arrivee) {
				arrivee = arr
			}
			deduireEnvoiDonneurs(donneurs, env)
			log.Printf("Bâtiments : %d grand(s) transporteur(s) envoyé(s) de %s vers %s pour %s niveau %d (Transporter, arrivée dans %s) avec %s ; carburant %s.",
				env.N, env.DeNom, env.VersNom, Nom(cand.BatID), cand.Vers, env.Duree.Round(time.Second), transport.TexteRes(env.Charge), transport.Milliers(env.Carburant))
		}
		if envoyes == 0 {
			delete(t.attentes, cand.Cible.ID)
			t.syncCoord()
			t.direCible(cand.Cible, fmt.Sprintf("Envoi refusé pour %s niveau %d : %s.", Nom(cand.BatID), cand.Vers, msgRefus))
			t.prochaine[cand.Cible.ID] = t.local().Add(t.intervalleAlea())
			continue
		}
		t.Suivi.Blocage(int64(cand.Cible.ID), cand.BatID, "Livraison en route")
		t.livraisons[cand.Cible.ID] = &livraison{
			Cible:   cand.Cible,
			BatID:   cand.BatID,
			De:      cand.De,
			Vers:    cand.Vers,
			Cout:    cand.Cout,
			Duree:   cand.Duree,
			Arrivee: arrivee,
			Envois:  envoyes,
		}
		delete(t.attentes, cand.Cible.ID)
		t.syncCoord() // enregistre immédiatement la réservation sur la planète cible
		if refuse {
			t.direCible(cand.Cible, fmt.Sprintf("%s ; %d envoi(s) déjà parti(s) pour %s niveau %d (arrivée vers %s).",
				msgRefus, envoyes, Nom(cand.BatID), cand.Vers, arrivee.Local().Format("15:04:05")))
		} else {
			t.direCible(cand.Cible, fmt.Sprintf("Ressources en route (%d envoi(s)) pour %s niveau %d, arrivée vers %s.",
				envoyes, Nom(cand.BatID), cand.Vers, arrivee.Local().Format("15:04:05")))
		}
	}
}

func (t *Tache) lireDonneurs(jt JeuTransport, planetes []Cible) ([]transport.Donneur, map[ogame.CelestialID]bool) {
	out := make([]transport.Donneur, 0, len(planetes))
	lisibles := make(map[ogame.CelestialID]bool, len(planetes))
	unCargo := false
	for _, p := range planetes {
		if p.Lune || transport.EstLune(p.Coord) {
			continue
		}
		res, cargos, err := jt.Stock(p)
		if err != nil {
			t.erreur("stock"+p.String(), fmt.Sprintf("Bâtiments : stock de %s illisible (%v).", p, err))
			continue
		}
		if cargos > 0 {
			unCargo = true
		}
		lisibles[p.ID] = true
		out = append(out, transport.Donneur{
			Planete:    versPlaneteTransport(p),
			Ressources: transport.Res3(res),
			Cargos:     cargos,
		})
	}
	if unCargo {
		capGT := jt.CapaciteGT()
		for i := range out {
			out[i].CapCargo = capGT
		}
	}
	return out, lisibles
}

func deduireLocalDonneurs(donneurs []transport.Donneur, id ogame.CelestialID, cout ogame.Resources) {
	for i := range donneurs {
		if donneurs[i].Planete.ID == id {
			donneurs[i].Ressources = transport.Deduit(donneurs[i].Ressources, cout)
			return
		}
	}
}

func deduireEnvoiDonneurs(donneurs []transport.Donneur, env transport.Envoi) {
	cout := ogame.Resources{
		Metal:     env.Charge.Metal,
		Crystal:   env.Charge.Crystal,
		Deuterium: env.Charge.Deuterium + env.Carburant,
	}
	for i := range donneurs {
		if donneurs[i].Planete.ID == env.De.ID {
			donneurs[i].Ressources = transport.Deduit(donneurs[i].Ressources, cout)
			donneurs[i].Cargos -= env.N
			if donneurs[i].Cargos < 0 {
				donneurs[i].Cargos = 0
			}
			return
		}
	}
}

func (t *Tache) traiterLivraisons(jeu Jeu, jt JeuTransport, planeteParID map[ogame.CelestialID]Cible, maxP Maxima) {
	if len(t.livraisons) == 0 {
		return
	}
	ids := make([]ogame.CelestialID, 0, len(t.livraisons))
	for id := range t.livraisons {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	for _, id := range ids {
		liv := t.livraisons[id]
		if liv == nil {
			continue
		}
		if _, ok := planeteParID[id]; !ok || liv.Cible.Lune {
			delete(t.livraisons, id)
			continue
		}
		now := t.local()
		if now.Before(liv.Arrivee.Add(margeArrivee)) {
			t.direCible(liv.Cible, fmt.Sprintf("Ressources en route (%d envoi(s)) pour %s niveau %d, arrivée vers %s.",
				liv.Envois, Nom(liv.BatID), liv.Vers, liv.Arrivee.Local().Format("15:04:05")))
			continue
		}
		if t.dort() || !t.param.Actif(Section) {
			return
		}
		t.Suivi.Debut()
		nAtt, err := jt.Attaques()
		if err != nil {
			t.erreur("attaques", "Bâtiments : liste des événements illisible ("+err.Error()+").")
			t.direCible(liv.Cible, "Liste des événements illisible : lancement différé.")
			continue
		}
		if nAtt > 0 {
			t.direCible(liv.Cible, fmt.Sprintf("%d flotte(s) hostile(s) en route : lancement de %s niveau %d différé.", nAtt, Nom(liv.BatID), liv.Vers))
			continue
		}
		e, err := jeu.Etat(liv.Cible)
		if err != nil {
			t.erreur("etat"+liv.Cible.String(), fmt.Sprintf("Bâtiments : %s illisible à l'arrivée (%v).", liv.Cible, err))
			t.direCible(liv.Cible, "État illisible à l'arrivée, nouvel essai dans quelques instants.")
			continue
		}
		t.depenses(liv.Cible, e, maxP, e.Construction)
		if e.niveau(liv.BatID) >= liv.Vers {
			delete(t.livraisons, id)
			t.direCible(liv.Cible, fmt.Sprintf("%s a déjà atteint le niveau %d.", Nom(liv.BatID), e.niveau(liv.BatID)))
			t.prochaine[id] = now.Add(t.intervalleAlea())
			continue
		}
		if e.Construction != 0 {
			if now.Before(liv.Arrivee.Add(graceFile)) {
				t.direCible(liv.Cible, fmt.Sprintf("Ressources arrivées pour %s niveau %d, file occupée (%s) : attente.", Nom(liv.BatID), liv.Vers, Nom(e.Construction)))
				continue
			}
			delete(t.livraisons, id)
			msg := fmt.Sprintf("File toujours occupée (%s) après l'arrivée : %s niveau %d non lancé, les ressources restent sur la planète.", Nom(e.Construction), Nom(liv.BatID), liv.Vers)
			log.Printf("Bâtiments : %s — %s", liv.Cible, msg)
			t.direCible(liv.Cible, msg)
			t.prochaine[id] = now.Add(t.intervalleAlea())
			continue
		}
		if e.ChampsLibres <= 0 || !e.peutMonter(liv.BatID, maxP) {
			delete(t.livraisons, id)
			msg := fmt.Sprintf("%s niveau %d impossible à l'arrivée (champs, niveau maximum ou prérequis) : les ressources restent sur la planète.", Nom(liv.BatID), liv.Vers)
			log.Printf("Bâtiments : %s — %s", liv.Cible, msg)
			t.direCible(liv.Cible, msg)
			t.prochaine[id] = now.Add(t.intervalleAlea())
			continue
		}
		cout, duree, err := jeu.Cout(liv.Cible, liv.BatID)
		if err != nil {
			t.erreur("cout"+liv.Cible.String(), fmt.Sprintf("Bâtiments : coût de %s illisible à l'arrivée sur %s (%v).", Nom(liv.BatID), liv.Cible, err))
			t.direCible(liv.Cible, "Coût illisible à l'arrivée, nouvel essai.")
			continue
		}
		if m := transport.Manque(transport.Res3(cout), transport.Res3(e.Dispo)); transport.Positif(m) {
			if now.Before(liv.Arrivee.Add(graceArrivee)) {
				t.direCible(liv.Cible, fmt.Sprintf("Ressources pas encore toutes arrivées pour %s niveau %d (manque %s) : nouvel essai.", Nom(liv.BatID), liv.Vers, transport.TexteRes(m)))
				continue
			}
			delete(t.livraisons, id)
			msg := fmt.Sprintf("Il manque %s après l'arrivée : %s niveau %d non lancé, les ressources restent sur la planète.", transport.TexteRes(m), Nom(liv.BatID), liv.Vers)
			log.Printf("Bâtiments : %s — %s", liv.Cible, msg)
			t.direCible(liv.Cible, msg)
			t.prochaine[id] = now.Add(t.intervalleAlea())
			continue
		}
		delete(t.livraisons, id)
		if err := jeu.Construire(liv.Cible, liv.BatID); err != nil {
			t.Suivi.Blocage(int64(liv.Cible.ID), liv.BatID, "Lancement refusé")
			t.erreur("construire"+liv.Cible.String(), fmt.Sprintf("Bâtiments : %s niveau %d refusé sur %s après livraison (%v).", Nom(liv.BatID), liv.Vers, liv.Cible, err))
			t.direCible(liv.Cible, fmt.Sprintf("Le jeu a refusé %s niveau %d après livraison.", Nom(liv.BatID), liv.Vers))
			t.prochaine[id] = now.Add(t.intervalleAlea())
			continue
		}
		t.depenses(liv.Cible, e, maxP, liv.BatID)
		log.Printf("Bâtiments : %s niveau %d lancé après livraison sur %s (métal %d, cristal %d, deutérium %d).",
			Nom(liv.BatID), liv.Vers, liv.Cible, cout.Metal, cout.Crystal, cout.Deuterium)
		if duree <= 0 {
			duree = attenteMin
		}
		t.direCible(liv.Cible, fmt.Sprintf("Construction lancée après livraison : %s niveau %d.", Nom(liv.BatID), liv.Vers))
		t.prochaine[id] = now.Add(duree + margeFin + time.Duration(rand.Int63n(int64(10*time.Second))))
	}
	t.syncCoord()
}

// FinancerEscale suit un apport lunaire comme les autres livraisons de Bâtiments.
func (t *Tache) FinancerEscale(lune ogame.Coordinate, apporter transport.ApportEscale) bool {
	if !t.param.Actif(Section) || t.dort() || !t.tourMu.TryLock() {
		return false
	}
	defer t.tourMu.Unlock()
	jeu := t.jeu()
	if _, ok := jeu.(JeuTransport); !ok {
		return false
	}
	exclus, err := ParserExclusions(t.param.Texte(Section, CleExclure))
	if err != nil {
		return false
	}
	cibles, err := jeu.Cibles()
	if err != nil {
		return false
	}
	for _, p := range cibles {
		cible := versPlaneteTransport(p)
		if !transport.LuneLiee(lune, cible.Coord) || exclus[p.cle()] || t.livraisons[p.ID] != nil {
			continue
		}
		if _, pris := t.coord.BatimentReserve(p.ID, ""); pris {
			return false
		}
		e, err := jeu.Etat(p)
		if err != nil || e.Construction != 0 {
			return false
		}
		id, ok := t.prochain(e, LireMaxima(t.param.Entier, false), false)
		if !ok {
			return false
		}
		if id == ogame.ResearchLabID {
			if _, pris := t.coord.RechercheReservee(""); pris {
				return false
			}
		}
		cout, duree, err := jeu.Cout(p, id)
		if err != nil || !transport.Positif(transport.Manque(cout, e.Dispo)) || t.dort() || !t.param.Actif(Section) {
			return false
		}
		vol, parti := apporter(cible, cout)
		if !parti {
			return false
		}
		niv := e.niveau(id)
		t.depenses(p, e, LireMaxima(t.param.Entier, false), 0)
		t.Suivi.Blocage(int64(p.ID), id, "Livraison en route")
		t.livraisons[p.ID] = &livraison{Escale: true, Cible: p, BatID: id, De: niv, Vers: niv + 1, Cout: cout, Duree: duree, Arrivee: t.local().Add(vol), Envois: 1}
		delete(t.attentes, p.ID)
		t.syncCoord()
		t.direCible(p, "Apport de la Banque en route pour "+Nom(id)+".")
		log.Printf("Bâtiments : apport de la Banque pour %s niveau %d sur %s.", Nom(id), niv+1, p)
		return true
	}
	return false
}
