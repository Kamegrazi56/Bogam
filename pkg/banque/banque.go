// Package banque : tâche « Banque » de Bogam.
//
// La « banque » est la flotte du joueur qui vole de lune en lune en mission Stationner. Tant qu'elle
// est en vol d'une lune à une autre, un autre joueur ne peut pas la trouver. Quand elle arrive sur une
// lune et s'y pose (« à quai »), elle redevient visible : la tâche la renvoie aussitôt vers une AUTRE
// lune choisie, toujours en mission Stationner, avec toutes les ressources qui se trouvent sur la
// lune (celles que les cargos viennent d'y rapatrier).
//
// Ce qui a été observé dans le jeu (voir la mémoire du projet) : la banque se voit dans les
// mouvements de flotte, mission « Stationner » (4), départ « Lune [G:S:P] », arrivée « Lune
// [G:S:P] ». La page Flotte d'une lune marche comme celle d'une planète.
//
// À chaque passage :
//  1. la tâche lit les flottes en vol ; une flotte « Stationner » (aller) de lune à lune vers une
//     des lunes choisies est une banque en vol ;
//  2. tant qu'une banque est en vol, elle attend son arrivée (plus quelques secondes) sans regarder
//     les lunes ;
//  3. sinon, elle regarde les lunes choisies : si des vaisseaux d'un type coché y sont posés, elle les
//     envoie tous, avec les ressources de la lune, en Stationner vers une autre lune choisie (jamais
//     une planète, jamais la lune où ils sont ; si possible pas celle d'où ils viennent).
//
// Elle est éteinte tant que l'interrupteur « Actif » n'est pas allumé, et ne fait rien tant qu'il n'y
// a pas au moins deux lunes et un type de vaisseau cochés.
//
// Ce que cette version ne fait PAS :
//   - elle ne choisit jamais les vaisseaux à la place du joueur : seuls les types cochés partent ;
//   - elle n'attend pas les cargos : ce qui n'est pas arrivé sur la lune avant elle ne part qu'avec la
//     banque suivante (les rapatriements sont calés sur son arrivée par la tâche Cargos) ;
//   - aucun envoi réel n'a été essayé pendant le développement (voir les tests, qui utilisent un jeu
//     simulé) : le premier vrai envoi est à surveiller.
package banque

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"github.com/alaingilbert/ogame/pkg/expeditions"
	"github.com/alaingilbert/ogame/pkg/ogame"
)

// Section et clés des réglages (voir pkg/reglage/catalogue.go : un test vérifie qu'elles concordent).
const (
	Section        = "banque"
	CleLunes       = "lunes"
	CleVitesseMin  = "vitesse_min"
	CleVitesseMax  = "vitesse_max"
	CleControleMin = "controle_min"
	CleControleMax = "controle_max"
	CleSommeil     = "agir_sommeil"

	prefixeVaisseau = "vaisseau_"
)

// Mission de la banque : « Stationner » (observé : data-mission-type="4").
const Mission = ogame.Park

// MinLunes : la banque a besoin d'au moins deux lunes pour voler d'une lune à une autre.
const MinLunes = 2

// CleVaisseau donne la clé de la case à cocher d'un type de vaisseau (« vaisseau_203 »).
func CleVaisseau(id ogame.ID) string { return prefixeVaisseau + strconv.FormatInt(int64(id), 10) }

// Cles liste toutes les clés de la section (hors « actif »).
func Cles() []string {
	out := []string{CleLunes}
	for _, v := range expeditions.Vaisseaux {
		out = append(out, CleVaisseau(v.ID))
	}
	return append(out, CleVitesseMin, CleVitesseMax, CleControleMin, CleControleMax, CleSommeil)
}

const messageLunes = "attendu : des lunes G:S:P lune séparées par « ; » (par exemple 3:190:15 lune ; 3:281:14 lune)"

// ParserLunes lit la liste des lunes du trajet. Un texte vide donne une liste vide sans erreur. Une
// planète est refusée : la banque ne vole jamais vers une planète (on pourrait la voir avec une
// phalange).
func ParserLunes(s string) ([]ogame.Coordinate, error) {
	liste, err := expeditions.ParserOrigines(s)
	if err != nil {
		return nil, fmt.Errorf("lune invalide (%s) : %w", messageLunes, err)
	}
	for _, c := range liste {
		if c.Type != ogame.MoonType {
			return nil, fmt.Errorf("[%d:%d:%d] est une planète : la banque ne vole qu'entre des lunes (%s)", c.Galaxy, c.System, c.Position, messageLunes)
		}
	}
	return liste, nil
}

// Types lit les types de vaisseaux cochés (clé « vaisseau_<id> » à vrai).
func Types(coche func(cle string) bool) []ogame.ID {
	var out []ogame.ID
	for _, v := range expeditions.Vaisseaux {
		if coche(CleVaisseau(v.ID)) {
			out = append(out, v.ID)
		}
	}
	return out
}

// Flotte garde, parmi les vaisseaux présents, tous ceux des types cochés.
func Flotte(presents ogame.ShipsInfos, types []ogame.ID) ogame.ShipsInfos {
	var f ogame.ShipsInfos
	for _, id := range types {
		if n := presents.ByID(id); n > 0 {
			f.Set(id, n)
		}
	}
	return f
}

// NombreVaisseaux : total des vaisseaux d'une flotte.
func NombreVaisseaux(f ogame.ShipsInfos) int64 { return expeditions.Total(f) }

// MemeLune dit si deux coordonnées désignent la même lune.
func MemeLune(a, b ogame.Coordinate) bool {
	return a.Galaxy == b.Galaxy && a.System == b.System && a.Position == b.Position
}

// DansListe dit si une lune est dans la liste.
func DansListe(liste []ogame.Coordinate, c ogame.Coordinate) bool {
	for _, x := range liste {
		if MemeLune(x, c) {
			return true
		}
	}
	return false
}

// ChoisirDestination tire une AUTRE lune de la liste : jamais `ici` (la lune où la flotte est posée)
// et, s'il y a le choix, pas `venue` (la lune d'où elle vient). ok=false s'il n'y a pas d'autre lune.
// tirer(n) renvoie un entier de 0 à n-1.
func ChoisirDestination(lunes []ogame.Coordinate, ici ogame.Coordinate, venue *ogame.Coordinate, tirer func(int) int) (ogame.Coordinate, bool) {
	var autres, sansRetour []ogame.Coordinate
	for _, c := range lunes {
		if MemeLune(c, ici) {
			continue
		}
		autres = append(autres, c)
		if venue == nil || !MemeLune(c, *venue) {
			sansRetour = append(sansRetour, c)
		}
	}
	choix := sansRetour
	if len(choix) == 0 {
		choix = autres
	}
	if len(choix) == 0 {
		return ogame.Coordinate{}, false
	}
	return choix[tirer(len(choix))], true
}

// ChoisirVitesse tire un pas de vitesse entre deux pourcentages (10 à 100, par pas de 10).
func ChoisirVitesse(minPct, maxPct int, tirer func(int) int) ogame.Speed {
	lo, hi := minPct/10, maxPct/10
	if lo < 1 {
		lo = 1
	}
	if hi > 10 {
		hi = 10
	}
	if hi < lo {
		hi = lo
	}
	return ogame.Speed(lo + tirer(hi-lo+1))
}

// Charge calcule les ressources que la banque emporte : tout ce que la lune a, dans la limite de la
// place restante. Le carburant du vol est pris sur le deutérium de la lune ET occupe de la place
// dans la soute (même règle que la tâche Cargos). ok=false et la raison si le vol est impossible.
func Charge(res ogame.Resources, capacite, carburant int64) (ogame.Resources, bool, string) {
	if res.Deuterium < carburant {
		return ogame.Resources{}, false, fmt.Sprintf("pas assez de deutérium pour le vol (%d nécessaire, %d disponible)", carburant, res.Deuterium)
	}
	envoi := ogame.Resources{Metal: res.Metal, Crystal: res.Crystal, Deuterium: res.Deuterium - carburant}
	place := capacite - carburant
	if place <= 0 {
		return ogame.Resources{}, true, "" // pas de place : la flotte part seule, sans ressources
	}
	total := envoi.Metal + envoi.Crystal + envoi.Deuterium
	if total > place {
		envoi = ogame.Resources{ // trop pour la soute : chaque ressource est réduite dans la même proportion
			Metal:     envoi.Metal * place / total,
			Crystal:   envoi.Crystal * place / total,
			Deuterium: envoi.Deuterium * place / total,
		}
	}
	return envoi, true, ""
}

// Attente donne le délai avant le prochain passage : entre min et max secondes (tiré au hasard).
func Attente(minS, maxS int, tirer func(int) int) time.Duration {
	if minS < 1 {
		minS = 1
	}
	if maxS < minS {
		maxS = minS
	}
	return time.Duration(minS+tirer(maxS-minS+1)) * time.Second
}

func hasard(n int) int { return rand.Intn(n) }

func texteLune(c ogame.Coordinate) string {
	return strings.TrimSpace(fmt.Sprintf("Lune [%d:%d:%d]", c.Galaxy, c.System, c.Position))
}
