// Package reglage : onglet « Réglage » de Bogam. Il garde les réglages du robot, une section
// par tâche (sommeil, bâtiments, expéditions…), chacune avec un interrupteur « Actif »
// désactivé par défaut. Les valeurs sont enregistrées dans le dossier de données
// (reglage.json), donc conservées après un redémarrage.
//
// Ajouter une tâche ou un champ = ajouter une entrée dans Catalogue (catalogue.go).
// Ce paquet ne fait rien dans le jeu : il ne fait que garder et servir les réglages.
package reglage

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/alaingilbert/ogame/pkg/semaine"
	"github.com/labstack/echo/v4"
)

// Type d'un champ de réglage.
type Type string

const (
	Booleen Type = "booleen"
	Entier  Type = "entier"
	Texte   Type = "texte"
	Heure   Type = "heure" // « HH:MM » (00:00 à 23:59)
)

var reHeure = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// CleActif est le champ présent dans toutes les sections : il allume la tâche.
const CleActif = "actif"

// Champ décrit un réglage d'une section.
type Champ struct {
	Cle     string `json:"cle"`
	Libelle string `json:"libelle"`
	Aide    string `json:"aide,omitempty"`
	Type    Type   `json:"type"`
	Defaut  any    `json:"defaut"`
	Min     *int   `json:"min,omitempty"` // entier : valeur minimale
	Max     *int   `json:"max,omitempty"` // entier : valeur maximale
	Choix   []int  `json:"choix,omitempty"`
	LongMax int    `json:"longMax,omitempty"` // texte : longueur maximale (500 par défaut)
	// Position : le champ texte attend une position de planète (ou de lune). La page propose alors
	// de choisir dans le résultat du scan des planètes (voir pkg/scanplanetes) ; la saisie à la main
	// reste possible. Vide = champ ordinaire.
	Position string `json:"position,omitempty"`
	// CaseLune : avec PosCelesteCase, clé du champ « oui/non » de la même section qui dit si la cible est une lune.
	CaseLune string `json:"caseLune,omitempty"`
	// Duree : unité de stockage d'un champ entier de durée/rythme (« s », « min » ou « h »).
	// La page affiche des cases séparées par unité de temps avec texte d'unité non modifiable ;
	// la valeur enregistrée reste un entier dans cette unité.
	Duree string `json:"duree,omitempty"`
}

// Valeurs possibles de Champ.Duree (unité de stockage de la valeur entière).
const (
	DureeSecondes = "s"
	DureeMinutes  = "min"
	DureeHeures   = "h"
)

// Valeurs possibles de Champ.Position (le format du texte est celui lu par la tâche).
const (
	PosPlanete        = "planete"         // une planète : « 3:333:15 »
	PosCelesteSuffixe = "celeste_suffixe" // une planète « 3:190:15 » ou une lune « 3:190:15 lune »
	PosCelesteCase    = "celeste_case"    // « 3:190:15 » ; une lune coche en plus la case CaseLune
	PosListePlanetes  = "liste_planetes"  // planètes séparées par des virgules : « 3:333:15, 2:100:4 »
	PosListeCelestes  = "liste_celestes"  // planètes ou lunes séparées par « ; » : « 5:63:8 ; 5:64:8 lune »
	// PosGrilleVaisseaux : planètes choisies et, pour chacune, le nombre de vaisseaux par type.
	// Le texte est du JSON {"2:98:15": {"203": "1000"}} ; la page l'affiche comme une grille (les
	// types de vaisseaux sont ceux des champs « garder_<id> » ou « cible_<id> » de la même section).
	PosGrilleVaisseaux = "grille_vaisseaux"
	// PosSemaine : planning d'une semaine (plages d'heures de chaque jour). Le texte est du JSON
	// (voir pkg/semaine) ; la page l'affiche comme une grille à « peindre ».
	PosSemaine = "grille_semaine"
	// PosCasesDeparts : départs à cocher. La page affiche une ligne par planète du scan, avec les cases
	// « Planète » et « Lune » ; le texte enregistré est celui de PosListeCelestes (« 5:63:8 ; 5:64:8 lune »).
	PosCasesDeparts = "cases_departs"
	// PosCasesPlanetes affiche uniquement les planètes de départ.
	PosCasesPlanetes = "cases_planetes"
	// PosCasesLunes : lunes à cocher (banque). La page affiche une ligne par lune du scan, avec une case ;
	// le texte enregistré est celui de PosListeCelestes, avec seulement des lunes (« 3:190:15 lune ; 3:281:14 lune »).
	PosCasesLunes = "cases_lunes"
)

// Section décrit une tâche du robot et ses réglages.
type Section struct {
	Cle         string  `json:"cle"`
	Titre       string  `json:"titre"`
	Description string  `json:"description"`
	Disponible  bool    `json:"disponible"` // false : le robot n'exécute pas encore cette tâche
	Champs      []Champ `json:"champs"`     // sans « actif », ajouté automatiquement
	// Verifier (facultatif) contrôle ensemble les valeurs de la section après chaque enregistrement
	// (par exemple « le minimum ne dépasse pas le maximum »). Son message doit citer le champ fautif
	// entre « » pour que la page le montre. Absent du JSON envoyé à la page.
	Verifier func(v map[string]any) error `json:"-"`
}

// Valeurs : section -> champ -> valeur (bool, int ou string).
type Valeurs map[string]map[string]any

// Reglages garde les valeurs et les enregistre.
type Reglages struct {
	passages  map[string]chan struct{}
	mu        sync.RWMutex
	catalogue []Section
	vals      Valeurs
	path      string
}

// New crée les réglages avec le catalogue du projet. dataDir est le dossier de données.
func New(dataDir string) *Reglages { return NewAvec(dataDir, Catalogue()) }

// NewAvec : comme New, avec un catalogue donné (utile pour les tests).
func NewAvec(dataDir string, catalogue []Section) *Reglages {
	r := &Reglages{catalogue: avecActif(catalogue), path: filepath.Join(dataDir, "reglage.json")}
	r.vals = r.defauts()
	return r
}

func avecActif(cat []Section) []Section {
	out := make([]Section, len(cat))
	for i, s := range cat {
		if s.Cle == "slots" {
			out[i] = s
			continue
		}
		s.Champs = append([]Champ{{
			Cle: CleActif, Libelle: "Actif", Type: Booleen, Defaut: false,
			Aide: "Interrupteur de la tâche (désactivé par défaut).",
		}}, s.Champs...)
		out[i] = s
	}
	return out
}

func (r *Reglages) defauts() Valeurs {
	v := Valeurs{}
	for _, s := range r.catalogue {
		v[s.Cle] = map[string]any{}
		for _, c := range s.Champs {
			v[s.Cle][c.Cle] = c.Defaut
		}
	}
	return v
}

func (r *Reglages) section(cle string) *Section {
	for i := range r.catalogue {
		if r.catalogue[i].Cle == cle {
			return &r.catalogue[i]
		}
	}
	return nil
}

func (s *Section) champ(cle string) *Champ {
	for i := range s.Champs {
		if s.Champs[i].Cle == cle {
			return &s.Champs[i]
		}
	}
	return nil
}

// convertir vérifie la valeur d'un champ et la renvoie au bon type.
func (c *Champ) convertir(v any) (any, error) {
	switch c.Type {
	case Booleen:
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("« %s » : oui ou non attendu", c.Libelle)
		}
		return b, nil
	case Entier:
		f, ok := v.(float64) // nombre venu du JSON
		if !ok {
			if i, ok2 := v.(int); ok2 {
				f, ok = float64(i), true
			}
		}
		if !ok || f != float64(int(f)) {
			return nil, fmt.Errorf("« %s » : nombre entier attendu", c.Libelle)
		}
		n := int(f)
		if len(c.Choix) > 0 && !slices.Contains(c.Choix, n) {
			return nil, fmt.Errorf("« %s » : choix possibles %v", c.Libelle, c.Choix)
		}
		if c.Min != nil && n < *c.Min {
			if c.Duree != "" {
				return nil, fmt.Errorf("« %s » : au moins %s", c.Libelle, formaterDuree(*c.Min, c.Duree))
			}
			return nil, fmt.Errorf("« %s » : au moins %d", c.Libelle, *c.Min)
		}
		if c.Max != nil && n > *c.Max {
			if c.Duree != "" {
				return nil, fmt.Errorf("« %s » : au plus %s", c.Libelle, formaterDuree(*c.Max, c.Duree))
			}
			return nil, fmt.Errorf("« %s » : au plus %d", c.Libelle, *c.Max)
		}
		return n, nil
	case Texte:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("« %s » : texte attendu", c.Libelle)
		}
		max := c.LongMax
		if max == 0 {
			max = 500
		}
		if len([]rune(s)) > max {
			return nil, fmt.Errorf("« %s » : %d caractères au plus", c.Libelle, max)
		}
		if c.Position == PosSemaine {
			if _, err := semaine.Lire(s); err != nil {
				return nil, fmt.Errorf("« %s » : %w", c.Libelle, err)
			}
		}
		return s, nil
	case Heure:
		s, ok := v.(string)
		if !ok || !reHeure.MatchString(s) {
			return nil, fmt.Errorf("« %s » : heure attendue au format HH:MM (par exemple 23:15)", c.Libelle)
		}
		return s, nil
	}
	return nil, fmt.Errorf("« %s » : type inconnu", c.Libelle)
}

// formaterDuree écrit une durée entière (stockée en s, min ou h) de manière lisible (« 24 h », « 1 h 30 min », « 7 j »…).
func formaterDuree(n int, unite string) string {
	if n <= 0 {
		return fmt.Sprintf("%d %s", n, unite)
	}
	var parts []string
	switch unite {
	case DureeSecondes:
		h, m, s := n/3600, (n%3600)/60, n%60
		if h > 0 {
			parts = append(parts, fmt.Sprintf("%d h", h))
		}
		if m > 0 {
			parts = append(parts, fmt.Sprintf("%d min", m))
		}
		if s > 0 {
			parts = append(parts, fmt.Sprintf("%d s", s))
		}
	case DureeMinutes:
		if n > 1440 {
			j, h, m := n/1440, (n%1440)/60, n%60
			if j > 0 {
				parts = append(parts, fmt.Sprintf("%d j", j))
			}
			if h > 0 {
				parts = append(parts, fmt.Sprintf("%d h", h))
			}
			if m > 0 {
				parts = append(parts, fmt.Sprintf("%d min", m))
			}
		} else {
			h, m := n/60, n%60
			if h > 0 {
				parts = append(parts, fmt.Sprintf("%d h", h))
			}
			if m > 0 {
				parts = append(parts, fmt.Sprintf("%d min", m))
			}
		}
	default:
		parts = append(parts, fmt.Sprintf("%d h", n))
	}
	return strings.Join(parts, " ")
}

// fusionner applique les valeurs reçues sur une copie des valeurs actuelles.
// Tout ou rien : à la première erreur, rien n'est changé.
func (r *Reglages) fusionner(base, in Valeurs) (Valeurs, error) {
	out := Valeurs{}
	for k, m := range base {
		out[k] = map[string]any{}
		for kk, vv := range m {
			out[k][kk] = vv
		}
	}
	cles := make([]string, 0, len(in))
	for k := range in {
		cles = append(cles, k)
	}
	sort.Strings(cles)
	for _, sk := range cles {
		s := r.section(sk)
		if s == nil {
			return nil, fmt.Errorf("section inconnue : %q", sk)
		}
		for ck, v := range in[sk] {
			c := s.champ(ck)
			if c == nil {
				return nil, fmt.Errorf("réglage inconnu : %s / %q", s.Titre, ck)
			}
			cv, err := c.convertir(v)
			if err != nil {
				return nil, fmt.Errorf("%s : %w", s.Titre, err)
			}
			out[sk][ck] = cv
		}
		if s.Verifier != nil {
			if err := s.Verifier(out[sk]); err != nil {
				return nil, fmt.Errorf("%s : %w", s.Titre, err)
			}
		}
	}
	if err := verifierPlanningExpeditions(out); err != nil {
		return nil, err
	}
	return out, nil
}

// Charger lit reglage.json. Renvoie false s'il n'existe pas encore (les valeurs par défaut restent).
// Les sections ou champs qui n'existent plus sont ignorés, les valeurs invalides retombent
// sur le défaut : un fichier abîmé ne doit pas empêcher le démarrage.
func (r *Reglages) Charger() (bool, error) {
	b, err := os.ReadFile(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var brut Valeurs
	if err := json.Unmarshal(b, &brut); err != nil {
		return false, fmt.Errorf("reglage.json illisible : %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.defauts()
	// Une ancienne liste de noms ne vaut pas autorisation de toute la catégorie.
	if o := brut["orion"]; o != nil && v["orion"] != nil {
		if _, explicit := o["livraisons_jce"]; explicit {
			v["orion"]["livraisons_jce"] = false // en cas de valeur invalide
		} else if noms, ancien := o["missions"]; ancien {
			v["orion"]["livraisons_jce"] = noms == "*"
		}
	}
	for sk, m := range brut {
		s := r.section(sk)
		if s == nil {
			continue
		}
		for ck, x := range m {
			if c := s.champ(ck); c != nil {
				if cv, err := c.convertir(x); err == nil {
					v[sk][ck] = cv
				}
			}
		}
	}
	r.vals = v
	return true, nil
}

func (r *Reglages) ecrire(v Valeurs) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(r.path), 0o700); err != nil {
		return err
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}

// Enregistrer applique et enregistre les valeurs reçues (seulement celles qui sont données).
func (r *Reglages) Enregistrer(in Valeurs) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.enregistrerSousVerrou(in)
}

// ArreterBanque consomme uniquement la consigne observée, en une seule écriture.
func (r *Reglages) ArreterBanque(date string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b := r.vals["banque"]
	if date == "" || b[CleActif] != true || b["arret_quai"] != date {
		return false, nil
	}
	err := r.enregistrerSousVerrou(Valeurs{"banque": {CleActif: false, "arret_quai": ""}})
	return err == nil, err
}

func (r *Reglages) enregistrerSousVerrou(in Valeurs) error {
	v, err := r.fusionner(r.vals, in)
	if err != nil {
		return err
	}
	if err := r.ecrire(v); err != nil {
		return errors.New("enregistrement impossible dans le dossier de données")
	}
	r.vals = v
	return nil
}

// Valeurs renvoie une copie des valeurs actuelles.
func (r *Reglages) Valeurs() Valeurs {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := Valeurs{}
	for k, m := range r.vals {
		out[k] = map[string]any{}
		for kk, vv := range m {
			out[k][kk] = vv
		}
	}
	return out
}

// Actif dit si la tâche est allumée (faux si la section n'existe pas).
func (r *Reglages) Actif(section string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	b, _ := r.vals[section][CleActif].(bool)
	return b
}

// Entier, Texte, Booleen : lecture (Texte sert aussi pour les heures) d'un réglage (valeur par défaut du catalogue si inconnu).
func (r *Reglages) Entier(section, cle string) int   { n, _ := r.val(section, cle).(int); return n }
func (r *Reglages) Texte(section, cle string) string { s, _ := r.val(section, cle).(string); return s }
func (r *Reglages) Booleen(section, cle string) bool { b, _ := r.val(section, cle).(bool); return b }

func (r *Reglages) val(section, cle string) any {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.vals[section][cle]
}

type reponse struct {
	Sections []Section `json:"sections"`
	Valeurs  Valeurs   `json:"valeurs"`
}

// Routes ajoute les routes de l'onglet.
func (r *Reglages) Routes(e *echo.Echo) {
	e.GET("/reglage", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.HTMLBlob(http.StatusOK, pageHTML)
	})
	e.GET("/reglage/api", func(c echo.Context) error {
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.JSON(http.StatusOK, reponse{Sections: r.catalogue, Valeurs: r.Valeurs()})
	})
	e.POST("/reglage/api", func(c echo.Context) error {
		if c.Request().Header.Get("X-Bogam") != "1" {
			return c.JSON(http.StatusForbidden, map[string]string{"error": "Action refusée."})
		}
		var in struct {
			Valeurs Valeurs `json:"valeurs"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(c.Response(), c.Request().Body, 64<<10))
		if err := dec.Decode(&in); err != nil || in.Valeurs == nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "Données illisibles."})
		}
		if err := r.Enregistrer(in.Valeurs); err != nil {
			msg := err.Error()
			code := http.StatusBadRequest
			if strings.HasPrefix(msg, "enregistrement impossible") {
				code = http.StatusInternalServerError
			}
			return c.JSON(code, map[string]string{"error": msg})
		}
		return c.JSON(http.StatusOK, reponse{Sections: r.catalogue, Valeurs: r.Valeurs()})
	})
}
