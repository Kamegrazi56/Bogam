package passage

// Chaque astre garde son résultat entre deux contrôles indépendants.
// La clé 0 désigne un bilan pour l'ensemble du compte.
type Depense uint8

const (
	Inconnue Depense = iota
	Aucune
	EnAttente
)

func (s *Suivi) ReinitialiserDepenses() {
	s.mu.Lock()
	s.depenses = nil
	s.mu.Unlock()
}

func (s *Suivi) Depense(cible int64, etat Depense) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.depenses == nil {
		s.depenses = make(map[int64]Depense)
	}
	s.depenses[cible] = etat
}

// CiblesDepenses écarte les astres exclus ou disparus sans effacer les
// résultats des astres dont le prochain contrôle n'est pas encore dû.
func (s *Suivi) CiblesDepenses(ids []int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	suite := make(map[int64]Depense, len(ids))
	for _, id := range ids {
		suite[id] = s.depenses[id]
	}
	s.depenses = suite
}

func (s *Suivi) BilanDepenses() (attente, incomplet bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.depenses {
		attente = attente || d == EnAttente
		incomplet = incomplet || d == Inconnue
	}
	return attente, incomplet || s.depenses == nil || s.enCours
}

func Besoin(oui bool) Depense {
	if oui {
		return EnAttente
	}
	return Aucune
}

// ApresLancement déduit le niveau déjà payé sans modifier les données du jeu.
func ApresLancement[K comparable](niveaux map[K]int64, id K) map[K]int64 {
	var zero K
	if id == zero {
		return niveaux
	}
	copie := make(map[K]int64, len(niveaux)+1)
	for k, v := range niveaux {
		copie[k] = v
	}
	copie[id]++
	return copie
}
