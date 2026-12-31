package discord

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bwmarrin/discordgo"
)

const (
	attenteReconnexion = time.Minute
	fileAlertes        = 20
)

// Bot est la connexion Discord. Il se lance avec Demarrer.
type Bot struct {
	cfg      Config
	robot    Robot
	alertes  chan string
	rapports chan rapportCombat
	etat     atomic.Value
}

// EtatConnexion distingue une configuration enregistrée d'une session ouverte.
func (b *Bot) EtatConnexion() string {
	if s, ok := b.etat.Load().(string); ok {
		return s
	}
	return "Connexion en cours…"
}

// Demarrer connecte le bot en arrière-plan (nouvel essai toutes les minutes si Discord est
// injoignable) jusqu'à l'arrêt de ctx. La configuration doit avoir été validée (Valider).
// Il ne bloque pas et ne fait jamais échouer le robot.
func Demarrer(ctx context.Context, cfg Config, robot Robot) *Bot {
	b := &Bot{cfg: cfg, robot: robot, alertes: make(chan string, fileAlertes), rapports: make(chan rapportCombat)}
	go b.boucle(ctx)
	return b
}

type rapportCombat struct {
	texte    string
	resultat chan error
}

// SignalerCombat attend la confirmation Discord avant de mémoriser le rapport.
func (b *Bot) SignalerCombat(ctx context.Context, texte string) error {
	r := rapportCombat{"⚔️ **Attaque subie** · " + nettoyer(texte, longLigne), make(chan error, 1)}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case b.rapports <- r:
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-r.resultat:
		return err
	}
}

// Alerter envoie un message d'alerte au propriétaire dans le salon. Elle ne bloque jamais : si la
// file est pleine (Discord injoignable depuis longtemps), l'alerte est seulement écrite au journal.
func (b *Bot) Alerter(texte string) {
	b.enfiler("🚨 **Attaque** : " + nettoyer(texte, longLigne))
}

func (b *Bot) AlerterBanque(texte string) {
	b.enfiler("🌙 **Banque à quai** · " + nettoyer(texte, longLigne))
}

// AlerterConnexion ne transmet ni identifiants ni réponse brute de Gameforge.
func (b *Bot) AlerterConnexion() {
	b.enfiler("⚠️ **Connexion OGame impossible**. Vérifie la page Compte et le journal de Bogam.")
}

func (b *Bot) enfiler(texte string) {
	select {
	case b.alertes <- texte:
	default:
		log.Println("Discord : file d'alertes pleine, alerte non envoyée : " + texte)
	}
}

func (b *Bot) boucle(ctx context.Context) {
	for {
		err := b.session(ctx)
		if ctx.Err() != nil {
			return
		}
		b.etat.Store("Échec de connexion. Nouvel essai dans une minute.")
		log.Printf("Discord : %v. Nouvel essai dans %s.", err, attenteReconnexion)
		select {
		case <-ctx.Done():
			return
		case <-time.After(attenteReconnexion):
		}
	}
}

// session ouvre la connexion, enregistre les commandes et envoie les alertes jusqu'à l'arrêt ou
// une erreur. Elle ne renvoie qu'une erreur de mise en route.
func (b *Bot) session(ctx context.Context) error {
	s, err := discordgo.New("Bot " + b.cfg.Token)
	if err != nil {
		return fmt.Errorf("création du bot impossible : %s", b.sansJeton(err))
	}
	s.Identify.Intents = discordgo.IntentsGuilds
	s.AddHandler(func(s *discordgo.Session, i *discordgo.InteractionCreate) {
		if ctx.Err() == nil {
			b.surInteraction(s, i)
		}
	})
	if err := s.Open(); err != nil {
		return fmt.Errorf("connexion impossible : %s", b.sansJeton(err))
	}
	defer s.Close()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	salon, err := s.Channel(b.cfg.SalonID, discordgo.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("salon %s illisible : %s", b.cfg.SalonID, b.sansJeton(err))
	}
	if salon.GuildID == "" {
		return fmt.Errorf("le salon %s n'est pas dans un serveur", b.cfg.SalonID)
	}
	if _, err := s.ApplicationCommandBulkOverwrite(s.State.User.ID, salon.GuildID, commandes(), discordgo.WithContext(ctx)); err != nil {
		return fmt.Errorf("enregistrement des commandes impossible : %s", b.sansJeton(err))
	}
	b.etat.Store("Connecté")
	s.AddHandler(func(_ *discordgo.Session, _ *discordgo.Disconnect) {
		b.etat.Store("Discord déconnecté. Reconnexion en cours…")
	})
	s.AddHandler(func(_ *discordgo.Session, _ *discordgo.Connect) {
		b.etat.Store("Connecté")
	})
	log.Println("Discord : bot connecté, commandes /etat, /pause et /reprise prêtes.")
	if _, err := s.ChannelMessageSend(b.cfg.SalonID, "Bot Discord de Bogam en ligne. Commandes : `/etat`, `/pause`, `/reprise`.", discordgo.WithContext(ctx)); err != nil {
		b.etat.Store("Connecté, envoi impossible. Vérifiez le salon.")
		log.Println("Discord : message de démarrage non envoyé :", b.sansJeton(err))
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case r := <-b.rapports:
			_, err := s.ChannelMessageSendComplex(b.cfg.SalonID, b.messageAlerte(r.texte), discordgo.WithContext(ctx))
			r.resultat <- err
		case texte := <-b.alertes:
			_, err := s.ChannelMessageSendComplex(b.cfg.SalonID, b.messageAlerte(texte), discordgo.WithContext(ctx))
			if err != nil {
				b.etat.Store("Connecté, alerte non envoyée.")
				log.Println("Discord : alerte non envoyée :", b.sansJeton(err))
			} else {
				b.etat.Store("Connecté")
			}
		}
	}
}

func (b *Bot) messageAlerte(texte string) *discordgo.MessageSend {
	return &discordgo.MessageSend{
		Content: coupe("<@"+b.cfg.ProprietaireID+"> "+texte, 1900),
		// Seul le propriétaire peut être mentionné, même si un nom du jeu contient une mention.
		AllowedMentions: &discordgo.MessageAllowedMentions{Users: []string{b.cfg.ProprietaireID}},
	}
}

func commandes() []*discordgo.ApplicationCommand {
	return []*discordgo.ApplicationCommand{
		{Name: CmdEtat, Description: "État du robot Bogam"},
		{
			Name:        CmdPause,
			Description: "Met le robot en pause (jusqu'à /reprise, ou pour un nombre de minutes)",
			Options: []*discordgo.ApplicationCommandOption{{
				Type:        discordgo.ApplicationCommandOptionInteger,
				Name:        "minutes",
				Description: "Durée de la pause en minutes (sans ce champ : jusqu'à /reprise)",
				Required:    false,
				MinValue:    func() *float64 { v := float64(MinutesMin); return &v }(),
				MaxValue:    float64(MinutesMax),
			}},
		},
		{Name: CmdReprise, Description: "Sort le robot de la pause"},
	}
}

func (b *Bot) surInteraction(s *discordgo.Session, i *discordgo.InteractionCreate) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}
	membre := ""
	switch {
	case i.Member != nil && i.Member.User != nil:
		membre = i.Member.User.ID
	case i.User != nil:
		membre = i.User.ID
	}
	donnees := i.ApplicationCommandData()
	nom := donnees.Name
	var minutes *int
	for _, o := range donnees.Options {
		if o.Name == "minutes" && o.Type == discordgo.ApplicationCommandOptionInteger {
			v := int(o.IntValue())
			minutes = &v
		}
	}
	texte, prive := Repondre(b.cfg, b.robot, membre, i.ChannelID, nom, minutes)
	if membre != b.cfg.ProprietaireID || i.ChannelID != b.cfg.SalonID {
		log.Printf("Discord : commande /%s refusée (membre ou salon non autorisé).", nom)
	} else {
		log.Printf("Discord : commande /%s.", nom)
	}
	data := &discordgo.InteractionResponseData{
		Content:         texte,
		AllowedMentions: &discordgo.MessageAllowedMentions{}, // aucune mention dans une réponse
	}
	if prive {
		data.Flags = discordgo.MessageFlagsEphemeral
	}
	if err := s.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: data,
	}); err != nil {
		log.Printf("Discord : réponse à /%s impossible : %s", nom, b.sansJeton(err))
	}
}

// sansJeton écrit une erreur sans jamais laisser passer le jeton.
func (b *Bot) sansJeton(err error) string {
	return strings.ReplaceAll(err.Error(), b.cfg.Token, "••••")
}
