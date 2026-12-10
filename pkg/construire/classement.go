package construire

// Classement par amélioration et enregistrement du dernier calcul (GRAZI-221) : le but du joueur est
// d'avoir les mêmes niveaux sur toutes ses planètes, donc une seule ligne par amélioration, pour le plus
// bas niveau qu'on peut encore monter. C'est aussi ce que fait « Construire » : monter d'un niveau les
// planètes sous le niveau visé.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"

	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Groupe est une amélioration du classement, toutes planètes confondues. Coûts et gains sont des totaux
// pour les planètes comptées dans Concernees.
type Groupe struct {
	Type          string   `json:"type"`
	ID            ogame.ID `json:"id"`
	Nom           string   `json:"nom"`
	Niveau        int64    `json:"niveau"` // niveau actuel des planètes concernées ; visé : Niveau+1
	Concernees    int      `json:"concernees"`
	Planetes      []string `json:"planetes"`     // noms des planètes concernées
	Construction  int      `json:"construction"` // planètes où cette amélioration est déjà en construction
	Devant        int      `json:"devant"`       // planètes déjà au-dessus de ce niveau
	CoutM         int64    `json:"coutM"`
	CoutC         int64    `json:"coutC"`
	CoutD         int64    `json:"coutD"`
	CoutEq        float64  `json:"coutEq"`
	GainJourM     float64  `json:"gainJourM"`
	GainJourC     float64  `json:"gainJourC"`
	GainJourD     float64  `json:"gainJourD"`
	GainJourEq    float64  `json:"gainJourEq"`
	GainExpeEq    float64  `json:"gainExpeJourEq,omitempty"`
	Amortissement float64  `json:"amortissement"` // coût total / gain total, en jours
	Note          string   `json:"note,omitempty"`
	// Lancable : au moins une planète peut être montée (sinon tout est déjà en construction).
	Lancable bool `json:"lancable"`
}

// Grouper réunit les lignes par planète en une ligne par amélioration.
func Grouper(lignes []Ligne) []Groupe {
	type cle struct {
		typ string
		id  ogame.ID
	}
	par := map[cle][]Ligne{}
	var ordre []cle
	for _, l := range lignes {
		k := cle{l.Type, l.ID}
		if _, ok := par[k]; !ok {
			ordre = append(ordre, k)
		}
		par[k] = append(par[k], l)
	}
	out := make([]Groupe, 0, len(ordre))
	for _, k := range ordre {
		toutes := par[k]
		g := Groupe{Type: k.typ, ID: k.id, Planetes: []string{}}
		var libres []Ligne
		for _, l := range toutes {
			if l.EnConstruction {
				g.Construction++
			} else {
				libres = append(libres, l)
			}
		}
		g.Lancable = len(libres) > 0
		if !g.Lancable {
			libres = toutes
		}
		g.Niveau = libres[0].Niveau
		for _, l := range libres {
			if l.Niveau < g.Niveau {
				g.Niveau = l.Niveau
			}
		}
		for _, l := range libres {
			if l.Niveau > g.Niveau {
				g.Devant++
				continue
			}
			g.Nom, g.Note = l.Nom, l.Note
			g.Concernees++
			g.Planetes = append(g.Planetes, nomPlaneteLigne(l))
			g.CoutM += l.CoutM
			g.CoutC += l.CoutC
			g.CoutD += l.CoutD
			g.CoutEq += l.CoutEq
			g.GainJourM += l.GainJourM
			g.GainJourC += l.GainJourC
			g.GainJourD += l.GainJourD
			g.GainJourEq += l.GainJourEq
			g.GainExpeEq += l.GainExpeEq
		}
		g.Amortissement = g.CoutEq / g.GainJourEq // lignes classées : gain toujours > 0
		sort.Strings(g.Planetes)
		out = append(out, g)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Amortissement < out[j].Amortissement })
	return out
}

func nomPlaneteLigne(l Ligne) string {
	if l.Coord == "" || l.Coord == l.PlaneteNom {
		return l.PlaneteNom
	}
	return l.PlaneteNom + " " + l.Coord
}

func (c *Construire) cheminClassement() string {
	return filepath.Join(filepath.Dir(c.path), "construire-classement.json")
}

// garderClassement enregistre le dernier classement, pour le retrouver après un redémarrage.
func (c *Construire) garderClassement(r *Resultat) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tmp := c.cheminClassement() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, c.cheminClassement())
}

// ChargerClassement relit le dernier classement enregistré. Un fichier absent n'est pas une erreur.
func (c *Construire) ChargerClassement() error {
	b, err := os.ReadFile(c.cheminClassement())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var r Resultat
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	if r.Date.IsZero() || len(r.Groupes) == 0 {
		return errors.New("classement enregistré vide ou incomplet")
	}
	c.mu.Lock()
	c.resultat = &r
	c.mu.Unlock()
	return nil
}
