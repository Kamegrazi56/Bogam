package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/alaingilbert/ogame/pkg/compte"
	"github.com/alaingilbert/ogame/pkg/wrapper"
)

// Plusieurs attaques peuvent avoir lieu à la même seconde.
type suiviCombats struct {
	Depuis int64
	Vus    map[int64]bool
}

type signalerCombat func(context.Context, string) error

func surveillerCombats(ctx context.Context, jeu func() *wrapper.OGame, repos func() bool, envoyer signalerCombat) {
	debut := time.Now().Unix()
	ticker := time.NewTicker(2 * time.Minute)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if b := jeu(); b != nil && !repos() && b.IsLoggedIn() {
			if cle := b.AccountKey(); cle != "" {
				fichier := filepath.Join(compte.DossierDonnees(), "combats-"+base64.RawURLEncoding.EncodeToString([]byte(cle))+".json")
				err := traiterCombats(ctx, fichier, debut, b.Location(), func(depuis int64) ([]wrapper.AttaqueSubie, error) {
					a, err := b.AttaquesSubies(cle, depuis)
					if jeu() != b || b.AccountKey() != cle {
						return nil, context.Canceled
					}
					return a, err
				}, envoyer)
				if err != nil && ctx.Err() == nil {
					log.Print("Discord : suivi des combats interrompu, nouvel essai dans deux minutes.")
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func traiterCombats(ctx context.Context, fichier string, debut int64, zone *time.Location, lire func(int64) ([]wrapper.AttaqueSubie, error), envoyer signalerCombat) error {
	suivi := suiviCombats{Depuis: debut, Vus: map[int64]bool{}}
	data, err := os.ReadFile(fichier)
	if err == nil {
		if err = json.Unmarshal(data, &suivi); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	sauver := func() error {
		data, err := json.Marshal(suivi)
		if err != nil {
			return err
		}
		if err = os.WriteFile(fichier+".tmp", data, 0600); err != nil {
			return err
		}
		return os.Rename(fichier+".tmp", fichier)
	}
	// Au premier démarrage, ignorer l'historique déjà présent.
	if os.IsNotExist(err) {
		if err := sauver(); err != nil {
			return err
		}
	}
	attaques, err := lire(suivi.Depuis)
	if err != nil {
		return err
	}
	sort.SliceStable(attaques, func(i, j int) bool { return attaques[i].Date.Before(attaques[j].Date) })
	if zone == nil {
		zone = time.Local
	}
	for _, a := range attaques {
		ts := a.Date.Unix()
		if ts < suivi.Depuis || ts == suivi.Depuis && suivi.Vus[a.ID] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		cible := "planète"
		if a.Lune {
			cible = "lune"
		}
		texte := fmt.Sprintf("%s · %s [%s] attaquée par %s.", a.Date.In(zone).Format("02/01 à 15:04:05"), cible, a.Coord, strings.Join(a.Attaquants, ", "))
		if err := envoyer(ctx, texte); err != nil {
			return err
		}
		if ts > suivi.Depuis || suivi.Vus == nil {
			suivi = suiviCombats{Depuis: ts, Vus: map[int64]bool{}}
		}
		suivi.Vus[a.ID] = true
		if err := sauver(); err != nil {
			return err
		}
	}
	return nil
}
