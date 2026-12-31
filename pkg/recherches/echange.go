package recherches

// Échange de ressources entre planètes pour la tâche Recherches (GRAZI-257) :
// partage le moteur de transport (pkg/transport) et le coordinateur avec Construire et Bâtiments.
//
// Règles appliquées :
//   - planètes uniquement (les lunes ne donnent et ne reçoivent jamais de ressources) ;
//   - grands transporteurs uniquement, mission Transporter, minimum 2 par envoi ;
//   - aucun envoi si l'ensemble des planètes ne couvre pas le coût complet (carburant compris) ;
//   - contrôles avant envoi et à l'arrivée (état réel relu, emplacements libres, pause, sommeil, attaque) ;
//   - coordination et priorité avec Construire et Bâtiments : premier payable, puis le plus coûteux
//     en ressources (total métal + cristal + deutérium) en cas d'égalité.

import (
	"fmt"
	"log"
	"math/rand"
	"time"

	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/transport"
)

const (
	margeArrivee = 30 * time.Second // après l'arrivée prévue des transporteurs
	graceArrivee = 5 * time.Minute  // au-delà, les ressources manquantes ne viendront plus
	graceFile    = 15 * time.Minute // recherche ou laboratoire occupé à l'arrivée : attente au plus
)

// livraison suit des ressources envoyées vers la planète de recherche jusqu'au lancement à l'arrivée.
type livraison struct {
	Cible   Cible
	RechID  ogame.ID
	De      int64
	Vers    int64
	Cout    ogame.Resources
	Duree   time.Duration
	Arrivee time.Time
	Envois  int
}

func versPlaneteTransport(c Cible) transport.Planete {
	coord := c.Coord
	if coord.Type == 0 {
		coord.Type = ogame.PlanetType
	}
	return transport.Planete{ID: c.ID, Nom: c.Nom, Coord: coord}
}

func resIDRecherches(id ogame.CelestialID) string {
	return fmt.Sprintf("recherches:%d", id)
}

func (t *Tache) syncCoord() {
	if t.coord == nil {
		return
	}
	var reservations []transport.Reservation
	if t.livraison != nil && !transport.EstLune(t.livraison.Cible.Coord) {
		liv := t.livraison
		reservations = append(reservations, transport.Reservation{
			ID:              resIDRecherches(liv.Cible.ID),
			Source:          transport.SourceRecherches,
			CibleID:         liv.Cible.ID,
			OccupeRecherche: true,
			Ressources:      map[ogame.CelestialID]ogame.Resources{liv.Cible.ID: transport.Res3(liv.Cout)},
		})
	}
	var intentions []transport.Intention
	if t.intention != nil {
		intentions = append(intentions, *t.intention)
	}
	t.coord.RemplacerReservations(transport.SourceRecherches, reservations)
	t.coord.DefinirIntentions(transport.SourceRecherches, intentions)
}

// passeAvecEchange exécute un tour de la planète de recherche quand « Échanger des ressources entre
// planètes » est actif.
func (t *Tache) passeAvecEchange(jeu Jeu, jt JeuTransport, c Cible, planetes []Cible, max Maxima) {
	if transport.EstLune(c.Coord) {
		t.intention = nil
		t.syncCoord()
		t.direCible(c, "Les échanges de ressources ne s'appliquent pas aux lunes.")
		t.prochaine = t.local().Add(t.intervalleAlea())
		return
	}
	e, err := jeu.Etat(c)
	if err != nil {
		t.Suivi.Depense(0, passage.Inconnue)
		t.erreur("etat"+c.String(), fmt.Sprintf("Recherches : %s illisible (%v).", c, err))
		t.direCible(c, "État illisible, nouvel essai dans quelques minutes.")
		t.prochaine = t.local().Add(attenteErr)
		return
	}
	t.depenses(c, e, max, e.Recherche)
	if e.Laboratoire == 0 {
		t.intention = nil
		t.syncCoord()
		t.direCible(c, "Pas de laboratoire de recherche sur cette planète.")
		t.prochaine = t.local().Add(t.intervalleAlea())
		return
	}
	if e.Recherche != 0 {
		t.intention = nil
		t.syncCoord()
		d := time.Duration(e.ResteRecherche)*time.Second + margeFin
		t.direCible(c, fmt.Sprintf("Recherche en cours : %s.", Nom(e.Recherche)))
		t.prochaine = t.local().Add(d)
		return
	}
	if e.LaboEnHausse {
		t.intention = nil
		t.syncCoord()
		d := time.Duration(e.ResteLabo)*time.Second + margeFin
		t.direCible(c, "Le laboratoire est en construction : les recherches attendent.")
		t.prochaine = t.local().Add(d)
		return
	}
	id, ok := Prochain(e, max)
	if !ok {
		t.intention = nil
		t.syncCoord()
		t.direCible(c, "Rien à rechercher (niveaux maximum atteints, à 0 ou prérequis manquants).")
		t.prochaine = t.local().Add(t.intervalleAlea())
		return
	}
	niv := e.Recherches[id] + 1
	cout, duree, err := jeu.Cout(c, id)
	if err != nil {
		t.erreur("cout"+c.String(), fmt.Sprintf("Recherches : coût de %s illisible (%v).", Nom(id), err))
		t.direCible(c, "Coût illisible, nouvel essai dans quelques minutes.")
		t.prochaine = t.local().Add(attenteErr)
		return
	}
	cout = transport.Res3(cout)
	if !transport.Positif(cout) {
		t.intention = nil
		t.syncCoord()
		t.direCible(c, "Coût illisible dans le jeu.")
		t.prochaine = t.local().Add(t.intervalleAlea())
		return
	}

	t.intention = &transport.Intention{
		ID:              resIDRecherches(c.ID),
		Source:          transport.SourceRecherches,
		Planete:         versPlaneteTransport(c),
		Nom:             Nom(id),
		Cout:            cout,
		OccupeRecherche: true,
		Maj:             t.local(),
	}
	t.syncCoord()

	if t.dort() || !t.param.Actif(Section) {
		return
	}
	// Contrôle attaque avant tout envoi ou lancement.
	nAtt, err := jt.Attaques()
	if err != nil {
		t.erreur("attaques", "Recherches : liste des événements illisible ("+err.Error()+").")
		t.direCible(c, "Liste des événements illisible : aucun envoi ni lancement.")
		t.prochaine = t.local().Add(attenteErr)
		return
	}
	if nAtt > 0 {
		t.direCible(c, fmt.Sprintf("%d flotte(s) hostile(s) en route : aucun envoi ni lancement.", nAtt))
		t.prochaine = t.local().Add(attenteMin)
		return
	}

	// Verrou d'envoi partagé avec Construire et Bâtiments : une seule tâche vérifie les stocks et envoie à la fois.
	if t.coord != nil {
		if !t.coord.AcquerirEnvoi(transport.SourceRecherches) {
			msg := "Un autre transport est en cours : attente."
			if src := t.coord.EnvoiEnCours(); src != "" {
				msg = fmt.Sprintf("Un transport de %s est en cours : attente.", transport.NomSource(src))
			}
			t.direCible(c, msg)
			t.prochaine = t.local().Add(attenteMin)
			return
		}
		defer t.coord.LibererEnvoi(transport.SourceRecherches)
	}

	if t.coord != nil {
		if src, ok := t.coord.RechercheReservee(""); ok {
			t.direCible(c, fmt.Sprintf("Une livraison de recherche (%s) est déjà en route : attente.", transport.NomSource(src)))
			t.prochaine = t.local().Add(attenteMin)
			return
		}
		if src, ok := t.coord.LaboReserve(""); ok {
			t.direCible(c, fmt.Sprintf("Une livraison de laboratoire (%s) est déjà en route : attente.", transport.NomSource(src)))
			t.prochaine = t.local().Add(attenteMin)
			return
		}
	}

	// Lecture des stocks planétaires (uniquement si un transport est nécessaire ou si une autre tâche
	// a déclaré une intention susceptible de l'emporter à l'arbitrage).
	dispoLocal := e.Dispo
	if t.coord != nil {
		dispoLocal = transport.Deduit(dispoLocal, t.coord.RessourcesReservees(c.ID, ""))
	}
	t.Suivi.Prix(0, id, cout, dispoLocal)
	besoinDonneurs := transport.Positif(transport.Manque(cout, dispoLocal)) ||
		(t.coord != nil && t.coord.AutrePlusCouteux(transport.SourceRecherches, cout))

	var donneurs []transport.Donneur
	var res transport.Resultat
	if besoinDonneurs {
		var donneurLisible map[ogame.CelestialID]bool
		donneurs, donneurLisible = t.lireDonneurs(jt, planetes)
		if !donneurLisible[c.ID] {
			t.direCible(c, "Stock illisible, nouvel essai dans quelques minutes.")
			t.prochaine = t.local().Add(attenteErr)
			return
		}
		donneursLibres := t.coord.AppliquerReservations("", donneurs)
		res = transport.SimulerEnvois(versPlaneteTransport(c), cout, donneursLibres, jt)
	} else {
		res = transport.Resultat{Couvert: true, Propre: cout}
	}

	if !res.Couvert {
		t.direCible(c, fmt.Sprintf("Attend les ressources pour %s niveau %d (%s).", Nom(id), niv, res.Raison))
		t.prochaine = t.local().Add(t.attenteRessources(cout, e))
		return
	}

	// Arbitrage de priorité avec Construire et Bâtiments (uniquement si payable).
	if t.coord != nil && besoinDonneurs {
		dec := t.coord.Arbitrer(transport.Candidat{
			Source:  transport.SourceRecherches,
			Planete: versPlaneteTransport(c),
			Nom:     Nom(id),
			Cout:    cout,
			Payable: true,
		}, donneurs, jt, "")
		if !dec.Autorise {
			t.direCible(c, "Différé : "+dec.Raison+".")
			t.prochaine = t.local().Add(attenteMin)
			return
		}
	}

	// Payable sur place : lancement direct.
	if len(res.Envois) == 0 {
		t.intention = nil
		t.syncCoord()
		if err := jeu.Lancer(c, id); err != nil {
			t.Suivi.Blocage(0, id, "Lancement refusé")
			t.erreur("lancer"+c.String(), fmt.Sprintf("Recherches : %s niveau %d refusée sur %s (%v).", Nom(id), niv, c, err))
			t.direCible(c, fmt.Sprintf("Le jeu a refusé %s niveau %d.", Nom(id), niv))
			t.prochaine = t.local().Add(t.intervalleAlea())
			return
		}
		t.depenses(c, e, max, id)
		log.Printf("Recherches : %s niveau %d lancée sur %s (métal %d, cristal %d, deutérium %d).",
			Nom(id), niv, c, cout.Metal, cout.Crystal, cout.Deuterium)
		if duree <= 0 {
			duree = attenteMin
		}
		t.direCible(c, fmt.Sprintf("Recherche lancée : %s niveau %d.", Nom(id), niv))
		t.prochaine = t.local().Add(duree + margeFin + time.Duration(rand.Int63n(int64(10*time.Second))))
		return
	}

	planeteParID := make(map[ogame.CelestialID]Cible, len(planetes))
	for _, p := range planetes {
		if !transport.EstLune(p.Coord) {
			planeteParID[p.ID] = p
		}
	}

	// Transports nécessaires : contrôles réels des donneurs et des emplacements avant tout envoi.
	verif := transport.VerifierDonneursEtSlots(
		res.Envois,
		func(p transport.Planete) (ogame.Resources, int64, error) {
			ci, ok := planeteParID[p.ID]
			if !ok || transport.EstLune(ci.Coord) {
				return ogame.Resources{}, 0, fmt.Errorf("planète %d introuvable", p.ID)
			}
			return jt.Stock(ci)
		},
		jt.EmplacementsLibres,
		t.coord,
		"",
	)
	switch verif.Etat {
	case transport.VerifErreur:
		t.erreur("verif"+c.String(), fmt.Sprintf("Recherches : %s (%s).", c, verif.Message))
		t.direCible(c, verif.Message)
		t.prochaine = t.local().Add(attenteErr)
		return
	case transport.VerifRessources, transport.VerifCargos:
		t.direCible(c, verif.Message)
		t.prochaine = t.local().Add(attenteMin)
		return
	case transport.VerifSlots:
		// Éviter de retenir Construire ou Bâtiments tant qu'aucun emplacement de flotte n'est libre.
		t.intention = nil
		t.syncCoord()
		t.direCible(c, verif.Message)
		t.prochaine = t.local().Add(attenteMin)
		return
	}

	// Envoi des grands transporteurs (tous les contrôles sont passés).
	var arrivee time.Time
	envoyes := 0
	refuse := false
	var msgRefus string
	for _, env := range res.Envois {
		deCible, ok := planeteParID[env.De.ID]
		if !ok || transport.EstLune(deCible.Coord) {
			refuse = true
			msgRefus = "donneur invalide"
			break
		}
		if err := jt.Transporter(deCible, c, env.N, env.Charge); err != nil {
			refuse = true
			msgRefus = fmt.Sprintf("le jeu a refusé l'envoi depuis %s (%v)", env.DeNom, err)
			log.Printf("Recherches : %s pour %s niveau %d sur %s.", msgRefus, Nom(id), niv, c)
			break
		}
		envoyes++
		arr := t.local().Add(env.Duree)
		if arr.After(arrivee) {
			arrivee = arr
		}
		log.Printf("Recherches : %d grand(s) transporteur(s) envoyé(s) de %s vers %s pour %s niveau %d (Transporter, arrivée dans %s) avec %s ; carburant %s.",
			env.N, env.DeNom, env.VersNom, Nom(id), niv, env.Duree.Round(time.Second), transport.TexteRes(env.Charge), transport.Milliers(env.Carburant))
	}
	if envoyes == 0 {
		t.intention = nil
		t.syncCoord()
		t.direCible(c, fmt.Sprintf("Envoi refusé pour %s niveau %d : %s.", Nom(id), niv, msgRefus))
		t.prochaine = t.local().Add(t.intervalleAlea())
		return
	}
	t.Suivi.Blocage(0, id, "Livraison en route")
	t.livraison = &livraison{
		Cible:   c,
		RechID:  id,
		De:      e.Recherches[id],
		Vers:    niv,
		Cout:    cout,
		Duree:   duree,
		Arrivee: arrivee,
		Envois:  envoyes,
	}
	t.intention = nil
	t.syncCoord() // enregistre immédiatement la réservation de recherche et de ressources sur la cible
	if refuse {
		t.direCible(c, fmt.Sprintf("%s ; %d envoi(s) déjà parti(s) pour %s niveau %d (arrivée vers %s).",
			msgRefus, envoyes, Nom(id), niv, arrivee.Local().Format("15:04:05")))
	} else {
		t.direCible(c, fmt.Sprintf("Ressources en route (%d envoi(s)) pour %s niveau %d, arrivée vers %s.",
			envoyes, Nom(id), niv, arrivee.Local().Format("15:04:05")))
	}
}

func (t *Tache) lireDonneurs(jt JeuTransport, planetes []Cible) ([]transport.Donneur, map[ogame.CelestialID]bool) {
	out := make([]transport.Donneur, 0, len(planetes))
	lisibles := make(map[ogame.CelestialID]bool, len(planetes))
	unCargo := false
	for _, p := range planetes {
		if transport.EstLune(p.Coord) {
			continue
		}
		res, cargos, err := jt.Stock(p)
		if err != nil {
			t.erreur("stock"+p.String(), fmt.Sprintf("Recherches : stock de %s illisible (%v).", p, err))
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

func (t *Tache) traiterLivraison(jeu Jeu, jt JeuTransport, max Maxima) {
	liv := t.livraison
	if liv == nil {
		return
	}
	if transport.EstLune(liv.Cible.Coord) {
		t.livraison = nil
		t.syncCoord()
		return
	}
	now := t.local()
	if now.Before(liv.Arrivee.Add(margeArrivee)) {
		t.direCible(liv.Cible, fmt.Sprintf("Ressources en route (%d envoi(s)) pour %s niveau %d, arrivée vers %s.",
			liv.Envois, Nom(liv.RechID), liv.Vers, liv.Arrivee.Local().Format("15:04:05")))
		return
	}
	if t.dort() || !t.param.Actif(Section) {
		return
	}
	cibles, err := jeu.Cibles()
	if err != nil {
		t.erreur("cibles", "Recherches : liste des planètes illisible à l'arrivée ("+err.Error()+").")
		t.direCible(liv.Cible, "Liste des planètes illisible à l'arrivée, nouvel essai dans quelques instants.")
		return
	}
	trouvee := false
	for _, c := range cibles {
		if c.ID == liv.Cible.ID && !transport.EstLune(c.Coord) {
			trouvee = true
			break
		}
	}
	if !trouvee {
		t.livraison = nil
		t.syncCoord()
		t.dire("La planète de recherche n'est plus dans votre compte.")
		t.prochaine = now.Add(t.intervalleAlea())
		return
	}
	nAtt, err := jt.Attaques()
	if err != nil {
		t.erreur("attaques", "Recherches : liste des événements illisible ("+err.Error()+").")
		t.direCible(liv.Cible, "Liste des événements illisible : lancement différé.")
		return
	}
	if nAtt > 0 {
		t.direCible(liv.Cible, fmt.Sprintf("%d flotte(s) hostile(s) en route : lancement de %s niveau %d différé.", nAtt, Nom(liv.RechID), liv.Vers))
		return
	}
	e, err := jeu.Etat(liv.Cible)
	if err != nil {
		t.erreur("etat"+liv.Cible.String(), fmt.Sprintf("Recherches : %s illisible à l'arrivée (%v).", liv.Cible, err))
		t.direCible(liv.Cible, "État illisible à l'arrivée, nouvel essai dans quelques instants.")
		return
	}
	t.depenses(liv.Cible, e, max, e.Recherche)
	if e.Recherches[liv.RechID] >= liv.Vers {
		t.livraison = nil
		t.syncCoord()
		t.direCible(liv.Cible, fmt.Sprintf("%s a déjà atteint le niveau %d.", Nom(liv.RechID), e.Recherches[liv.RechID]))
		t.prochaine = now.Add(t.intervalleAlea())
		return
	}
	if e.Recherche != 0 {
		if now.Before(liv.Arrivee.Add(graceFile)) {
			t.direCible(liv.Cible, fmt.Sprintf("Ressources arrivées pour %s niveau %d, recherche en cours (%s) : attente.", Nom(liv.RechID), liv.Vers, Nom(e.Recherche)))
			return
		}
		t.livraison = nil
		t.syncCoord()
		msg := fmt.Sprintf("Recherche toujours en cours (%s) après l'arrivée : %s niveau %d non lancée, les ressources restent sur la planète.", Nom(e.Recherche), Nom(liv.RechID), liv.Vers)
		log.Printf("Recherches : %s — %s", liv.Cible, msg)
		t.direCible(liv.Cible, msg)
		t.prochaine = now.Add(t.intervalleAlea())
		return
	}
	if e.LaboEnHausse {
		if now.Before(liv.Arrivee.Add(graceFile)) {
			t.direCible(liv.Cible, fmt.Sprintf("Ressources arrivées pour %s niveau %d, laboratoire en construction : attente.", Nom(liv.RechID), liv.Vers))
			return
		}
		t.livraison = nil
		t.syncCoord()
		msg := fmt.Sprintf("Laboratoire toujours en construction après l'arrivée : %s niveau %d non lancée, les ressources restent sur la planète.", Nom(liv.RechID), liv.Vers)
		log.Printf("Recherches : %s — %s", liv.Cible, msg)
		t.direCible(liv.Cible, msg)
		t.prochaine = now.Add(t.intervalleAlea())
		return
	}
	if e.Laboratoire == 0 || e.Recherches[liv.RechID] >= max[liv.RechID] || !e.requisOK(liv.RechID) {
		t.livraison = nil
		t.syncCoord()
		msg := fmt.Sprintf("%s niveau %d impossible à l'arrivée (laboratoire, niveau maximum ou prérequis) : les ressources restent sur la planète.", Nom(liv.RechID), liv.Vers)
		log.Printf("Recherches : %s — %s", liv.Cible, msg)
		t.direCible(liv.Cible, msg)
		t.prochaine = now.Add(t.intervalleAlea())
		return
	}
	cout, duree, err := jeu.Cout(liv.Cible, liv.RechID)
	if err != nil {
		t.erreur("cout"+liv.Cible.String(), fmt.Sprintf("Recherches : coût de %s illisible à l'arrivée sur %s (%v).", Nom(liv.RechID), liv.Cible, err))
		t.direCible(liv.Cible, "Coût illisible à l'arrivée, nouvel essai.")
		return
	}
	if m := transport.Manque(transport.Res3(cout), transport.Res3(e.Dispo)); transport.Positif(m) {
		if now.Before(liv.Arrivee.Add(graceArrivee)) {
			t.direCible(liv.Cible, fmt.Sprintf("Ressources pas encore toutes arrivées pour %s niveau %d (manque %s) : nouvel essai.", Nom(liv.RechID), liv.Vers, transport.TexteRes(m)))
			return
		}
		t.livraison = nil
		t.syncCoord()
		msg := fmt.Sprintf("Il manque %s après l'arrivée : %s niveau %d non lancée, les ressources restent sur la planète.", transport.TexteRes(m), Nom(liv.RechID), liv.Vers)
		log.Printf("Recherches : %s — %s", liv.Cible, msg)
		t.direCible(liv.Cible, msg)
		t.prochaine = now.Add(t.intervalleAlea())
		return
	}
	t.livraison = nil
	t.syncCoord()
	if err := jeu.Lancer(liv.Cible, liv.RechID); err != nil {
		t.Suivi.Blocage(0, liv.RechID, "Lancement refusé")
		t.erreur("lancer"+liv.Cible.String(), fmt.Sprintf("Recherches : %s niveau %d refusée sur %s après livraison (%v).", Nom(liv.RechID), liv.Vers, liv.Cible, err))
		t.direCible(liv.Cible, fmt.Sprintf("Le jeu a refusé %s niveau %d après livraison.", Nom(liv.RechID), liv.Vers))
		t.prochaine = now.Add(t.intervalleAlea())
		return
	}
	t.depenses(liv.Cible, e, max, liv.RechID)
	log.Printf("Recherches : %s niveau %d lancée après livraison sur %s (métal %d, cristal %d, deutérium %d).",
		Nom(liv.RechID), liv.Vers, liv.Cible, cout.Metal, cout.Crystal, cout.Deuterium)
	if duree <= 0 {
		duree = attenteMin
	}
	t.direCible(liv.Cible, fmt.Sprintf("Recherche lancée après livraison : %s niveau %d.", Nom(liv.RechID), liv.Vers))
	t.prochaine = now.Add(duree + margeFin + time.Duration(rand.Int63n(int64(10*time.Second))))
}
