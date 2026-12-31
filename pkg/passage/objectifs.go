package passage

import (
	"fmt"
	"slices"
	"strings"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Objectif est un relevé du dernier passage, indépendant des décisions du bot.
// Acquis inclut les unités en file et celles couvertes par un transfert.
type Objectif struct {
	Astre      ogame.CelestialID `json:"-"`
	ID         ogame.ID          `json:"-"`
	Nom        string            `json:"nom"`
	Source     string            `json:"source"`
	Lune       bool              `json:"lune,omitempty"`
	Niveau     bool              `json:"niveau,omitempty"`
	Acquis     int64             `json:"acquis"`
	File       int64             `json:"file,omitempty"`
	Cible      int64             `json:"cible"`
	Motif      string            `json:"motif,omitempty"`
	Financable bool              `json:"financable,omitempty"`
}

// Un niveau se paie à l'unité. Pour une série, indiquer aussi le manque
// du lot complet lorsque le stock permet un lancement partiel.
func (o *Objectif) Financement(prix, stock ogame.Resources) {
	if prix.Total() <= 0 {
		return
	}
	n := o.Cible - o.Acquis
	if o.Niveau {
		n = 1
	}
	if n <= 0 {
		return
	}
	cout := prix.Mul(n)
	var manque []string
	for _, r := range []struct {
		nom    string
		valeur int64
	}{
		{"métal", cout.Metal - stock.Metal}, {"cristal", cout.Crystal - stock.Crystal}, {"deutérium", cout.Deuterium - stock.Deuterium},
	} {
		if r.valeur > 0 {
			manque = append(manque, fmt.Sprintf("%d %s", r.valeur, r.nom))
		}
	}
	possible := min(n, stock.Div(prix))
	o.Financable = possible > 0
	o.Motif = ""
	if len(manque) > 0 {
		o.Motif = "Manque " + strings.Join(manque, ", ")
		if possible > 0 {
			o.Motif = fmt.Sprintf("%d finançables · ", possible) + o.Motif + " pour le lot complet"
		}
	}
}

// NiveauxRestants ignore les niveaux déjà payés et conserve les autres
// objectifs même si le jeu ne donne le prix que du prochain lancement.
func NiveauxRestants(astre ogame.CelestialID, niveaux, maxima map[ogame.ID]int64, paye ogame.ID, nom func(ogame.ID) string) []Objectif {
	var liste []Objectif
	for id, cible := range maxima {
		acquis := niveaux[id]
		var file int64
		if id == paye {
			acquis++
			file = 1
		}
		if acquis >= cible {
			continue
		}
		o := Objectif{Astre: astre, ID: id, Nom: nom(id), Niveau: true, Acquis: acquis, File: file, Cible: cible}
		if paye != 0 {
			o.Motif = "En attente de la fin du niveau en cours"
		}
		liste = append(liste, o)
	}
	slices.SortFunc(liste, func(a, b Objectif) int { return int(a.ID) - int(b.ID) })
	return liste
}

type releveDepense struct {
	etat      Depense
	objectifs []Objectif
}

func (s *Suivi) Objectifs(cible int64, liste []Objectif) {
	s.Depense(cible, Besoin(len(liste) > 0), liste...)
}

// Prix complète le relevé lorsque la tâche a lu le coût réel du prochain niveau.
func (s *Suivi) Prix(cible int64, id ogame.ID, prix, stock ogame.Resources) {
	s.mu.Lock()
	defer s.mu.Unlock()
	liste := s.depenses[cible].objectifs
	for i := range liste {
		if liste[i].ID == id {
			liste[i].Financement(prix, stock)
		}
	}
}

func (s *Suivi) Blocage(cible int64, id ogame.ID, motif string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	liste := s.depenses[cible].objectifs
	for i := range liste {
		if liste[i].ID == id {
			liste[i].Motif = motif
			liste[i].Financable = false
		}
	}
}
