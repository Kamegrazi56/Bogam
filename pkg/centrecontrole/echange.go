package centrecontrole

import (
	"fmt"
	"log"
	"time"

	"github.com/alaingilbert/ogame/pkg/batiments"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/transport"
)

var _ jeuTransport = JeuOgame{}

type jeuTransport interface {
	Flotte() batiments.JeuTransport
	ChantierLibre(Cible) (bool, error)
}

func (t *Tache) echanges() bool {
	return t.param.Booleen(batiments.Section, batiments.CleEchangeRessources)
}

func cibleFlotte(p transport.Planete) batiments.Cible {
	return batiments.Cible{ID: p.ID, Coord: p.Coord}
}

// Les stocks servent à planifier un passage. Les donneurs retenus sont relus avant envoi.
type tourEchange struct {
	cibles   []Cible
	exclus   map[[3]int64]bool
	donneurs []transport.Donneur
	capacite int64
}

func (tour *tourEchange) stocks(j batiments.JeuTransport, suspendu func() bool) []transport.Donneur {
	if tour.donneurs != nil {
		return tour.donneurs
	}
	tour.donneurs = make([]transport.Donneur, 0, len(tour.cibles))
	tour.capacite = j.CapaciteGT()
	for _, p := range tour.cibles {
		if suspendu() {
			return nil
		}
		if tour.exclus[p.cle()] || transport.EstLune(p.Coord) {
			continue
		}
		planete := transport.Planete{ID: p.ID, Coord: p.Coord}
		r, n, err := j.Stock(cibleFlotte(planete))
		if err == nil {
			tour.donneurs = append(tour.donneurs, transport.Donneur{Planete: planete, Ressources: transport.Res3(r), Cargos: n, CapCargo: tour.capacite})
		}
	}
	return tour.donneurs
}

func (t *Tache) approvisionner(jeu jeuTransport, tour *tourEchange, c Cible, id ogame.ID, niv int64, cout ogame.Resources) (time.Duration, string) {
	if transport.EstLune(c.Coord) {
		return attenteErr, "Échange impossible sur une lune."
	}
	j := jeu.Flotte()
	donneurs := tour.stocks(j, func() bool { return t.dort() || !t.param.Actif(Section) || !t.echanges() })
	if donneurs == nil {
		return attenteMin, "Échanges suspendus."
	}
	if !t.coord.AcquerirEnvoi(transport.SourceCentre) {
		return attenteMin, "Un autre transport est en préparation."
	}
	defer t.coord.LibererEnvoi(transport.SourceCentre)
	if _, ok := t.coord.BatimentReserve(c.ID, ""); ok {
		return attenteMin, "Chantier déjà réservé."
	}
	libre, err := jeu.ChantierLibre(c)
	if err != nil || !libre {
		return attenteOccup, "Chantier occupé ou illisible."
	}

	cible := transport.Planete{ID: c.ID, Coord: c.Coord}
	stock, cargos, err := j.Stock(cibleFlotte(cible))
	if err != nil {
		return attenteErr, "Stock de la destination illisible."
	}
	// Remplacer la cible du relevé initial, même si sa première lecture a échoué.
	liste := make([]transport.Donneur, 0, len(donneurs)+1)
	liste = append(liste, transport.Donneur{Planete: cible, Ressources: transport.Res3(stock), Cargos: cargos, CapCargo: tour.capacite})
	for _, d := range donneurs {
		if d.Planete.ID != c.ID {
			liste = append(liste, d)
		}
	}
	plan := transport.SimulerEnvois(cible, cout, t.coord.AppliquerReservations("", liste), j)
	if !plan.Couvert {
		return t.intervalleAlea(), fmt.Sprintf("Attend les ressources pour %s niveau %d (%s).", Nom(id), niv, plan.Raison)
	}
	if len(plan.Envois) == 0 {
		return attenteMin, "Stock modifié, nouvelle vérification avant construction."
	}
	decision := t.coord.Arbitrer(transport.Candidat{Source: transport.SourceCentre, Planete: cible, Nom: Nom(id), Cout: cout, Payable: true}, liste, j, "")
	if !decision.Autorise {
		return attenteMin, decision.Raison
	}
	verif := transport.VerifierDonneursEtSlots(plan.Envois, func(p transport.Planete) (ogame.Resources, int64, error) { return j.Stock(cibleFlotte(p)) }, j.EmplacementsLibres, t.coord, "")
	if verif.Etat != transport.VerifOK {
		return attenteMin, verif.Message
	}

	var arrivee time.Time
	envoyes := 0
	motif := ""
	for _, vol := range plan.Envois {
		if n, err := j.Attaques(); err != nil || n > 0 {
			motif = "Attaque ou événements illisibles."
			break
		}
		exclus, err := batiments.ParserExclusions(t.param.Texte(Section, CleExclure))
		de := Cible{ID: vol.De.ID, Coord: vol.De.Coord}
		if err != nil || exclus[c.cle()] || exclus[de.cle()] || t.dort() || !t.param.Actif(Section) || !t.echanges() || LireMaxima(t.param.Entier)[id] < niv {
			motif = "Envoi suspendu après vérification des réglages."
			break
		}
		if err := j.Transporter(cibleFlotte(vol.De), cibleFlotte(cible), vol.N, vol.Charge); err != nil {
			motif = fmt.Sprintf("Envoi refusé depuis %s (%v).", de, err)
			break
		}
		envoyes++
		fin := t.local().Add(vol.Duree + 30*time.Second)
		if fin.After(arrivee) {
			arrivee = fin
		}
		log.Printf("Centre de contrôle : %d grands transporteurs de %s vers %s pour %s niveau %d (%s).", vol.N, de, c, Nom(id), niv, transport.TexteRes(vol.Charge))
		for i := range donneurs {
			d := &donneurs[i]
			if d.Planete.ID == vol.De.ID {
				depense := vol.Charge
				depense.Deuterium += vol.Carburant
				d.Ressources = transport.Deduit(d.Ressources, depense)
				d.Cargos -= vol.N
			}
		}
	}
	if envoyes == 0 {
		return attenteErr, motif
	}
	// Même un départ partiel doit rester suivi pour éviter un deuxième financement.
	t.Suivi.Blocage(int64(c.ID), id, "Livraison en route")
	t.livraisons[c.ID] = livraison{id: id, niveau: niv, arrivee: arrivee, interplanetaire: true}
	t.coord.Reserver(transport.Reservation{ID: resID(c.ID), Source: transport.SourceCentre, CibleID: c.ID, OccupeBatiment: true, Ressources: map[ogame.CelestialID]ogame.Resources{c.ID: transport.Res3(cout)}})
	msg := fmt.Sprintf("Ressources en route pour %s niveau %d (%d/%d envois), contrôle à %s.", Nom(id), niv, envoyes, len(plan.Envois), arrivee.Format("15:04:05"))
	if motif != "" {
		msg += " " + motif
	}
	return arrivee.Sub(t.local()), msg
}
