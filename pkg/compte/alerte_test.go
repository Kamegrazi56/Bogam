package compte

import (
	"context"
	"testing"

	"github.com/alaingilbert/ogame/pkg/gameforge"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

func TestAlerteConnexionDemarrage(t *testing.T) {
	echec := true
	m, _, _ := serveur(t, func(context.Context, Config) (*wrapper.OGame, error) {
		if echec {
			return nil, gameforge.ErrLoginLink
		}
		return &wrapper.OGame{}, nil
	})
	m.UtiliserSansEnregistrer(Config{Universe: "Galileo"})
	attendre(t, m, EtatErreur)
	alertes := 0
	m.SurPanne(func() { alertes++ })
	if alertes != 1 || m.Connecte() {
		t.Fatal("échec antérieur au démarrage de Discord non signalé")
	}
	m.Connecter()
	attendre(t, m, EtatErreur)
	if alertes != 1 {
		t.Fatal("alerte en double")
	}
	echec = false
	m.Connecter()
	attendre(t, m, EtatConnecte)
	echec = true
	m.Connecter()
	attendre(t, m, EtatErreur)
	if alertes != 2 {
		t.Fatalf("nouvelle panne, total de %d alertes", alertes)
	}
}

func TestAlerteConnexionEnJeu(t *testing.T) {
	ctx, annuler := context.WithCancel(context.Background())
	defer annuler()
	m := New(ctx, t.TempDir(), nil)
	alertes := 0
	m.SurPanne(func() { alertes++ })
	reconnecter := m.surveillerReconnexion(m.gen)
	echec := func() (bool, bool, error) { return false, false, gameforge.ErrLoginLink }
	succes := func() (bool, bool, error) { return true, true, nil }
	for i := 0; i < 3; i++ {
		if err := reconnecter(echec); err != gameforge.ErrLoginLink || alertes != 1 {
			t.Fatalf("erreur %v, %d alertes", err, alertes)
		}
	}
	if err := reconnecter(succes); err != nil || alertes != 1 {
		t.Fatal("la reprise doit être silencieuse")
	}
	_ = reconnecter(echec)
	_ = reconnecter(succes)
	m.gen++
	_ = reconnecter(echec)
	annuler()
	_ = m.surveillerReconnexion(m.gen)(echec)
	if alertes != 2 {
		t.Fatalf("deux incidents attendus, reçu %d alertes", alertes)
	}
}
