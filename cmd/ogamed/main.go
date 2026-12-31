package main

import (
	"context"
	"crypto/subtle"
	bogam "github.com/alaingilbert/ogame"
	"github.com/alaingilbert/ogame/pkg/banque"
	"github.com/alaingilbert/ogame/pkg/batiments"
	"github.com/alaingilbert/ogame/pkg/cargos"
	"github.com/alaingilbert/ogame/pkg/centrecontrole"
	"github.com/alaingilbert/ogame/pkg/colonisation"
	"github.com/alaingilbert/ogame/pkg/compte"
	"github.com/alaingilbert/ogame/pkg/construire"
	"github.com/alaingilbert/ogame/pkg/debris"
	"github.com/alaingilbert/ogame/pkg/decouverte"
	"github.com/alaingilbert/ogame/pkg/defense"
	"github.com/alaingilbert/ogame/pkg/defenses"
	"github.com/alaingilbert/ogame/pkg/device"
	"github.com/alaingilbert/ogame/pkg/ecran"
	"github.com/alaingilbert/ogame/pkg/empire"
	"github.com/alaingilbert/ogame/pkg/expeditions"
	"github.com/alaingilbert/ogame/pkg/farm"
	"github.com/alaingilbert/ogame/pkg/ferraillage"
	"github.com/alaingilbert/ogame/pkg/formesdevie"
	"github.com/alaingilbert/ogame/pkg/gains"
	"github.com/alaingilbert/ogame/pkg/gameforge/solvers"
	"github.com/alaingilbert/ogame/pkg/habillage"
	"github.com/alaingilbert/ogame/pkg/jeu"
	"github.com/alaingilbert/ogame/pkg/journal"
	"github.com/alaingilbert/ogame/pkg/ogame"
	"github.com/alaingilbert/ogame/pkg/orion"
	"github.com/alaingilbert/ogame/pkg/passage"
	"github.com/alaingilbert/ogame/pkg/pause"
	"github.com/alaingilbert/ogame/pkg/recherches"
	"github.com/alaingilbert/ogame/pkg/reglage"
	"github.com/alaingilbert/ogame/pkg/scanplanetes"
	"github.com/alaingilbert/ogame/pkg/slots"
	"github.com/alaingilbert/ogame/pkg/sommeil"
	"github.com/alaingilbert/ogame/pkg/transport"
	"github.com/alaingilbert/ogame/pkg/vaisseaux"
	"github.com/alaingilbert/ogame/pkg/wrapper"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/urfave/cli/v3"
	"log"
	"maps"
	"os"
	"strconv"
	"time"
	_ "time/tzdata" // fuseaux horaires inclus : le conteneur léger n'a pas /usr/share/zoneinfo
)

var version = "0.0.0"
var commit = ""
var date = ""

func main() {
	heureDeParis()
	app := cli.Command{}
	app.Authors = []any{"Alain Gilbert <alain.gilbert.15@gmail.com>"}
	app.Name = "ogamed"
	app.Usage = "ogame deamon service"
	app.Version = version
	app.Flags = []cli.Flag{
		&cli.StringFlag{
			Name:    "universe",
			Usage:   "Universe name",
			Aliases: []string{"u"},
			Sources: cli.EnvVars("OGAMED_UNIVERSE"),
		},
		&cli.StringFlag{
			Name:    "username",
			Usage:   "Email address to login on ogame",
			Aliases: []string{"e"},
			Sources: cli.EnvVars("OGAMED_USERNAME"),
		},
		&cli.StringFlag{
			Name:    "password",
			Usage:   "Password to login on ogame",
			Aliases: []string{"p"},
			Sources: cli.EnvVars("OGAMED_PASSWORD"),
		},
		&cli.StringFlag{
			Name:    "language",
			Usage:   "Language to login on ogame",
			Value:   "en",
			Aliases: []string{"l"},
			Sources: cli.EnvVars("OGAMED_LANGUAGE"),
		},
		&cli.StringFlag{
			Name:    "host",
			Usage:   "HTTP host",
			Value:   "127.0.0.1",
			Sources: cli.EnvVars("OGAMED_HOST"),
		},
		&cli.IntFlag{
			Name:    "port",
			Usage:   "HTTP port",
			Value:   8080,
			Sources: cli.EnvVars("OGAMED_PORT"),
		},
		&cli.BoolFlag{
			Name:    "auto-login",
			Usage:   "Login when process starts",
			Value:   true,
			Sources: cli.EnvVars("OGAMED_AUTO_LOGIN"),
		},
		&cli.StringFlag{
			Name:    "proxy",
			Usage:   "Proxy address",
			Value:   "",
			Sources: cli.EnvVars("OGAMED_PROXY"),
		},
		&cli.StringFlag{
			Name:    "proxy-username",
			Usage:   "Proxy username",
			Value:   "",
			Sources: cli.EnvVars("OGAMED_PROXY_USERNAME"),
		},
		&cli.StringFlag{
			Name:    "proxy-password",
			Usage:   "Proxy password",
			Value:   "",
			Sources: cli.EnvVars("OGAMED_PROXY_PASSWORD"),
		},
		&cli.StringFlag{
			Name:    "proxy-type",
			Usage:   "Proxy type (socks5/http)",
			Value:   "socks5",
			Sources: cli.EnvVars("OGAMED_PROXY_TYPE"),
		},
		&cli.BoolFlag{
			Name:    "proxy-login-only",
			Usage:   "Proxy login requests only",
			Value:   false,
			Sources: cli.EnvVars("OGAMED_PROXY_LOGIN_ONLY"),
		},
		&cli.StringFlag{
			Name:    "lobby",
			Usage:   "Lobby to use (lobby | lobby-pioneers)",
			Value:   "lobby",
			Sources: cli.EnvVars("OGAMED_LOBBY"),
		},
		&cli.StringFlag{
			Name:    "api-new-hostname",
			Usage:   "New OGame Hostname eg: https://someuniverse.example.com",
			Value:   "http://127.0.0.1:8080",
			Sources: cli.EnvVars("OGAMED_NEW_HOSTNAME"),
		},
		&cli.StringFlag{
			Name:    "basic-auth-username",
			Usage:   "Basic auth username eg: admin",
			Value:   "",
			Sources: cli.EnvVars("OGAMED_AUTH_USERNAME"),
		},
		&cli.StringFlag{
			Name:    "basic-auth-password",
			Usage:   "Basic auth password eg: secret",
			Value:   "",
			Sources: cli.EnvVars("OGAMED_AUTH_PASSWORD"),
		},
		&cli.StringFlag{
			Name:    "enable-tls",
			Usage:   "Enable TLS. Needs key.pem and cert.pem",
			Value:   "false",
			Sources: cli.EnvVars("OGAMED_ENABLE_TLS"),
		},
		&cli.StringFlag{
			Name:    "tls-key-file",
			Usage:   "Path to key.pem",
			Value:   "~/.ogame/key.pem",
			Sources: cli.EnvVars("OGAMED_TLS_CERTFILE"),
		},
		&cli.StringFlag{
			Name:    "tls-cert-file",
			Usage:   "Path to cert.pem",
			Value:   "~/.ogame/cert.pem",
			Sources: cli.EnvVars("OGAMED_TLS_KEYFILE"),
		},
		&cli.BoolFlag{
			Name:    "cors-enabled",
			Usage:   "Enable CORS",
			Value:   true,
			Sources: cli.EnvVars("CORS_ENABLED"),
		},
		&cli.StringFlag{
			Name:    "nja-api-key",
			Usage:   "Ninja API key",
			Value:   "",
			Sources: cli.EnvVars("NJA_API_KEY"),
		}, &cli.StringFlag{
			Name:    "device-name",
			Usage:   "Set the Device Name",
			Value:   "device_name",
			Sources: cli.EnvVars("OGAMED_DEVICENAME"),
		},
	}
	app.Action = start
	if err := app.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}

func start(ctx context.Context, c *cli.Command) error {
	universe := c.String("universe")
	username := c.String("username")
	password := c.String("password")
	language := c.String("language")
	autoLogin := c.Bool("auto-login")
	host := c.String("host")
	port := int(c.Int("port"))
	proxyAddr := c.String("proxy")
	proxyUsername := c.String("proxy-username")
	proxyPassword := c.String("proxy-password")
	proxyType := c.String("proxy-type")
	proxyLoginOnly := c.Bool("proxy-login-only")
	lobby := c.String("lobby")
	apiNewHostname := c.String("api-new-hostname")
	enableTLS := c.Bool("enable-tls")
	tlsKeyFile := c.String("tls-key-file")
	tlsCertFile := c.String("tls-cert-file")
	basicAuthUsername := c.String("basic-auth-username")
	basicAuthPassword := c.String("basic-auth-password")
	corsEnabled := c.Bool("cors-enabled")
	njaApiKey := c.String("nja-api-key")
	deviceName := c.String("device-name")
	// TODO: put device config in flags & env variables
	deviceInst, err := device.NewBuilder(deviceName).
		SetOsName(device.Windows).
		SetBrowserName(device.Chrome).
		SetMemory(8).
		SetHardwareConcurrency(16).
		ScreenColorDepth(24).
		SetScreenWidth(1900).
		SetScreenHeight(900).
		SetTimezone("Europe/Paris").
		SetLanguages("fr-FR,fr").
		Build()
	if err != nil {
		panic(err)
	}

	// Le compte (serveur, langue, identifiant, mot de passe) se saisit dans la page /compte
	// et s'enregistre dans le dossier de données. Les variables d'environnement
	// OGAMED_* restent un secours quand aucun compte n'est enregistré.
	// Onglet Journal : tout ce que le robot écrit est aussi gardé en mémoire pour la page /journal.
	jrn := journal.New()
	log.SetOutput(jrn.Sortie(os.Stderr))
	historique := gains.Nouveau(compte.DossierDonnees())
	factory := func(ctx context.Context, cfg compte.Config) (*wrapper.OGame, error) {
		jrn.MasquerValeur(cfg.Password)
		jrn.MasquerValeur(cfg.Jeton)
		params := wrapper.Params{
			Historique:     historique,
			Logger:         log.New(jrn.Sortie(os.Stdout), "", 0),
			Ctx:            ctx,
			Device:         deviceInst,
			Universe:       cfg.Universe,
			Username:       cfg.Username,
			Password:       cfg.Password,
			BearerToken:    cfg.Jeton,
			Lang:           cfg.Language,
			AutoLogin:      true,
			Proxy:          proxyAddr,
			ProxyUsername:  proxyUsername,
			ProxyPassword:  proxyPassword,
			ProxyType:      proxyType,
			ProxyLoginOnly: proxyLoginOnly,
			Lobby:          lobby,
			APINewHostname: apiNewHostname,
		}
		if njaApiKey != "" {
			params.CaptchaSolver = solvers.NinjaSolver(njaApiKey)
		}
		return wrapper.NewWithParams(params)
	}
	comptes := compte.New(ctx, compte.DossierDonnees(), factory)
	ecranNav := ecran.New(compte.DossierDonnees(), comptes.ConnecterAvecJeton)
	if ok, err := comptes.Charger(); err != nil {
		log.Println("Compte enregistré illisible :", err)
	} else if ok {
		if ecranNav.ProfilExiste() {
			// Le robot essaie d'abord la session gardée par le navigateur de l'onglet Écran ; sans elle, ou si
			// elle est refusée, il se connecte avec l'identifiant et le mot de passe (qui peuvent valoir un captcha).
			numero := comptes.AttendreSession()
			go func() {
				jeton, err := ecranNav.SessionEnregistree(ctx)
				if err != nil {
					log.Println("Session du navigateur non utilisée :", err)
					jeton = ""
				} else {
					log.Println("Session du navigateur trouvée : le robot s'en sert pour se connecter.")
				}
				comptes.ConnecterApres(numero, jeton)
			}()
		} else {
			comptes.Connecter()
		}
	} else if envCfg := (compte.Config{Universe: universe, Language: language, Username: username, Password: password}); autoLogin && envCfg.Valider(false) == nil {
		comptes.UtiliserSansEnregistrer(envCfg)
	} else {
		log.Println("Aucun compte : ouvrir la page /compte pour le saisir.")
	}

	e := echo.New()
	if corsEnabled {
		e.Use(middleware.CORS())
	}
	e.Use(bogam.LogoPublic)
	e.Use(comptes.Middleware())
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ctx echo.Context) error {
			ctx.Set("version", version)
			ctx.Set("commit", commit)
			ctx.Set("date", date)
			return next(ctx)
		}
	})
	if len(basicAuthUsername) > 0 && len(basicAuthPassword) > 0 {
		log.Println("Enable Basic Auth")
		e.Use(middleware.BasicAuth(func(username, password string, c echo.Context) (bool, error) {
			// Be careful to use constant time comparison to prevent timing attacks
			if subtle.ConstantTimeCompare([]byte(username), []byte(basicAuthUsername)) == 1 &&
				subtle.ConstantTimeCompare([]byte(password), []byte(basicAuthPassword)) == 1 {
				return true, nil
			}
			return false, nil
		}))
	}
	e.HideBanner = true
	e.HidePort = true
	e.Debug = false
	habillage.Routes(e)
	comptes.Routes(e)
	ecranNav.Routes(e)
	jrn.Routes(e)
	// Onglet Réglage : réglages des tâches du robot, enregistrés dans le dossier de données.
	reglages := reglage.New(compte.DossierDonnees())
	slotsCargos := slots.New(compte.DossierDonnees(), reglages, "cargos")
	slotsVaisseaux := slots.New(compte.DossierDonnees(), reglages, "vaisseaux")
	slotsDefense := slots.New(compte.DossierDonnees(), reglages, "defense")
	slotsBanque := slots.New(compte.DossierDonnees(), reglages, "rapatriement")
	slotsBatiments := slots.New(compte.DossierDonnees(), reglages, "batiments")
	slotsRecherches := slots.New(compte.DossierDonnees(), reglages, "recherches")
	slotsConstruire := slots.New(compte.DossierDonnees(), reglages, "construire")

	if _, err := reglages.Charger(); err != nil {
		log.Println("Réglages enregistrés illisibles, valeurs par défaut utilisées :", err)
	}
	reglages.Routes(e)
	// Scan des planètes : lit la liste des planètes et lunes du joueur (lecture seule) pour la proposer
	// dans les champs de position de l'onglet Réglage.
	scanneur := scanplanetes.New(compte.DossierDonnees(), func() scanplanetes.Jeu {
		if b := comptes.Bot(); b != nil {
			return scanplanetes.JeuOgame{Bot: b}
		}
		return nil
	})
	if _, err := scanneur.Charger(); err != nil {
		log.Println("Scan des planètes enregistré illisible, ignoré :", err)
	}
	scanneur.Routes(e)
	// Tâche Sommeil : éteinte tant que l'interrupteur de l'onglet Réglage n'est pas allumé.
	gardien := sommeil.New(reglages, func() sommeil.Jeu {
		if b := comptes.Bot(); b != nil {
			return jeuSommeil{b}
		}
		return nil
	})
	gardien.Routes(e)
	// Pause du robot (commande /pause de Discord) : les tâches ne lancent plus rien de nouveau, comme
	// pendant le sommeil. La Défense garde sa propre règle (elle surveille les attaques même en pause).
	pauseRobot := pause.New(compte.DossierDonnees())
	if err := pauseRobot.Charger(); err != nil {
		log.Println("Pause enregistrée illisible, ignorée :", err)
	}
	if en, _, _ := pauseRobot.Etat(); en {
		log.Println("Le robot est en pause (enregistrée avant le redémarrage) : /reprise sur Discord pour le relancer.")
	}
	go pauseRobot.Lancer(ctx.Done()) // termine les pauses avec durée
	pauseRobot.Routes(e)             // bouton On/Off de la barre du haut
	auRepos := pauseRobot.OuDort(gardien.Dort)
	// Tâche Ferraillage automatique : éteinte tant que l'interrupteur de l'onglet Réglage n'est pas
	// allumé ; ne ferraille rien tant qu'aucune planète n'est choisie, ne touche jamais un type de
	// vaisseau dont la case « à garder » est vide, ne fait rien pendant le sommeil.
	ferraillageTache := ferraillage.New(reglages, func() ferraillage.Jeu {
		if b := comptes.Bot(); b != nil {
			return ferraillage.JeuOgame{Bot: b}
		}
		return nil
	}, auRepos)
	ferraillageTache.Routes(e)
	gardien.AvantSommeil = ferraillageTache.AvantSommeil
	go gardien.Lancer(ctx.Done(), reglages.Brancher(sommeil.Section))
	// Coordinateur partagé entre Bâtiments, Recherches et Construire : évite d'utiliser en même temps
	// les mêmes ressources ou transporteurs et arbitre la priorité (premier payable, puis le plus coûteux).
	coordTransport := transport.NewCoordinateur()
	// Tâche Construction des bâtiments : éteinte tant que l'interrupteur de l'onglet Réglage
	// n'est pas allumé ; ne construit rien pendant le sommeil du robot.
	constructeur := batiments.New(reglages, func() batiments.Jeu {
		if b := comptes.Bot(); b != nil {
			return batiments.JeuOgame{Bot: b, Limite: slotsBatiments}
		}
		return nil
	}, auRepos)
	constructeur.Coordonner(coordTransport)
	constructeur.Routes(e)
	go constructeur.Lancer(ctx.Done(), reglages.Brancher(batiments.Section))
	// Tâche Centre de contrôle (Scanner d'IA) : éteinte tant que l'interrupteur de l'onglet Réglage
	// n'est pas allumé ; ne lance rien pendant le sommeil du robot.
	centre := centrecontrole.New(reglages, func() centrecontrole.Jeu {
		if b := comptes.Bot(); b != nil {
			return centrecontrole.JeuOgame{Bot: b, Limite: slotsBatiments}
		}
		return nil
	}, auRepos)
	centre.Coordonner(coordTransport)
	centre.Routes(e)
	go centre.Lancer(ctx.Done(), reglages.Brancher(centrecontrole.Section))
	livraisons := orion.New(compte.DossierDonnees(), reglages, func() orion.Jeu {
		if b := comptes.Bot(); b != nil {
			return b
		}
		return nil
	}, auRepos)
	livraisons.SommeilPrevu = gardien.SommeilPrevu
	livraisons.Routes(e)
	go livraisons.Lancer(ctx.Done(), reglages.Brancher(orion.Section))
	// Page Construire : classe les améliorations par temps d'amortissement ; le calcul ne démarre que sur
	// clic et ne lance rien dans le jeu.
	quoiConstruire := construire.New(compte.DossierDonnees(), func() construire.Jeu {
		if b := comptes.Bot(); b != nil {
			return construire.JeuOgame{Bot: b, Limite: slotsConstruire}
		}
		return nil
	})
	if err := quoiConstruire.Charger(); err != nil {
		log.Println("Réglages de la page Construire illisibles, valeurs par défaut :", err)
	}
	if err := quoiConstruire.ChargerClassement(); err != nil {
		log.Println("Dernier classement de la page Construire illisible, à recalculer :", err)
	}
	// Bouton « Construire » d'une ligne (GRAZI-213) : le clic prépare le plan et le démarre sans
	// confirmation (GRAZI-221). Rien n'est envoyé ni lancé pendant la pause (On/Off) ou le sommeil.
	quoiConstruire.Brancher(func() construire.JeuAction {
		if b := comptes.Bot(); b != nil {
			return construire.JeuOgame{Bot: b, Limite: slotsConstruire}
		}
		return nil
	}, auRepos)
	quoiConstruire.Coordonner(coordTransport)
	// Un plan qui attendait des ressources reprend après un redémarrage (GRAZI-221).
	if err := quoiConstruire.Reprendre(); err != nil {
		log.Println("Plan de construction enregistré illisible, non repris :", err)
	}
	quoiConstruire.Routes(e)
	empire.Routes(e, comptes.Bot, reglages, quoiConstruire.PlanCourant, compte.DossierDonnees())
	// Tâche Formes de vie : éteinte tant que l'interrupteur de l'onglet Réglage n'est pas allumé ;
	// ne lance rien pendant le sommeil du robot.
	formes := formesdevie.New(reglages, func() formesdevie.Jeu {
		if b := comptes.Bot(); b != nil {
			return formesdevie.JeuOgame{Bot: b}
		}
		return nil
	}, auRepos)
	formes.Routes(e)
	go formes.Lancer(ctx.Done(), reglages.Brancher(formesdevie.Section))
	// Tâche Expéditions : éteinte tant que l'interrupteur de l'onglet Réglage n'est pas allumé et
	// qu'aucun départ n'est choisi ; n'envoie rien pendant le sommeil du robot.
	expeds := expeditions.New(reglages, func() expeditions.Jeu {
		if b := comptes.Bot(); b != nil {
			return expeditions.JeuOgame{Bot: b}
		}
		return nil
	}, auRepos)
	expeds.Routes(e)
	go expeds.Lancer(ctx.Done(), reglages.Brancher(expeditions.Section))
	// Tâche Découverte : éteinte tant que l'interrupteur de l'onglet Réglage n'est pas allumé et
	// qu'une planète de départ n'est pas choisie ; n'envoie rien pendant le sommeil du robot.
	decouvertes := decouverte.New(reglages, func() decouverte.Jeu {
		if b := comptes.Bot(); b != nil {
			return decouverte.JeuOgame{Bot: b}
		}
		return nil
	}, auRepos)
	decouvertes.Routes(e)
	go decouvertes.Lancer(ctx.Done(), reglages.Brancher(decouverte.Section))
	// Tâche Farm : éteinte tant que l'interrupteur de l'onglet Réglage n'est pas allumé et que la
	// planète de départ et la portée ne sont pas choisies ; n'envoie rien pendant le sommeil du robot.
	farms := farm.New(reglages, func() farm.Jeu {
		if b := comptes.Bot(); b != nil {
			return farm.JeuOgame{Bot: b}
		}
		return nil
	}, auRepos)
	farms.Routes(e)
	go farms.Lancer(ctx.Done(), reglages.Brancher(farm.Section))
	// Tâche Colonisation : éteinte tant que l'interrupteur de l'onglet Réglage n'est pas allumé et
	// que la planète de départ et les zones ne sont pas choisies ; n'envoie rien pendant le sommeil.
	colonisations := colonisation.New(reglages, func() colonisation.Jeu {
		if b := comptes.Bot(); b != nil {
			return colonisation.JeuOgame{Bot: b}
		}
		return nil
	}, auRepos)
	colonisations.Routes(e)
	go colonisations.Lancer(ctx.Done(), reglages.Brancher(colonisation.Section))
	// Tâche Récolte des champs de débris : éteinte tant que l'interrupteur de l'onglet Réglage n'est
	// pas allumé ; n'envoie rien pendant le sommeil.
	recoltes := debris.New(reglages, func() debris.Jeu {
		if b := comptes.Bot(); b != nil {
			return debris.JeuOgame{Bot: b}
		}
		return nil
	}, auRepos)
	recoltes.Routes(e)
	go recoltes.Lancer(ctx.Done(), reglages.Brancher(debris.Section))
	// Tâche Cargos et rapatriement : éteinte tant que l'interrupteur de l'onglet Réglage n'est pas
	// allumé ; ne construit rien tant que le nombre de cargos à avoir est 0 et n'envoie rien tant que
	// la cible n'est pas choisie ; ne fait rien pendant le sommeil.
	suiviBanque := banque.NouveauSuivi(compte.DossierDonnees())
	cargosTache := cargos.New(reglages, func() cargos.Jeu {
		if b := comptes.Bot(); b != nil {
			return cargos.JeuOgame{Bot: b, Limite: slotsCargos, Param: reglages, Suivi: suiviBanque}
		}
		return nil
	}, auRepos)
	cargosTache.Routes(e)
	go cargosTache.Lancer(ctx.Done(), reglages.Brancher(cargos.Section))
	// Tâche Banque : éteinte tant que l'interrupteur de l'onglet Réglage n'est pas allumé ; ne fait rien
	// tant que deux lunes et un type de vaisseau ne sont pas choisis. Elle respecte la pause (/pause) ;
	// elle continue pendant le sommeil sauf si le réglage dit non.
	banqueTache := banque.New(reglages, func() banque.Jeu {
		if b := comptes.Bot(); b != nil {
			return banque.JeuOgame{Bot: b, Limite: slotsBanque, Param: reglages, Suivi: suiviBanque}
		}
		return nil
	}, gardien.Dort, pauseRobot.EnPause)
	banqueTache.FinancerConstruction(quoiConstruire.AvecTaches(constructeur.FinancerEscale, centre.FinancerEscale))
	banqueTache.Routes(e)
	// Rapatriement des ressources vers la banque (section « banque » des réglages) : éteint tant que son
	// interrupteur n'est pas allumé en plus de celui de la Banque ; ne fait rien sans seuil écrit pour une
	// planète. Mêmes règles de pause et de sommeil que la banque.
	rapatriementTache := banque.NewRapatriement(reglages, func() banque.JeuRapat {
		if b := comptes.Bot(); b != nil {
			return banque.JeuOgame{Bot: b, Limite: slotsBanque, Param: reglages, Suivi: suiviBanque}
		}
		return nil
	}, gardien.Dort, pauseRobot.EnPause)
	rapatriementTache.SuivreBanque(banqueTache)
	rapatriementTache.Coordonner(coordTransport) // ne prélève pas ce que Construire/Bâtiments/Recherches attendent (GRAZI-274)
	rapatriementTache.Routes(e)
	go rapatriementTache.Lancer(ctx.Done(), reglages.Brancher(reglage.Rapatriement))
	marchand := tacheMarchand{reglages, compte.DossierDonnees(), auRepos, func() jeuMarchand {
		if b := comptes.Bot(); b != nil && b.IsLoggedIn() {
			return b
		}
		return nil
	}}
	var suiviMarche passage.Suivi
	marche := tacheMarche{reglages, auRepos, func() jeuMarche {
		if b := comptes.Bot(); b != nil && b.IsLoggedIn() {
			return b
		}
		return nil
	}}
	go passage.Boucle(ctx.Done(), reglages.Brancher(sectionMarche), nil, intervalleMarche, func(bool) {
		marche.controler(&suiviMarche)
	})
	var suiviMarchand passage.Suivi
	go marchand.lancer(ctx.Done(), reglages.Brancher(sectionMarchand), &suiviMarchand)
	go ferraillageTache.Lancer(ctx.Done(), reglages.Brancher(ferraillage.Section))
	// Tâche Vaisseaux par planète : éteinte tant que l'interrupteur de l'onglet Réglage n'est pas
	// allumé ; envoie d'abord les surplus entre planètes en Stationner puis construit les vaisseaux
	// manquants au chantier spatial (en comptant les flottes en vol et le chantier en cours).
	vaisseauxTache := vaisseaux.New(reglages, func() vaisseaux.Jeu {
		if b := comptes.Bot(); b != nil {
			return vaisseaux.JeuOgame{Bot: b, Limite: slotsVaisseaux}
		}
		return nil
	}, auRepos)
	vaisseauxTache.Routes(e)
	go vaisseauxTache.Lancer(ctx.Done(), reglages.Brancher(vaisseaux.Section))
	defensesTache := defenses.New(reglages, func() defenses.Jeu {
		if b := comptes.Bot(); b != nil {
			return defenses.JeuOgame{Bot: b}
		}
		return nil
	}, auRepos)
	defensesTache.Routes(e)
	go defensesTache.Lancer(ctx.Done(), reglages.Brancher(defenses.Section))
	// Tâche Défense contre les attaques : éteinte tant que l'interrupteur de l'onglet Réglage n'est pas
	// allumé ; ne lit que la liste des événements, et n'envoie une flotte que si une planète ou lune
	// de repli est choisie. Elle surveille aussi pendant le sommeil sauf si le réglage dit non.
	defenseTache := defense.New(reglages, func() defense.Jeu {
		if b := comptes.Bot(); b != nil {
			return defense.JeuOgame{Bot: b, Limite: slotsDefense}
		}
		return nil
	}, gardien.Dort)
	defenseTache.Routes(e)
	// Pilotage par Discord depuis la page Compte.
	alerteBanque := demarrerDiscord(ctx, e, jrn, comptes, pauseRobot, gardien, defenseTache)
	banqueTache.ProgrammerArret(reglages.ArreterBanque, alerteBanque)
	go banqueTache.Lancer(ctx.Done(), reglages.Brancher(banque.Section))
	go defenseTache.Lancer(ctx.Done(), reglages.Brancher(defense.Section))
	// Tâche Recherches : éteinte tant que l'interrupteur de l'onglet Réglage n'est pas allumé et
	// qu'aucun niveau maximum n'est choisi ; ne lance rien pendant le sommeil du robot.
	chercheur := recherches.New(reglages, func() recherches.Jeu {
		if b := comptes.Bot(); b != nil {
			return recherches.JeuOgame{Bot: b, Limite: slotsRecherches}
		}
		return nil
	}, auRepos)
	chercheur.Coordonner(coordTransport)
	chercheur.Routes(e)
	go chercheur.Lancer(ctx.Done(), reglages.Brancher(recherches.Section))
	refusPassage := func(section string) string {
		if comptes.Bot() == nil {
			return "Le robot n’est pas connecté au jeu."
		}
		if section == sommeil.Section {
			return ""
		}
		if section != defense.Section && pauseRobot.EnPause() {
			return "Le robot est en pause."
		}
		if gardien.Dort() {
			switch section {
			case defense.Section:
				if reglages.Booleen(section, defense.CleSommeil) {
					return ""
				}
			case banque.Section:
				if reglages.Booleen(section, banque.CleSommeil) {
					return ""
				}
			}
			return "Le robot dort."
		}
		return ""
	}
	reglages.RoutesPassages(e, refusPassage)
	suivis := map[string]*passage.Suivi{
		batiments.Section:      &constructeur.Suivi,
		centrecontrole.Section: &centre.Suivi,
		orion.Section:          &livraisons.Suivi,
		formesdevie.Section:    &formes.Suivi,
		expeditions.Section:    &expeds.Suivi,
		decouverte.Section:     &decouvertes.Suivi,
		farm.Section:           &farms.Suivi,
		colonisation.Section:   &colonisations.Suivi,
		debris.Section:         &recoltes.Suivi,
		cargos.Section:         &cargosTache.Suivi,
		banque.Section:         &banqueTache.Suivi,
		reglage.Rapatriement:   &rapatriementTache.Suivi,
		ferraillage.Section:    &ferraillageTache.Suivi,
		vaisseaux.Section:      &vaisseauxTache.Suivi,
		defenses.Section:       &defensesTache.Suivi,
		defense.Section:        &defenseTache.Suivi,
		recherches.Section:     &chercheur.Suivi,
	}
	suivis[sectionMarchand] = &suiviMarchand
	tableau(e, reglages, jrn, gardien, pauseRobot, refusPassage, maps.Clone(suivis), comptes.Bot, quoiConstruire.PlanCourant)
	go collecterGains(ctx, comptes.Bot, auRepos)
	suivis[sommeil.Section] = &gardien.Suivi
	suivis[sectionMarche] = &suiviMarche
	reglages.RouteHoraires(e, refusPassage, suivis)
	e.GET("/", wrapper.HomeHandler)
	e.GET("/tasks", wrapper.TasksHandler)

	// CAPTCHA Handler
	e.GET("/bot/captcha", wrapper.GetCaptchaHandler)
	e.POST("/bot/captcha/solve", wrapper.GetCaptchaSolverHandler)
	e.GET("/bot/captcha/challenge", wrapper.GetCaptchaChallengeHandler)

	e.GET("/bot/ip", wrapper.GetPublicIPHandler)
	e.GET("/bot/server", wrapper.GetServerHandler)
	e.GET("/bot/server-data", wrapper.GetServerDataHandler)
	e.POST("/bot/set-user-agent", wrapper.SetUserAgentHandler)
	e.GET("/bot/server-url", wrapper.ServerURLHandler)
	e.GET("/bot/language", wrapper.GetLanguageHandler)
	e.GET("/bot/empire/type/:typeID", wrapper.GetEmpireHandler)
	e.POST("/bot/page-content", wrapper.PageContentHandler)
	e.GET("/bot/login", wrapper.LoginHandler)
	e.GET("/bot/logout", wrapper.LogoutHandler)
	e.GET("/bot/username", wrapper.GetUsernameHandler)
	e.GET("/bot/universe-name", wrapper.GetUniverseNameHandler)
	e.GET("/bot/server/speed", wrapper.GetUniverseSpeedHandler)
	e.GET("/bot/server/speed-fleet", wrapper.GetUniverseSpeedFleetHandler)
	e.GET("/bot/server/version", wrapper.ServerVersionHandler)
	e.GET("/bot/server/time", wrapper.ServerTimeHandler)
	e.GET("/bot/is-under-attack", wrapper.IsUnderAttackHandler)
	e.GET("/bot/is-vacation-mode", wrapper.IsVacationModeHandler)
	e.GET("/bot/user-infos", wrapper.GetUserInfosHandler)
	e.GET("/bot/character-class", wrapper.GetCharacterClassHandler)
	e.GET("/bot/has-commander", wrapper.HasCommanderHandler)
	e.GET("/bot/has-admiral", wrapper.HasAdmiralHandler)
	e.GET("/bot/has-engineer", wrapper.HasEngineerHandler)
	e.GET("/bot/has-geologist", wrapper.HasGeologistHandler)
	e.GET("/bot/has-technocrat", wrapper.HasTechnocratHandler)
	e.POST("/bot/send-message", wrapper.SendMessageHandler)
	e.GET("/bot/fleets", wrapper.GetFleetsHandler)
	e.GET("/bot/fleets/slots", wrapper.GetSlotsHandler)
	e.POST("/bot/fleets/:fleetID/cancel", wrapper.CancelFleetHandler)
	e.GET("/bot/espionage-report/:msgid", wrapper.GetEspionageReportHandler)
	e.GET("/bot/espionage-report/:galaxy/:system/:position", wrapper.GetEspionageReportForHandler)
	e.GET("/bot/espionage-report", wrapper.GetEspionageReportMessagesHandler)
	e.POST("/bot/delete-report/:messageID", wrapper.DeleteMessageHandler)
	e.POST("/bot/delete-all-espionage-reports", wrapper.DeleteEspionageMessagesHandler)
	e.POST("/bot/delete-all-reports/:tabIndex", wrapper.DeleteMessagesFromTabHandler)
	e.GET("/bot/attacks", wrapper.GetAttacksHandler)
	e.GET("/bot/get-auction", wrapper.GetAuctionHandler)
	e.POST("/bot/do-auction", wrapper.DoAuctionHandler)
	e.GET("/bot/galaxy-infos/:galaxy/:system", wrapper.GalaxyInfosHandler)
	e.GET("/bot/get-research", wrapper.GetResearchHandler)
	e.GET("/bot/buy-offer-of-the-day", wrapper.BuyOfferOfTheDayHandler)
	e.GET("/bot/price/:ogameID/:nbr", wrapper.GetPriceHandler)
	e.GET("/bot/requirements/:ogameID", wrapper.GetRequirementsHandler)
	e.GET("/bot/moons", wrapper.GetMoonsHandler)
	e.GET("/bot/moons/:moonID", wrapper.GetMoonHandler)
	e.GET("/bot/moons/:galaxy/:system/:position", wrapper.GetMoonByCoordHandler)
	e.GET("/bot/celestials/:celestialID/items", wrapper.GetCelestialItemsHandler)
	e.GET("/bot/celestials/:celestialID/items/:itemRef/activate", wrapper.ActivateCelestialItemHandler)
	e.GET("/bot/celestials/:celestialID/techs", wrapper.TechsHandler)
	e.GET("/bot/celestials/:celestialID/abandon", wrapper.CelestialAbandonHandler)
	e.GET("/bot/planets", wrapper.GetPlanetsHandler)
	e.GET("/bot/planets/:planetID", wrapper.GetPlanetHandler)
	e.GET("/bot/planets/:planetID/is-under-attack", wrapper.IsUnderAttackByIDHandler)
	e.GET("/bot/planets/:galaxy/:system/:position", wrapper.GetPlanetByCoordHandler)
	e.GET("/bot/planets/:planetID/resources-details", wrapper.GetResourcesDetailsHandler)
	e.GET("/bot/planets/:planetID/resource-settings", wrapper.GetResourceSettingsHandler)
	e.POST("/bot/planets/:planetID/resource-settings", wrapper.SetResourceSettingsHandler)
	e.GET("/bot/planets/:planetID/resources-buildings", wrapper.GetResourcesBuildingsHandler)
	e.GET("/bot/planets/:planetID/lifeform-buildings", wrapper.GetLfBuildingsHandler)
	e.GET("/bot/planets/:planetID/lifeform-techs", wrapper.GetLfResearchHandler)
	e.GET("/bot/planets/:planetID/defence", wrapper.GetDefenseHandler)
	e.GET("/bot/planets/:planetID/ships", wrapper.GetShipsHandler)
	e.GET("/bot/planets/:planetID/facilities", wrapper.GetFacilitiesHandler)
	e.POST("/bot/planets/:planetID/build/:ogameID/:nbr", wrapper.BuildHandler)
	e.POST("/bot/planets/:planetID/build/cancelable/:ogameID", wrapper.BuildCancelableHandler)
	e.POST("/bot/planets/:planetID/build/production/:ogameID/:nbr", wrapper.BuildProductionHandler)
	e.POST("/bot/planets/:planetID/build/building/:ogameID", wrapper.BuildBuildingHandler)
	e.POST("/bot/planets/:planetID/build/technology/:ogameID", wrapper.BuildTechnologyHandler)
	e.POST("/bot/planets/:planetID/build/defence/:ogameID/:nbr", wrapper.BuildDefenseHandler)
	e.POST("/bot/planets/:planetID/build/ships/:ogameID/:nbr", wrapper.BuildShipsHandler)
	e.POST("/bot/planets/:planetID/teardown/:ogameID", wrapper.TeardownHandler)
	e.GET("/bot/planets/:planetID/production", wrapper.GetProductionHandler)
	e.GET("/bot/planets/:planetID/constructions", wrapper.ConstructionsBeingBuiltHandler)
	e.POST("/bot/planets/:planetID/cancel-building", wrapper.CancelBuildingHandler)
	e.POST("/bot/planets/:planetID/cancel-research", wrapper.CancelResearchHandler)
	e.GET("/bot/planets/:planetID/resources", wrapper.GetResourcesHandler)
	e.POST("/bot/planets/:planetID/check-fleet", wrapper.CheckFleetHandler)
	e.POST("/bot/planets/:planetID/send-fleet", wrapper.SendFleetHandler)
	e.POST("/bot/planets/:planetID/send-discovery", wrapper.SendDiscoveryHandler)
	e.POST("/bot/planets/:planetID/send-ipm", wrapper.SendIPMHandler)
	e.GET("/bot/moons/:moonID/phalanx/:galaxy/:system/:position", wrapper.PhalanxHandler)
	e.POST("/bot/moons/:moonID/jump-gate", wrapper.JumpGateHandler)
	e.GET("/game/allianceInfo.php", wrapper.GetAlliancePageContentHandler) // Example: //game/allianceInfo.php?allianceId=500127

	// Get/Post Page Content
	// Jeu : onglet /jeu et relais /game/index.php avec la session du robot (aucune seconde connexion).
	jeuNav := jeu.New(func() jeu.Bot {
		if b := comptes.Bot(); b != nil {
			return b
		}
		return nil
	})
	jeuNav.Routes(e)

	// For AntiGame plugin
	// Static content
	e.GET("/cdn/*", wrapper.GetStaticHandler)
	e.GET("/assets/css/*", wrapper.GetStaticHandler)
	e.GET("/headerCache/*", wrapper.GetStaticHandler)
	e.GET("/favicon.ico", wrapper.GetStaticHandler)
	e.GET("/game/sw.js", wrapper.GetStaticHandler)

	// JSON API
	/*
		/api/serverData.xml
		/api/localization.xml
		/api/players.xml
		/api/universe.xml
	*/
	e.GET("/api/*", wrapper.GetStaticHandler)
	e.HEAD("/api/*", wrapper.GetStaticHEADHandler) // AntiGame uses this to check if the cached XML files need to be refreshed

	if enableTLS {
		log.Println("Enable TLS Support")
		return e.StartTLS(host+":"+strconv.Itoa(port), tlsCertFile, tlsKeyFile)
	}
	log.Println("Disable TLS Support")
	return e.Start(host + ":" + strconv.Itoa(port))
}

// jeuSommeil donne au gardien du sommeil l'heure du serveur et les flottes (lecture seule).
type jeuSommeil struct{ bot *wrapper.OGame }

func (j jeuSommeil) HeureServeur() (time.Time, error) { return j.bot.ServerTime() }
func (j jeuSommeil) Flottes() ([]ogame.Fleet, error) {
	f, _, err := j.bot.GetFleets()
	return f, err
}

// heureDeParis règle l'heure locale du programme sur Paris. Le conteneur est en UTC : sans cela,
// l'heure écrite au début de chaque ligne du journal avait une heure de retard (deux en été).
func heureDeParis() {
	if lieu, err := time.LoadLocation("Europe/Paris"); err == nil {
		time.Local = lieu
	}
}
