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

func (s *Suivi) Depense(cible int64, etat Depense, liste ...Objectif) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.depenses == nil {
		s.depenses = make(map[int64]releveDepense)
	}
	s.depenses[cible] = releveDepense{etat, append([]Objectif(nil), liste...)}
}

// CiblesDepenses écarte les astres exclus ou disparus sans effacer les
// résultats des astres dont le prochain contrôle n'est pas encore dû.
func (s *Suivi) CiblesDepenses(ids []int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	suite := make(map[int64]releveDepense, len(ids))
	for _, id := range ids {
		suite[id] = s.depenses[id]
	}
	s.depenses = suite
}

func (s *Suivi) BilanDepenses() (attente, incomplet bool) {
	attente, incomplet, _ = s.DetailDepenses()
	return
}

func (s *Suivi) DetailDepenses() (attente, incomplet bool, liste []Objectif) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.depenses {
		attente = attente || d.etat == EnAttente || len(d.objectifs) > 0
		incomplet = incomplet || d.etat == Inconnue
		liste = append(liste, d.objectifs...)
	}
	return attente, incomplet || s.depenses == nil || s.enCours, liste
}

func Besoin(oui bool) Depense {
	if oui {
		return EnAttente
	}
	return Aucune
}
