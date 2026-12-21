package discord

import (
	"errors"
	"strings"
	"testing"
	"time"
)

type robotTest struct {
	pause   bool
	duree   time.Duration
	err     error
	appels  int
	etatTxt string
}

func (r *robotTest) Etat() string { return r.etatTxt }
func (r *robotTest) MettreEnPause(p bool, d time.Duration) (bool, error) {
	r.appels++
	if r.pause == p && d == 0 && r.duree == 0 {
		return false, r.err
	}
	r.pause, r.duree = p, d
	return true, r.err
}

var cfgTest = Config{Token: "jeton-secret", SalonID: "salon1", ProprietaireID: "moi"}

func TestRepondreRefuseLesAutres(t *testing.T) {
	r := &robotTest{etatTxt: "ETAT"}
	for _, c := range []struct{ membre, salon string }{
		{"autre", "salon1"}, // mauvais membre
		{"", "salon1"},      // membre inconnu
		{"moi", "ailleurs"}, // mauvais salon
	} {
		for _, cmd := range []string{CmdEtat, CmdPause, CmdReprise} {
			txt, prive := Repondre(cfgTest, r, c.membre, c.salon, cmd, nil)
			if !prive || txt == "ETAT" {
				t.Fatalf("%+v /%s : refus attendu (privé), reçu %q prive=%v", c, cmd, txt, prive)
			}
		}
	}
	if r.appels != 0 || r.pause {
		t.Fatalf("un refus ne doit rien changer (appels=%d pause=%v)", r.appels, r.pause)
	}
}

func TestRepondreProprietaireDansLeSalon(t *testing.T) {
	r := &robotTest{etatTxt: "ETAT"}
	if txt, prive := Repondre(cfgTest, r, "moi", "salon1", CmdEtat, nil); txt != "ETAT" || prive {
		t.Fatalf("/etat = %q %v", txt, prive)
	}
	if txt, _ := Repondre(cfgTest, r, "moi", "salon1", CmdPause, nil); !r.pause || !strings.Contains(txt, "en pause") {
		t.Fatalf("/pause : pause=%v %q", r.pause, txt)
	}
	if txt, _ := Repondre(cfgTest, r, "moi", "salon1", CmdPause, nil); !strings.Contains(txt, "déjà") {
		t.Fatalf("/pause répétée : %q", txt)
	}
	if txt, _ := Repondre(cfgTest, r, "moi", "salon1", CmdReprise, nil); r.pause || !strings.Contains(txt, "relancé") {
		t.Fatalf("/reprise : pause=%v %q", r.pause, txt)
	}
	if txt, _ := Repondre(cfgTest, r, "moi", "salon1", CmdReprise, nil); !strings.Contains(txt, "pas en pause") {
		t.Fatalf("/reprise répétée : %q", txt)
	}
	if _, prive := Repondre(cfgTest, r, "moi", "salon1", "autre", nil); !prive {
		t.Fatal("commande inconnue : réponse privée")
	}
}

func TestRepondrePauseEnregistrementEchoue(t *testing.T) {
	r := &robotTest{err: errors.New("disque plein")}
	txt, _ := Repondre(cfgTest, r, "moi", "salon1", CmdPause, nil)
	if !r.pause || !strings.Contains(txt, "pas pu être enregistré") {
		t.Fatalf("pause=%v %q", r.pause, txt)
	}
}

func TestConfigValider(t *testing.T) {
	if err := (Config{Token: "x"}).Valider(); err == nil || !strings.Contains(err.Error(), "CHANNEL_ID") || !strings.Contains(err.Error(), "OWNER_ID") {
		t.Fatalf("erreur attendue pour les deux variables : %v", err)
	}
	if err := cfgTest.Valider(); err != nil {
		t.Fatal(err)
	}
	if (Config{}).Voulu() || !cfgTest.Voulu() {
		t.Fatal("Voulu suit le jeton")
	}
}

func TestConfigDepuisEnv(t *testing.T) {
	t.Setenv("BOGAM_DISCORD_TOKEN", " tok ")
	t.Setenv("BOGAM_DISCORD_CHANNEL_ID", "12")
	t.Setenv("BOGAM_DISCORD_OWNER_ID", "34")
	c := ConfigDepuisEnv()
	if c.Token != "tok" || c.SalonID != "12" || c.ProprietaireID != "34" {
		t.Fatalf("%+v", c)
	}
}

func TestEtatTexte(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	s := Sources{
		Connecte:   func() bool { return true },
		Pause:      func() (bool, time.Time, time.Time) { return true, now.Add(-90 * time.Minute), now.Add(4 * time.Minute) },
		Sommeil:    func() (bool, bool, string) { return true, true, "Endormi jusqu'à 07:00." },
		Defense:    func() (bool, string, string, int, int) { return true, "tout est calme", "attaque de X", 2, 1 },
		Journal:    func(n int) []string { return []string{"ligne 1", "avec ``` triple"} },
		Maintenant: func() time.Time { return now },
	}
	txt := s.Texte()
	for _, attendu := range []string{"Jeu : connecté", "Pause : **OUI** depuis 1 h 30 min, reprise automatique dans 4 min", "**endormi**", "Endormi jusqu'à 07:00.",
		"2 attaque(s) vue(s)", "Alerte en cours : attaque de X", "ligne 1", "'''"} {
		if !strings.Contains(txt, attendu) {
			t.Errorf("manque %q dans :\n%s", attendu, txt)
		}
	}
	if strings.Contains(txt, "avec ``` triple") {
		t.Error("les ``` du journal doivent être neutralisés")
	}
}

func TestEtatTexteTachesEteintes(t *testing.T) {
	s := Sources{
		Connecte: func() bool { return false },
		Pause:    func() (bool, time.Time, time.Time) { return false, time.Time{}, time.Time{} },
		Sommeil:  func() (bool, bool, string) { return false, false, "" },
		Defense:  func() (bool, string, string, int, int) { return false, "", "", 0, 0 },
	}
	txt := s.Texte()
	for _, attendu := range []string{"pas connecté", "Pause : non", "Sommeil : tâche éteinte", "Défense : tâche éteinte"} {
		if !strings.Contains(txt, attendu) {
			t.Errorf("manque %q dans :\n%s", attendu, txt)
		}
	}
}

func TestEtatTexteTropLong(t *testing.T) {
	long := strings.Repeat("é", 5000)
	s := Sources{Journal: func(int) []string { return []string{long, long, long, long, long, long, long, long, long, long} }}
	if n := len([]rune(s.Texte())); n > 2000 {
		t.Fatalf("%d caractères : Discord refuse au-delà de 2000", n)
	}
}

func TestSansJeton(t *testing.T) {
	b := &Bot{cfg: cfgTest}
	if got := b.sansJeton(errors.New("401 Bot jeton-secret refusé")); strings.Contains(got, "jeton-secret") {
		t.Fatalf("jeton visible : %q", got)
	}
}

func TestAlerteConnexionDiscord(t *testing.T) {
	b := &Bot{cfg: cfgTest, alertes: make(chan string, 2)}
	b.AlerterConnexion()
	b.Alerter("ennemi")
	msg := b.messageAlerte(<-b.alertes)
	if !strings.HasPrefix(msg.Content, "<@"+cfgTest.ProprietaireID+"> ") ||
		!strings.Contains(msg.Content, "Connexion OGame") || strings.Contains(msg.Content, "Attaque") ||
		strings.Contains(msg.Content, cfgTest.Token) {
		t.Fatal("contenu de l'alerte de connexion incorrect")
	}
	m := msg.AllowedMentions
	if m == nil || len(m.Users) != 1 || m.Users[0] != cfgTest.ProprietaireID || len(m.Parse)+len(m.Roles) != 0 {
		t.Fatal("seul le propriétaire doit pouvoir être mentionné")
	}
	if msg := <-b.alertes; msg != "🚨 **Attaque** : ennemi" {
		t.Fatalf("alerte de défense modifiée %q", msg)
	}
}

func TestAlerterNeBloquePas(t *testing.T) {
	b := &Bot{cfg: cfgTest, alertes: make(chan string, 2)}
	done := make(chan struct{})
	go func() {
		for i := 0; i < 10; i++ {
			b.Alerter("x")
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Alerter bloque quand la file est pleine")
	}
}

func TestPauseAvecMinutes(t *testing.T) {
	r := &robotTest{}
	cinq := 5
	txt, prive := Repondre(cfgTest, r, "moi", "salon1", CmdPause, &cinq)
	if prive || !r.pause || r.duree != 5*time.Minute || !strings.Contains(txt, "5 min") {
		t.Fatalf("/pause 5 : pause=%v duree=%v prive=%v %q", r.pause, r.duree, prive, txt)
	}
	// /pause sans durée remplace la pause avec durée par une pause sans fin.
	if txt, _ := Repondre(cfgTest, r, "moi", "salon1", CmdPause, nil); r.duree != 0 || !r.pause || !strings.Contains(txt, "jusqu'à") && !strings.Contains(txt, "/reprise") {
		t.Fatalf("/pause : duree=%v %q", r.duree, txt)
	}
	// /reprise ignore une durée.
	if _, _ = Repondre(cfgTest, r, "moi", "salon1", CmdReprise, &cinq); r.pause {
		t.Fatal("/reprise doit arrêter la pause")
	}
}

func TestPauseMinutesInvalides(t *testing.T) {
	for _, m := range []int{0, -3, MinutesMax + 1} {
		r := &robotTest{}
		m := m
		txt, prive := Repondre(cfgTest, r, "moi", "salon1", CmdPause, &m)
		if !prive || r.appels != 0 || r.pause || !strings.Contains(txt, "minutes") {
			t.Fatalf("minutes=%d : refus privé attendu, reçu %q prive=%v appels=%d", m, txt, prive, r.appels)
		}
	}
	max := MinutesMax
	r := &robotTest{}
	if _, prive := Repondre(cfgTest, r, "moi", "salon1", CmdPause, &max); prive || r.duree != 24*time.Hour {
		t.Fatalf("1440 minutes doit passer : duree=%v", r.duree)
	}
}

func TestPauseMinutesRefuseeAuxAutres(t *testing.T) {
	r := &robotTest{}
	cinq := 5
	if _, prive := Repondre(cfgTest, r, "autre", "salon1", CmdPause, &cinq); !prive || r.appels != 0 {
		t.Fatal("un autre membre ne peut pas mettre en pause")
	}
}

func TestEtatPauseSansFin(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	s := Sources{Pause: func() (bool, time.Time, time.Time) { return true, now.Add(-time.Minute), time.Time{} }, Maintenant: func() time.Time { return now }}
	if txt := s.Texte(); !strings.Contains(txt, "jusqu'à `/reprise`") {
		t.Fatalf("pause sans fin mal décrite : %s", txt)
	}
}
