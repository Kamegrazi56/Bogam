package reglage

import (
	"fmt"
	"time"

	"github.com/alaingilbert/ogame/pkg/defenses"
	projetOrion "github.com/alaingilbert/ogame/pkg/orion"
	"github.com/alaingilbert/ogame/pkg/semaine"
)

// Catalogue liste les tâches du robot réglables depuis l'onglet. Chaque tâche a un
// interrupteur « Actif » (ajouté automatiquement, désactivé par défaut).
//
// Une tâche passe à Disponible: true, avec ses Champs, quand le robot sait vraiment
// l'exécuter (une sous-tâche par tâche). Tant que Disponible est faux, l'interrupteur
// s'enregistre mais le robot ne fait rien : la page le dit clairement.
func Catalogue() []Section {
	zero := 0
	return []Section{
		{Cle: "sommeil", Titre: "Sommeil", Description: "Heures où le robot est éveillé, jour par jour, sur une grille de la semaine ; le reste du temps il ne fait rien. Les heures sont celles du serveur de jeu.", Disponible: true, Champs: sommeil(), Verifier: verifierSommeil},
		{Cle: "batiments", Titre: "Construction des bâtiments", Description: "Mines et bâtiments, montés un par un jusqu'aux niveaux maximum choisis. Dépense de vraies ressources. Mettre 0 pour ne pas construire un bâtiment.", Disponible: true, Champs: batiments()},
		{Cle: "centre_controle", Titre: "Centre de contrôle (Scanner d'IA)", Description: "Les 7 bâtiments de l'onglet « Centre de contrôle » de la page Scanner d'IA, développés planète par planète jusqu'aux niveaux maximum choisis (le moins cher d'abord, un seul lancement à la fois par planète). Les échanges entre planètes utilisent le réglage et les emplacements de flotte de Bâtiments. Mettre 0 pour ne pas développer un bâtiment.", Disponible: true, Champs: centreControle()},
		{Cle: "orion", Titre: "Projet Orion", Description: "Gère les livraisons, Défense JcE et Embuscade de pirates JcJ, puis récupère les récompenses. Utilise les conversions de lithium existantes. La réserve de lithium s’applique aux scans et aux retraits.", Disponible: true, Champs: orion(), Verifier: verifierPauseOrion},
		{Cle: "recherches", Titre: "Recherches", Description: "Recherches lancées une par une jusqu'aux niveaux maximum choisis, sur la planète choisie (sinon celle au plus gros laboratoire). Dépense de vraies ressources. Mettre 0 pour ne pas lancer une recherche.", Disponible: true, Champs: recherches()},
		{Cle: "banque", Titre: "Banque (flotte de lune en lune)", Description: "La « banque » est votre flotte qui vole de lune en lune en mission Stationner : en vol entre deux lunes, un autre joueur ne peut pas la trouver. À l’escale, elle attend les rapatriements en cours. Elle peut compléter une construction sur la planète liée à sa lune, en priorité pour Construire, puis Bâtiments et le Centre de contrôle. Elle envoie au plus le montant manquant si le coût peut être couvert et si elle peut repartir avec le reste. Un planning jour par jour dit à quelles heures la flotte a le droit d'être posée ; le robot choisit des vols qui arrivent dans ces heures. Dépense du carburant à chaque vol. Rien ne part tant que deux lunes, un type de vaisseau et une heure du planning ne sont pas choisis. Pour que des ressources arrivent avec la banque, deux fonctions existent, indépendantes : « Rapatrier vers la banque » dans la tâche Cargos, ou le « Rapatriement » de cette rubrique (mêmes seuils pour toutes les planètes, envoi vers la planète liée à la lune d'arrivée puis transfert vers la lune avant la pose).", Disponible: true, Champs: banque(), Verifier: verifierArretBanque},
		{Cle: "defense", Titre: "Défense contre les attaques", Description: "Surveille les attaques qui arrivent (liste des événements du jeu, lecture seule) et écrit une alerte dans le journal. Si une planète ou lune de repli est choisie, envoie aussi la flotte de la planète ou lune visée « Stationner » vers ce repli, avec ou sans ressources : dépense du carburant. Pas de son d'alarme, pas d'espionnage ni de message à l'attaquant, pas de missiles d'interception. Rien ne part tant que la destination de repli n'est pas choisie.", Disponible: true, Champs: defense()},
		{Cle: "slots", Titre: "Slots", Description: "Limites de flotte par fonction", Champs: plafondsSlots()},
		{Cle: "expeditions", Titre: "Expéditions", Description: "Envoyez des flottes vers la position 16 depuis vos planètes ou lunes.", Disponible: true, Champs: expeditions()},
		{Cle: "cargos", Titre: "Cargos et rapatriement", Description: "Construisez des transporteurs et regroupez vos ressources sur une planète ou une lune.", Disponible: true, Champs: cargos()},
		{Cle: defenses.Section, Titre: "Construction des défenses", Description: "Objectifs communs à toutes vos planètes et objectifs distincts pour toutes vos lunes. Le robot construit ce qui manque, y compris après une attaque, en comptant les défenses déjà en production. Les objectifs sont conservés après redémarrage. 0 = aucune construction pour ce type, sans supprimer les défenses existantes. Dépense les ressources disponibles sur place. Respecte sommeil et pause. Les missiles sont réservés aux planètes et limités par le silo ; chaque bouclier est limité à un exemplaire.", Disponible: true, Champs: constructionDefenses()},
		{Cle: "vaisseaux", Titre: "Vaisseaux par planète", Description: "Maintenez le nombre de vaisseaux souhaité sur vos planètes.", Disponible: true, Champs: vaisseaux()},
		{Cle: "marche", Titre: "Marchand · Marché aux ressources", Description: "Renvoyez les marchands sélectionnés pour une unité au maximum.", Disponible: true, Champs: []Champ{
			{Cle: "metal", Libelle: "Métal", Type: Booleen, Defaut: false},
			{Cle: "cristal", Libelle: "Cristal", Type: Booleen, Defaut: false},
			{Cle: "deuterium", Libelle: "Deutérium", Type: Booleen, Defaut: false},
		}},
		{Cle: "import_export", Titre: "Marchand · Import/Export", Description: "Échangez des ressources contre l’objet du jour.", Disponible: true, Champs: []Champ{
			{Cle: "prix_max", Libelle: "Prix maximal", Type: Entier, Defaut: 0, Min: &zero, Aide: "En points de valeur du marchand. 0 accepte le prix du jour sans plafond."},
		}},
		{Cle: "ferraillage", Titre: "Ferraillage automatique", Description: "Recyclez les vaisseaux en excédent chez le Ferrailleur.", Disponible: true, Champs: ferraillage()},
		{Cle: "debris", Titre: "Récolte des champs de débris", Description: "Récoltez les débris de vos planètes et ceux de l’espace profond.", Disponible: true, Champs: debris()},
		{Cle: "farm", Titre: "Farm (attaques de ressources)", Description: "Espionnez les planètes inactives et pillez celles sans défense selon vos seuils.", Disponible: true, Champs: farm()},
		{Cle: "colonisation", Titre: "Colonisation", Description: "Envoie un vaisseau de colonisation vers une position libre des zones choisies quand le compte peut avoir une planète de plus (selon l'Astrophysique). Utilise les vaisseaux de colonisation déjà présents sur la planète de départ : le robot n'en construit pas et n'abandonne jamais de planète. Dépense de vrais vaisseaux. Rien ne part tant que la planète de départ et les zones ne sont pas choisies.", Disponible: true, Champs: colonisation()},
		{Cle: "decouverte", Titre: "Découverte", Description: "Envoie des vaisseaux « Rechercher des formes de vie » (pour gagner des artefacts) depuis la planète de départ, système par système, du plus proche au plus lointain. Un seul vaisseau part par position (le jeu ne laisse pas choisir), et le jeu bloque ensuite la même position plusieurs jours. Dépense de vraies ressources. Rien ne part tant que la planète de départ n'est pas choisie.", Disponible: true, Champs: decouverte()},
		{Cle: "formes_de_vie", Titre: "Formes de vie", Description: "Bâtiments et recherches des formes de vie, montés un par un jusqu'aux niveaux maximum choisis, sur les planètes qui ont une forme de vie. Dépense de vraies ressources. Mettre 0 pour ne pas lancer un bâtiment ou une recherche.", Disponible: true, Champs: formesDeVie()},
	}
}

func plafondsSlots() []Champ {
	zero, un := 0, 1
	var champs []Champ
	for _, f := range []struct{ cle, nom string }{
		{"expeditions", "Expéditions"}, {"cargos", "Cargos"}, {"vaisseaux", "Vaisseaux · stationnement"},
		{"debris", "Récolte de débris"}, {"espionnage", "Farm · espionnage"},
		{"colonisation", "Colonisation"}, {"banque", "Banque · stationnement"}, {"rapatriement", "Rapatriement vers la banque"},
		{"defense", "Défense · repli"}, {"construire", "Construire · transports et escales"}, {"batiments", "Bâtiments · transports"}, {"recherches", "Recherches · transports"},
	} {
		champs = append(champs, Champ{Cle: f.cle, Libelle: f.nom, Type: Entier, Defaut: 0, Min: &zero, Aide: "Nombre maximal de vols simultanés. 0 conserve la capacité disponible dans le jeu."})
	}
	return append(champs, Champ{Cle: "orion", Libelle: "Orion · missions", Type: Entier, Defaut: 1, Min: &zero, Max: &un, Aide: "1 utilise les places disponibles selon la limite de découverte d’anomalies du jeu. 0 suspend les nouveaux départs."})
}

// decouverte : réglages de la tâche « Découverte ». Les clés doivent rester les mêmes que celles
// de pkg/decouverte (un test le vérifie).
func decouverte() []Champ {
	un, jour, vingt, cent := 1, 1440, 20, 100
	return []Champ{
		{Cle: "origine", Libelle: "Planète de départ", Aide: "Coordonnées G:S:P de la planète d'où partent les vaisseaux, par exemple 3:333:15. La galaxie parcourue est celle de cette planète. Vide = rien n'est envoyé.", Type: Texte, Defaut: "", LongMax: 20, Position: PosPlanete},
		{Cle: "max_slots", Libelle: "Découvertes en vol au maximum", Aide: "Nombre de découvertes (donc d'emplacements de flotte) utilisées en même temps.", Type: Entier, Defaut: 3, Min: &un, Max: &vingt},
		{Cle: "slots_libres", Libelle: "Places de flotte à laisser libres", Aide: "Le robot ne prend jamais ces emplacements, pour garder de la place aux autres flottes.", Type: Entier, Defaut: 1, Min: &zero, Max: &vingt},
		{Cle: "max_echecs", Libelle: "Refus du jeu avant d'arrêter le passage", Aide: "Après ce nombre d'envois refusés par le jeu, le robot s'arrête jusqu'au prochain contrôle.", Type: Entier, Defaut: 5, Min: &un, Max: &cent},
		{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt", Aide: "Délai minimum entre deux passages quand il n'y a rien à envoyer.", Type: Entier, Defaut: 30, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "intervalle_max", Libelle: "Contrôle au plus tard", Aide: "Délai maximum entre deux passages : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 60, Min: &un, Max: &jour, Duree: DureeMinutes},
	}
}

// farm : réglages de la tâche « Farm (attaques de ressources) ». Les clés doivent rester les mêmes
// que celles de pkg/farm (un test le vérifie).
func farm() []Champ {
	un, jour, vingt, cinquante, cinqcents, mille, gros, rang, cargos := 1, 1440, 20, 50, 500, 1000, 2000000000, 100000, 100000
	dix, cent := 10, 100
	semaine := 7 * 1440
	return []Champ{
		{Cle: "origine", Libelle: "Planète de départ", Aide: "Coordonnées G:S:P de la planète d'où partent les sondes et les cargos, par exemple 3:333:15. Vide = rien n'est envoyé.", Type: Texte, Defaut: "", LongMax: 20, Position: PosPlanete},
		{Cle: "portee", Libelle: "Portée du scan", Aide: "Une ou plusieurs plages de systèmes séparées par « ; », au format galaxie:début-fin, par exemple 2:360-420 ; 3:100-120. Un seul système : 2:360. Vide = rien n'est envoyé.", Type: Texte, Defaut: "", LongMax: 500},
		{Cle: "exclure", Libelle: "À ne pas toucher", Aide: "Systèmes (G:S) ou planètes (G:S:P) à ne jamais viser, séparés par des virgules, par exemple 3:3 , 3:3:3.", Type: Texte, Defaut: "", LongMax: 500, Position: PosListePlanetes},
		{Cle: "sondes", Libelle: "Sondes par espionnage", Aide: "Nombre de sondes envoyées sur chaque cible. Si le rapport est incomplet, le robot recommence avec 3 fois puis 9 fois plus de sondes.", Type: Entier, Defaut: 10, Min: &un, Max: &mille},
		{Cle: "cibles_par_passage", Libelle: "Cibles espionnées par passage", Aide: "Nombre maximum de cibles espionnées à chaque passage, avant de passer aux attaques.", Type: Entier, Defaut: 30, Min: &un, Max: &cinqcents},
		{Cle: "garder_rapport", Libelle: "Validité d'un rapport", Aide: "Un rapport plus vieux n'est plus utilisé : la cible est espionnée de nouveau.", Type: Entier, Defaut: 180, Min: &un, Max: &semaine, Duree: DureeMinutes},
		{Cle: "ressources_min", Libelle: "Ressources minimum du butin", Aide: "Une cible n'est attaquée que si son butin (métal + cristal + deutérium) dépasse ce nombre.", Type: Entier, Defaut: 1000000, Min: &zero, Max: &gros},
		{Cle: "rang_max", Libelle: "Rang maximal du joueur", Aide: "Les joueurs classés au-delà de ce rang ne sont pas visés (le rang 1 est le meilleur). 0 = sans limite.", Type: Entier, Defaut: 500, Min: &zero, Max: &rang},
		{Cle: "duree_vol_max", Libelle: "Durée de vol maximum (0 = sans limite)", Aide: "Une cible trop loin pour cette durée n'est pas attaquée.", Type: Entier, Defaut: 120, Min: &zero, Max: &jour, Duree: DureeMinutes},
		{Cle: "vitesse", Libelle: "Vitesse des cargos (%)", Aide: "10 à 100, par pas de 10.", Type: Entier, Defaut: 100, Min: &dix, Max: &cent},
		{Cle: "grands_cargos", Libelle: "Attaquer avec des grands transporteurs", Aide: "Oui : grands transporteurs. Non : petits transporteurs.", Type: Booleen, Defaut: true},
		{Cle: "cargos_garder", Libelle: "Cargos à garder sur la planète", Aide: "Nombre de cargos que le robot n'envoie jamais.", Type: Entier, Defaut: 0, Min: &zero, Max: &cargos},
		{Cle: "cargos_min", Libelle: "Cargos minimum par attaque", Aide: "Si la planète n'a pas assez de cargos pour tout le butin, elle en envoie quand même ce qu'elle a, à condition d'en avoir au moins ce nombre.", Type: Entier, Defaut: 25, Min: &un, Max: &cargos},
		{Cle: "surplus", Libelle: "Cargos en plus (%)", Aide: "Marge ajoutée au nombre de cargos nécessaire pour porter le butin.", Type: Entier, Defaut: 10, Min: &zero, Max: &cent},
		{Cle: "max_slots", Libelle: "Attaques en vol au maximum", Aide: "Nombre maximum d'attaques de cette tâche en vol en même temps (aller et retour).", Type: Entier, Defaut: 18, Min: &un, Max: &cinquante},
		{Cle: "slots_libres", Libelle: "Places de flotte à laisser libres", Aide: "Le robot ne prend jamais ces emplacements, pour garder de la place aux autres flottes.", Type: Entier, Defaut: 1, Min: &zero, Max: &vingt},
		{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt", Aide: "Délai minimum entre deux passages quand il n'y a rien à faire.", Type: Entier, Defaut: 30, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "intervalle_max", Libelle: "Contrôle au plus tard", Aide: "Délai maximum entre deux passages : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 60, Min: &un, Max: &jour, Duree: DureeMinutes},
	}
}

// debris : réglages de la tâche « Récolte des champs de débris ». Les clés doivent rester les mêmes
// que celles de pkg/debris (un test le vérifie).
func debris() []Champ {
	un, jour, vingt, enorme := 1, 1440, 20, 2000000000
	return []Champ{
		{Cle: "champs_propres", Libelle: "Récolter les champs de débris de mes planètes", Aide: "Oui : des recycleurs partent vers le champ de débris de chaque planète du compte (depuis la lune si elle en a, sinon la planète).", Type: Booleen, Defaut: true},
		{Cle: "espace_profond", Libelle: "Récolter l'espace profond", Aide: "Oui : des éclaireurs partent vers le champ de débris des expéditions (position 16) des systèmes où vous avez une planète.", Type: Booleen, Defaut: true},
		{Cle: "min_propres", Libelle: "Ressources minimum d'un champ de débris de planète", Aide: "Un champ n'est récolté que si métal + cristal + deutérium atteint ce nombre.", Type: Entier, Defaut: 300, Min: &zero, Max: &enorme},
		{Cle: "min_espace_profond", Libelle: "Ressources minimum de l'espace profond", Aide: "Le champ de l'espace profond n'est récolté que si métal + cristal + deutérium atteint ce nombre.", Type: Entier, Defaut: 50000, Min: &zero, Max: &enorme},
		{Cle: "slots_libres", Libelle: "Places de flotte à laisser libres", Aide: "Le robot ne prend jamais ces emplacements, pour garder de la place aux autres flottes.", Type: Entier, Defaut: 1, Min: &zero, Max: &vingt},
		{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt", Aide: "Délai minimum entre deux passages.", Type: Entier, Defaut: 30, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "intervalle_max", Libelle: "Contrôle au plus tard", Aide: "Délai maximum entre deux passages : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 60, Min: &un, Max: &jour, Duree: DureeMinutes},
	}
}

// colonisation : réglages de la tâche « Colonisation ». Les clés doivent rester les mêmes que celles
// de pkg/colonisation (un test le vérifie).
func colonisation() []Champ {
	un, jour, vingt, quinze, cases, tmin, tmax := 1, 1440, 20, 15, 5000, -300, 300
	return []Champ{
		{Cle: "origine", Libelle: "Planète de départ", Aide: "Coordonnées G:S:P de la planète d'où part le vaisseau de colonisation, par exemple 3:333:15. Vide = rien n'est envoyé.", Type: Texte, Defaut: "", LongMax: 20, Position: PosPlanete},
		{Cle: "cibles", Libelle: "Zones à coloniser", Aide: "Une ou plusieurs zones séparées par « ; », au format galaxie:systèmes:positions:nombre de planètes voulues dans la zone, par exemple 3:150-350:15:2 ; 1:123:7-9:1. Systèmes et positions : un nombre ou une plage. Vide = rien n'est envoyé.", Type: Texte, Defaut: "", LongMax: 500},
		{Cle: "planetes_libres", Libelle: "Planètes à laisser libres", Aide: "Nombre d'emplacements de planète que le robot ne prend jamais.", Type: Entier, Defaut: 0, Min: &zero, Max: &quinze},
		{Cle: "slots_libres", Libelle: "Places de flotte à laisser libres", Aide: "Le robot ne prend jamais ces emplacements, pour garder de la place aux autres flottes.", Type: Entier, Defaut: 1, Min: &zero, Max: &vingt},
		{Cle: "position_aleatoire", Libelle: "Choisir la position au hasard", Aide: "Oui : position au hasard parmi celles des zones. Non : la plus proche de la planète de départ d'abord.", Type: Booleen, Defaut: true},
		{Cle: "cases_min", Libelle: "Cases minimum d'une planète qui compte", Aide: "Seules les planètes ayant au moins ce nombre de cases comptent dans le nombre voulu d'une zone. Rien n'est abandonné.", Type: Entier, Defaut: 0, Min: &zero, Max: &cases},
		{Cle: "temp_min", Libelle: "Température maximale minimum (°C)", Aide: "Seules les planètes dont la température maximale est au moins celle-ci comptent dans une zone.", Type: Entier, Defaut: -130, Min: &tmin, Max: &tmax},
		{Cle: "temp_max", Libelle: "Température maximale maximum (°C)", Aide: "Seules les planètes dont la température maximale est au plus celle-ci comptent dans une zone.", Type: Entier, Defaut: 260, Min: &tmin, Max: &tmax},
		{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt", Aide: "Délai minimum entre deux passages quand il n'y a rien à envoyer.", Type: Entier, Defaut: 30, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "intervalle_max", Libelle: "Contrôle au plus tard", Aide: "Délai maximum entre deux passages : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 60, Min: &un, Max: &jour, Duree: DureeMinutes},
	}
}

// defense : réglages de la tâche « Défense contre les attaques ». Les clés doivent rester les mêmes
// que celles de pkg/defense (un test le vérifie).
func defense() []Champ {
	un, heure := 1, 60
	return []Champ{
		{Cle: "surveiller_sommeil", Libelle: "Surveiller aussi pendant le sommeil", Aide: "Oui : le robot surveille et met la flotte à l'abri même pendant ses heures de sommeil (c'est là qu'on est le plus exposé). Non : il ne fait rien quand il dort.", Type: Booleen, Defaut: true},
		{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt", Aide: "Délai minimum entre deux lectures de la liste des événements.", Type: Entier, Defaut: 2, Min: &un, Max: &heure, Duree: DureeMinutes},
		{Cle: "intervalle_max", Libelle: "Contrôle au plus tard", Aide: "Délai maximum entre deux lectures : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 10, Min: &un, Max: &heure, Duree: DureeMinutes},
		{Cle: "ignorer_sondes", Libelle: "Ignorer les sondes d'espionnage", Aide: "Oui : un espionnage ou une attaque faite seulement de sondes ne déclenche ni alerte ni repli.", Type: Booleen, Defaut: true},
		{Cle: "liste_blanche", Libelle: "Liste blanche (numéros de joueur)", Aide: "Numéros de joueur à ne jamais considérer comme attaquants (amis, alliés), séparés par des virgules. Le numéro s'affiche dans l'alerte du journal. Vide = personne.", Type: Texte, Defaut: "", LongMax: 500},
		{Cle: "alarme", Libelle: "Alarme dans le journal", Aide: "Oui : une attaque écrit une ligne « ALERTE !!! » dans le journal et s'affiche dans l'état de la tâche. Il n'y a pas de son.", Type: Booleen, Defaut: true},
		{Cle: "destination", Libelle: "Planète ou lune de repli", Aide: "Où envoyer la flotte attaquée (mission Stationner) : une de vos planètes ou lunes, par exemple 3:190:15 pour une planète, 3:190:15 lune pour une lune. Vide = aucune flotte n'est envoyée (alerte seulement). Choisir un endroit qui n'est pas attaqué.", Type: Texte, Defaut: "", LongMax: 20, Position: PosCelesteSuffixe},
		{Cle: "ressources", Libelle: "Emporter aussi les ressources", Aide: "Oui : la flotte emporte les ressources de la planète ou lune (deutérium, cristal, métal) dans la limite de sa capacité.", Type: Booleen, Defaut: true},
	}
}

// banque : réglages de la tâche « Banque ». Les clés doivent rester les mêmes que celles de
// pkg/banque (un test le vérifie). Une case à cocher par type de vaisseau : « vaisseau_<identifiant> ».
func verifierArretBanque(v map[string]any) error {
	date, _ := v["arret_quai"].(string)
	if date == "" {
		return nil
	}
	cible, err := time.Parse("2006-01-02T15:04", date)
	if err != nil || cible.Format("2006-01-02T15:04") != date {
		return fmt.Errorf("« Arrêt à quai » demande une date et une heure valides")
	}
	sem, err := semaine.Lire(fmt.Sprint(v["semaine"]))
	if err != nil || !sem.Contient(cible) || !sem.Contient(cible.Add(time.Minute)) {
		return fmt.Errorf("« Arrêt à quai » doit tomber dans une plage autorisée du planning Banque, avec au moins une minute de marge à la fin")
	}
	return nil
}

func banque() []Champ {
	un, heure, heureS, jourMin, vingt, enorme := 1, 60, 3600, 1440, 20, 2000000000
	champs := []Champ{
		{Cle: "arret_quai", Libelle: "Arrêt à quai", Type: Texte, Defaut: "", LongMax: 16, Aide: "Heure du serveur OGame, dans une plage autorisée du planning Banque. Effacez la date pour annuler. Une date dépassée provoque l’arrêt dès que la banque est détectée à quai."},
		{Cle: "vol_designe", Libelle: "Flotte banque en vol", Type: Entier, Defaut: 0, Min: &zero},
		{Cle: "empreinte_vaisseau", Libelle: "Vaisseau repère", Type: Entier, Defaut: 0, Min: &zero},
		{Cle: "empreinte_quantite", Libelle: "Utiliser une quantité minimale", Aide: "Décochez pour reconnaître la banque dès qu’un vaisseau repère est présent.", Type: Booleen, Defaut: false},
		{Cle: "empreinte_minimum", Libelle: "Quantité minimale de vaisseaux repères", Type: Entier, Defaut: 1, Min: &un},

		{Cle: "lunes", Libelle: "Lunes du trajet", Aide: "Cochez au moins deux de vos lunes : la banque vole de l'une à l'autre (jamais vers une planète). La liste vient du scan de vos planètes (bouton « Scanner mes planètes » en haut de la page) ; sans scan, écrivez les coordonnées G:S:P de la lune. Rien de coché = rien ne part.", Type: Texte, Defaut: "", LongMax: 500, Position: PosCasesLunes},
	}
	for _, v := range naviresExpeditions() {
		champs = append(champs, Champ{Cle: v.Cle, Libelle: v.Libelle, Aide: "Coché : tous les " + v.Libelle + " posés sur une lune du trajet partent avec la banque. Non coché : ils restent sur place.", Type: Booleen, Defaut: false})
	}
	return append(champs, []Champ{
		{Cle: "semaine", Libelle: "Heures où la flotte peut être à quai", Aide: "Cliquez-glissez pour allumer ou éteindre des heures (au quart d'heure), ou tapez les plages à droite de chaque jour. Les cases allumées sont les heures où la flotte a le droit d'être posée sur une lune (donc visible) ; le reste du temps elle doit être en vol. Le robot choisit la lune d'arrivée et la vitesse pour que le vol se termine dans une heure allumée ; si aucun vol ne convient, il attend le prochain créneau. Seules les heures d'éveil du planning Sommeil peuvent être allumées (les autres sont grisées ; si la tâche Sommeil est éteinte, toutes les heures sont modifiables). Aucune heure allumée : rien ne part. Heure du serveur de jeu.", Type: Texte, Defaut: "", LongMax: 4000, Position: PosSemaine},
		{Cle: "agir_sommeil", Libelle: "Continuer pendant le sommeil du robot", Aide: "Oui : la banque est renvoyée même pendant les heures de sommeil (c'est là qu'une flotte posée est la plus exposée). Non : elle reste posée tant que le robot dort. La commande /pause arrête toujours la banque. Vaut aussi pour le rapatriement.", Type: Booleen, Defaut: true},
		{Cle: "rapat_actif", Libelle: "Rapatrier les ressources vers la banque", Aide: "Oui : quand une planète a plus de ressources que les seuils réglés ci-dessous, ses grands transporteurs les envoient vers la planète liée à la lune où la banque arrive (mission Transporter), puis quelques minutes avant la pose de la banque les cargos de cette planète les portent sur la lune. Fonction indépendante de « Rapatrier vers la banque » de la tâche Cargos : n'allumez pas les deux. Dépense du carburant et de vrais vaisseaux en vol. Rien ne part tant qu'aucun seuil n'est réglé. Il faut aussi l'interrupteur « Actif » de la Banque et les lunes du trajet.", Type: Booleen, Defaut: false},
		{Cle: "rapat_seuil_metal", Libelle: "Seuil de métal (toutes les planètes)", Aide: "Le même seuil pour toutes vos planètes (jamais les lunes). Si le métal d'une planète dépasse ce nombre, elle envoie ses ressources vers la banque : tout ce que ses grands transporteurs peuvent porter, deutérium d'abord, puis cristal, puis métal. 0 = le métal ne déclenche rien.", Type: Entier, Defaut: 0, Min: &zero, Max: &enorme},
		{Cle: "rapat_seuil_cristal", Libelle: "Seuil de cristal (toutes les planètes)", Aide: "Le même seuil pour toutes vos planètes. Si le cristal d'une planète dépasse ce nombre, elle envoie ses ressources vers la banque. 0 = le cristal ne déclenche rien.", Type: Entier, Defaut: 0, Min: &zero, Max: &enorme},
		{Cle: "rapat_seuil_deuterium", Libelle: "Seuil de deutérium (toutes les planètes)", Aide: "Le même seuil pour toutes vos planètes. Si le deutérium d'une planète dépasse ce nombre, elle envoie ses ressources vers la banque. 0 = le deutérium ne déclenche rien. Rien ne part tant que les trois seuils valent 0.", Type: Entier, Defaut: 0, Min: &zero, Max: &enorme},
		{Cle: "rapat_fenetre_min", Libelle: "Transfert vers la lune : délai avant la pose", Aide: "Le transfert de la planète liée vers la lune commence ce délai avant la pose de la banque. Les cargos de l'étape précédente arrivent avant ce moment.", Type: Entier, Defaut: 5, Min: &un, Max: &heure, Duree: DureeMinutes},
		{Cle: "rapat_arrivee_marge_s", Libelle: "Arrivée sur la planète liée : avance minimum", Aide: "Les cargos qui viennent des autres planètes arrivent au moins cette durée avant le début du transfert vers la lune.", Type: Entier, Defaut: 30, Min: &zero, Max: &heureS, Duree: DureeSecondes},
		{Cle: "rapat_avance_max_min", Libelle: "Arrivée sur la planète liée : avance maximum", Aide: "Les cargos qui viennent des autres planètes arrivent au plus tôt cette durée avant le début du transfert vers la lune. Les cargos volent à 80 % de vitesse au minimum (jamais plus lentement) : si, même à 80 %, ils arriveraient plus tôt, ils attendent un départ plus proche. Si, même à 100 %, ils arriveraient trop tard, la planète attend la banque suivante.", Type: Entier, Defaut: 30, Min: &un, Max: &jourMin, Duree: DureeMinutes},
		{Cle: "rapat_pose_marge_s", Libelle: "Dernier aller vers la lune : avance sur la pose", Aide: "Un aller de la planète liée vers la lune n'est lancé que si les cargos arrivent au moins cette durée avant la pose de la banque.", Type: Entier, Defaut: 20, Min: &zero, Max: &heureS, Duree: DureeSecondes},
		{Cle: "rapat_laisser", Libelle: "Ressources à laisser sur la planète liée (de chaque)", Aide: "Le transfert vers la lune recommence (autant d'allers-retours que nécessaire) tant qu'il reste, sur la planète liée, au moins ce nombre de métal, de cristal ou de deutérium. Il s'arrête quand il reste moins que ce nombre de chaque ressource (la planète continue de produire).", Type: Entier, Defaut: 1000000, Min: &zero, Max: &enorme},
		{Cle: "rapat_slots_libres", Libelle: "Places de flotte à laisser libres", Aide: "Le rapatriement ne prend jamais ces emplacements, pour garder de la place aux autres flottes.", Type: Entier, Defaut: 1, Min: &zero, Max: &vingt},
	}...)
}

// niveauMax : réglage « niveau maximum » d'un bâtiment (0 = ne pas le construire).
func niveauMax(cle, libelle string) Champ {
	return Champ{Cle: cle, Libelle: libelle, Aide: "Niveau maximum voulu (0 = ne pas construire).", Type: Entier, Defaut: 0, Min: &zero, Max: &cent}
}

var zero, cent = 0, 100

// batiments : réglages de la tâche « Construction des bâtiments ». Les clés doivent rester
// les mêmes que celles de pkg/batiments (un test le vérifie).
func batiments() []Champ {
	un, jour := 1, 1440
	return []Champ{
		{Cle: "echange_ressources", Libelle: "Échanger des ressources entre planètes", Aide: "Oui : si une planète manque de ressources pour un bâtiment classique ou du Centre de contrôle, le robot envoie ce qui manque depuis vos autres planètes par grands transporteurs (minimum 2, mission Transporter), puis lance la construction à l'arrivée. Rien ne part si l'ensemble des planètes ne couvre pas tout le coût (carburant compris), ni pendant la pause, le sommeil ou une attaque. À l’escale, la Banque peut compléter le coût sur la planète de sa lune, même si les échanges entre planètes sont désactivés. Coordonné avec l'onglet Construire et la tâche Recherches (la construction ou recherche payable la plus coûteuse en ressources passe devant). Dépense du carburant et engage de vrais transporteurs.", Type: Booleen, Defaut: false},
		{Cle: "priorite_usines", Libelle: "Priorité aux usines de robots et de nanites", Aide: "Sur chaque planète, après l’énergie et le stockage, Bogam privilégie l’usine accessible la moins chère jusqu’aux niveaux fixés. Il attend les ressources nécessaires avant de poursuivre les mines et les autres installations. Sans effet sur les lunes.", Type: Booleen, Defaut: false},
		niveauMax("mine_metal", "Mine de métal"),
		niveauMax("mine_cristal", "Mine de cristal"),
		niveauMax("synthetiseur_deuterium", "Synthétiseur de deutérium"),
		niveauMax("centrale_solaire", "Centrale solaire"),
		niveauMax("centrale_fusion", "Centrale à fusion"),
		niveauMax("entrepot_metal", "Hangar de métal"),
		niveauMax("entrepot_cristal", "Hangar de cristal"),
		niveauMax("reservoir_deuterium", "Réservoir de deutérium"),
		niveauMax("usine_robots", "Usine de robots"),
		niveauMax("chantier_spatial", "Chantier spatial"),
		niveauMax("laboratoire", "Laboratoire de recherche"),
		niveauMax("silo_missiles", "Silo de missiles"),
		niveauMax("usine_nanites", "Usine de nanites"),
		niveauMax("terraformeur", "Terraformeur"),
		niveauMax("dock_spatial", "Dock spatial"),
		niveauMax("scanner_anomalies", "Scanner d'anomalies interstellaire"),
		niveauMax("lune_base", "Lune : base lunaire"),
		niveauMax("lune_usine_robots", "Lune : usine de robots"),
		niveauMax("lune_porte_saut", "Lune : porte de saut spatial"),
		niveauMax("lune_phalange", "Lune : phalange de capteur"),
		niveauMax("lune_chantier", "Lune : chantier spatial"),
		{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt", Aide: "Délai minimum entre deux contrôles d'une planète quand il n'y a rien à lancer.", Type: Entier, Defaut: 10, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "intervalle_max", Libelle: "Contrôle au plus tard", Aide: "Délai maximum entre deux contrôles : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 20, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "exclure", Libelle: "Planètes à ne pas toucher", Aide: "Coordonnées G:S:P séparées par des virgules, par exemple 3:333:15. S'applique aussi à la lune de cette planète.", Type: Texte, Defaut: "", LongMax: 300, Position: PosListePlanetes},
	}
}

// centreControle : réglages de la tâche « Centre de contrôle ». Les clés doivent rester les mêmes
// que celles de pkg/centrecontrole (un test le vérifie).
func centreControle() []Champ {
	un, jour := 1, 1440
	niv := func(cle, libelle string) Champ {
		return Champ{Cle: cle, Libelle: libelle, Aide: "Niveau maximum voulu sur chaque planète (0 = ne pas développer).", Type: Entier, Defaut: 0, Min: &zero, Max: &cent}
	}
	return []Champ{
		niv("collecte", "Centre de collecte intergalactique"),
		niv("lithium", "Laboratoire d'électrolyse à lithium"),
		niv("recyclage_metal", "Station de recyclage du métal"),
		niv("cristaux", "Traitement de cristaux"),
		niv("analyse", "Centre d'analyse des anomalies"),
		niv("reservoir_deuterium", "Réservoir à deutérium haute pression"),
		niv("catalyseur", "Catalyseur de conversion"),
		{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt", Aide: "Délai minimum entre deux contrôles d'une planète quand il n'y a rien à lancer.", Type: Entier, Defaut: 30, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "intervalle_max", Libelle: "Contrôle au plus tard", Aide: "Délai maximum entre deux contrôles : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 60, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "exclure", Libelle: "Planètes à ne pas toucher", Aide: "Coordonnées G:S:P séparées par des virgules, par exemple 3:333:15.", Type: Texte, Defaut: "", LongMax: 300, Position: PosListePlanetes},
	}
}

// formesDeVie : réglages de la tâche « Formes de vie ». Les clés doivent rester les mêmes que
// celles de pkg/formesdevie (un test le vérifie).
func formesDeVie() []Champ {
	un, jour := 1, 1440
	niv := func(cle, libelle, aide string) Champ {
		return Champ{Cle: cle, Libelle: libelle, Aide: aide, Type: Entier, Defaut: 0, Min: &zero, Max: &cent}
	}
	const num = "Même numéro dans les quatre formes de vie : c'est la position du bâtiment dans la liste de la page Formes de vie du jeu. Niveau maximum voulu (0 = ne pas construire)."
	return []Champ{
		niv("base_population", "Bâtiment 1 : population", "Bâtiment de population de la forme de vie. Niveau maximum voulu (0 = ne pas construire)."),
		niv("base_nourriture", "Bâtiment 2 : nourriture", "Bâtiment de nourriture de la forme de vie. Niveau maximum voulu (0 = ne pas construire)."),
		niv("base_techno", "Bâtiment 3 : technologie", "Bâtiment de technologie de la forme de vie. Il attend la fin d'une recherche de forme de vie. Niveau maximum voulu (0 = ne pas construire)."),
		niv("batiment_t2", "Bâtiment 4 : palier 2", num),
		niv("batiment_t3", "Bâtiment 5 : palier 3", num),
		niv("batiment_6", "Bâtiment 6", num),
		niv("batiment_7", "Bâtiment 7", num),
		niv("batiment_8", "Bâtiment 8", num),
		niv("batiment_9", "Bâtiment 9", num),
		niv("batiment_10", "Bâtiment 10", num),
		niv("batiment_11", "Bâtiment 11", num),
		niv("batiment_12", "Bâtiment 12", num),
		niv("tech_11", "Recherche 1 (palier 1)", rech),
		niv("tech_12", "Recherche 2 (palier 1)", rech),
		niv("tech_13", "Recherche 3 (palier 1)", rech),
		niv("tech_14", "Recherche 4 (palier 1)", rech),
		niv("tech_15", "Recherche 5 (palier 1)", rech),
		niv("tech_16", "Recherche 6 (palier 1)", rech),
		niv("tech_21", "Recherche 7 (palier 2)", rech),
		niv("tech_22", "Recherche 8 (palier 2)", rech),
		niv("tech_23", "Recherche 9 (palier 2)", rech),
		niv("tech_24", "Recherche 10 (palier 2)", rech),
		niv("tech_25", "Recherche 11 (palier 2)", rech),
		niv("tech_26", "Recherche 12 (palier 2)", rech),
		niv("tech_31", "Recherche 13 (palier 3)", rech),
		niv("tech_32", "Recherche 14 (palier 3)", rech),
		niv("tech_33", "Recherche 15 (palier 3)", rech),
		niv("tech_34", "Recherche 16 (palier 3)", rech),
		niv("tech_35", "Recherche 17 (palier 3)", rech),
		niv("tech_36", "Recherche 18 (palier 3)", rech),
		{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt", Aide: "Délai minimum entre deux contrôles d'une planète quand il n'y a rien à lancer.", Type: Entier, Defaut: 30, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "intervalle_max", Libelle: "Contrôle au plus tard", Aide: "Délai maximum entre deux contrôles : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 60, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "exclure", Libelle: "Planètes à ne pas toucher", Aide: "Coordonnées G:S:P séparées par des virgules, par exemple 3:333:15.", Type: Texte, Defaut: "", LongMax: 300, Position: PosListePlanetes},
	}
}

const rech = "Seules les recherches déjà choisies dans un emplacement de la page Recherche de forme de vie du jeu sont lancées. Le numéro est la position de l'emplacement (1 à 18). Niveau maximum voulu (0 = ne pas rechercher)."

// cargos : réglages de la tâche « Cargos et rapatriement des ressources ». Les clés doivent rester
// les mêmes que celles de pkg/cargos (un test le vérifie).
func cargos() []Champ {
	un, jour, vingt, nb, enorme := 1, 1440, 20, 1000000, 2000000000
	return []Champ{
		{Cle: "grands_cargos", Libelle: "Utiliser des grands transporteurs", Aide: "Oui : grands transporteurs. Non : petits transporteurs. Sert à la construction et au rapatriement.", Type: Booleen, Defaut: true},
		{Cle: "cargos_a_garder", Libelle: "Objectif de cargos par planète", Aide: "0 désactive la construction. Le robot ne dépasse pas cet objectif.", Type: Entier, Defaut: 0, Min: &zero, Max: &nb},
		{Cle: "cargos_par_passage", Libelle: "Cargos construits par passage", Aide: "Nombre maximum de cargos mis en production sur une planète à chaque passage.", Type: Entier, Defaut: 50, Min: &un, Max: &nb},
		{Cle: "limiter_capacite", Libelle: "Construire seulement si la capacité manque", Aide: "Construit si la soute disponible est inférieure aux ressources à transporter.", Type: Booleen, Defaut: true},
		{Cle: "sans_lunes_construction", Libelle: "Ne pas construire de cargos sur les lunes", Aide: "Oui : seules les planètes reçoivent des cargos.", Type: Booleen, Defaut: true},
		{Cle: "cible", Libelle: "Cible du rapatriement", Aide: "Coordonnées G:S:P de la planète ou lune vers où partent les ressources, par exemple 3:190:15. Vide = rien n'est envoyé.", Type: Texte, Defaut: "", LongMax: 20, Position: PosCelesteCase, CaseLune: "cible_lune"},
		{Cle: "cible_lune", Libelle: "La cible est une lune", Aide: "Oui : la cible est la lune de ces coordonnées. Non : la planète.", Type: Booleen, Defaut: false},
		{Cle: "ressources_min", Libelle: "Ressources minimum à rapatrier", Aide: "Une planète n'envoie que si son total (métal + cristal + deutérium, hors deutérium à laisser) atteint ce nombre.", Type: Entier, Defaut: 1000000, Min: &zero, Max: &enorme},
		{Cle: "deut_a_laisser", Libelle: "Deutérium à laisser sur place", Aide: "Quantité de deutérium qui reste sur la planète ou lune après l'envoi.", Type: Entier, Defaut: 1000000, Min: &zero, Max: &enorme},
		{Cle: "deut_lunes_seulement", Libelle: "Laisser le deutérium seulement sur les lunes", Aide: "Oui : les planètes envoient tout leur deutérium, seules les lunes en gardent.", Type: Booleen, Defaut: true},
		{Cle: "sans_lunes_rapatriement", Libelle: "Ne pas rapatrier depuis les lunes", Aide: "Oui : seules les planètes envoient leurs ressources.", Type: Booleen, Defaut: false},
		{Cle: "ordre_hasard", Libelle: "Parcourir les planètes dans un ordre aléatoire", Aide: "Non : de la plus proche à la plus lointaine de la cible.", Type: Booleen, Defaut: true},
		{Cle: "sauter_si_transport", Libelle: "Ignorer une planète qui reçoit déjà un transport", Aide: "Oui : si un transport chargé est en route vers la planète, elle est laissée de côté ce passage.", Type: Booleen, Defaut: true},
		{Cle: "exclure", Libelle: "Planètes à ne pas toucher", Aide: "Saisissez les coordonnées G:S:P séparées par des virgules. La lune liée est aussi exclue.", Type: Texte, Defaut: "", LongMax: 300, Position: PosListePlanetes},
		{Cle: "suivre_banque", Libelle: "Rapatrier vers la banque", Aide: "Envoie vers la lune d’arrivée de la banque à la place de la cible fixe. Attend que la banque soit en vol.", Type: Booleen, Defaut: false},
		{Cle: "ecart_banque", Libelle: "Avance maximum sur la banque", Aide: "Avance maximale des cargos à l’arrivée. Ils doivent arriver au moins 20 s avant la banque. Si aucune vitesse ne convient, ils attendent.", Type: Entier, Defaut: 30, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "slots_libres", Libelle: "Places de flotte à laisser libres", Aide: "Le robot ne prend jamais ces emplacements, pour garder de la place aux autres flottes.", Type: Entier, Defaut: 1, Min: &zero, Max: &vingt},
		{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt", Aide: "Délai minimum entre deux passages.", Type: Entier, Defaut: 30, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "intervalle_max", Libelle: "Contrôle au plus tard", Aide: "Délai maximum entre deux passages : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 60, Min: &un, Max: &jour, Duree: DureeMinutes},
	}
}

// expeditions : réglages de la tâche « Expéditions ». Les clés doivent rester les mêmes que celles
// de pkg/expeditions (un test le vérifie).
func expeditions() []Champ {
	un, dixhuit, vingt, cinquante, gros, attente, tour := 1, 18, 20, 50, 100000000, 3600, 86400
	champs := []Champ{
		{Cle: "max_par_depart", Libelle: "Expéditions simultanées par planète ou lune", Aide: "Chaque planète et chaque lune a son propre compteur. Une place se libère au retour de la flotte. Saisissez 0 pour désactiver cette limite.", Type: Entier, Defaut: 0, Min: &zero},
		{Cle: "origines", Libelle: "Planètes ou lunes de départ", Aide: "Cochez les planètes et lunes de départ. Sans scan, saisissez leurs coordonnées G:S:P.", Type: Texte, Defaut: "", LongMax: 500, Position: PosCasesDeparts},
		{Cle: "duree", Libelle: "Durée d'exploration", Aide: "Temps que la flotte reste sur place (1 à 18 h).", Type: Entier, Defaut: 1, Min: &un, Max: &dixhuit, Duree: DureeHeures},
	}
	champs = append(champs, naviresExpeditions()...)
	champs = append(champs, []Champ{
		{Cle: "carburant", Libelle: "Deutérium à emporter", Aide: "Quantité de deutérium chargée dans chaque expédition, pour le retour (limitée par la place disponible).", Type: Entier, Defaut: 20000, Min: &zero, Max: &gros},
		{Cle: "attente_flotte_min", Libelle: "Attente au plus tôt entre deux envois", Aide: "Délai minimum entre deux expéditions envoyées de suite.", Type: Entier, Defaut: 5, Min: &zero, Max: &attente, Duree: DureeSecondes},
		{Cle: "attente_flotte_max", Libelle: "Attente au plus tard entre deux envois", Aide: "Délai maximum : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 15, Min: &un, Max: &attente, Duree: DureeSecondes},
		{Cle: "attendre_toutes", Libelle: "Attendre le retour de toutes les expéditions", Aide: "Oui : une nouvelle série ne part que quand toutes les expéditions sont rentrées.", Type: Booleen, Defaut: false},
		{Cle: "attendre_majorite", Libelle: "Attendre le retour de la moitié des expéditions", Aide: "Oui : une nouvelle série ne part que quand plus de la moitié des emplacements d'expédition est libre.", Type: Booleen, Defaut: false},
		{Cle: "attente_tour_min", Libelle: "Attente au plus tôt après un retour", Aide: "Délai minimum entre le retour d'une expédition et le tour suivant.", Type: Entier, Defaut: 30, Min: &zero, Max: &tour, Duree: DureeSecondes},
		{Cle: "attente_tour_max", Libelle: "Attente au plus tard après un retour", Aide: "Délai maximum : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 300, Min: &un, Max: &tour, Duree: DureeSecondes},
		{Cle: "repartir", Libelle: "Répartir les expéditions entre plusieurs systèmes", Aide: "Oui : les expéditions visent des systèmes différents autour du départ au lieu du même système.", Type: Booleen, Defaut: false},
		{Cle: "repartir_portee", Libelle: "Portée de répartition (systèmes)", Aide: "Nombre de systèmes de chaque côté du départ où les expéditions peuvent aller (agrandi si besoin).", Type: Entier, Defaut: 1, Min: &un, Max: &cinquante},
		{Cle: "ordre_aleatoire", Libelle: "Départs dans un ordre aléatoire", Aide: "Oui : l'ordre des départs change à chaque passage.", Type: Booleen, Defaut: true},
		{Cle: "slots_libres", Libelle: "Places de flotte à laisser libres", Aide: "Le robot ne prend jamais ces emplacements, pour garder de la place aux autres flottes.", Type: Entier, Defaut: 1, Min: &zero, Max: &vingt},
		{Cle: "planning_actif", Libelle: "Limiter les expéditions à un planning", Aide: "Limite les départs aux plages choisies. Les vols en cours se poursuivent.", Type: Booleen, Defaut: false},
		{Cle: "semaine", Libelle: "Heures d'expéditions de la semaine", Aide: "Sélectionnez les quarts d’heure autorisés ou saisissez les plages. Grille limitée aux heures d’éveil, en heure serveur. Jour vide = aucun départ.", Type: Texte, Defaut: semaineToujours, LongMax: 4000, Position: PosSemaine},
	}...)
	return champs
}

// naviresExpeditions : une case par type de vaisseau, le nombre voulu dans chaque expédition. Les
// clés « vaisseau_<identifiant> » doivent rester les mêmes que celles de pkg/expeditions (un test le
// vérifie). Case vide = 0.
func naviresExpeditions() []Champ {
	var champs []Champ
	for _, v := range []struct{ id, nom string }{
		{"202", "Petit transporteur"}, {"203", "Grand transporteur"}, {"204", "Chasseur léger"}, {"205", "Chasseur lourd"},
		{"206", "Croiseur"}, {"207", "Vaisseau de bataille"}, {"208", "Vaisseau de colonisation"}, {"209", "Recycleur"},
		{"210", "Sonde d'espionnage"}, {"211", "Bombardier"}, {"213", "Destructeur"}, {"214", "Étoile de la mort"},
		{"215", "Traqueur"}, {"218", "Faucheur"}, {"219", "Éclaireur"},
	} {
		champs = append(champs, Champ{Cle: "vaisseau_" + v.id, Libelle: v.nom, Aide: "Nombre de " + v.nom + " envoyés dans chaque expédition. Case vide = 0 (aucun).", Type: Texte, Defaut: "", LongMax: 12})
	}
	return champs
}

// recherches : réglages de la tâche « Recherches ». Les clés doivent rester les mêmes que celles
// de pkg/recherches (un test le vérifie).
func recherches() []Champ {
	un, jour, niv := 1, 1440, 100
	niveau := func(cle, libelle string) Champ {
		return Champ{Cle: cle, Libelle: libelle, Aide: "Niveau maximum voulu (0 = ne pas rechercher).", Type: Entier, Defaut: 0, Min: &zero, Max: &niv}
	}
	return []Champ{
		{Cle: "echange_ressources", Libelle: "Échanger des ressources entre planètes", Aide: "Oui : si la planète de recherche n'a pas assez de ressources sur place pour la recherche choisie, le robot envoie ce qui manque depuis vos autres planètes par grands transporteurs (minimum 2, mission Transporter), puis lance la recherche à l'arrivée. Rien ne part si l'ensemble des planètes ne couvre pas tout le coût (carburant compris), ni pendant la pause, le sommeil ou une attaque. Planètes uniquement : les lunes ne donnent et ne reçoivent jamais de ressources. Coordonné avec l'onglet Construire et la tâche Bâtiments (la construction ou recherche payable la plus coûteuse en ressources passe devant). Dépense du carburant et engage de vrais transporteurs.", Type: Booleen, Defaut: false},
		{Cle: "planete", Libelle: "Planète qui lance les recherches", Aide: "Coordonnées G:S:P, par exemple 3:333:15. Vide = la planète qui a le plus gros laboratoire.", Type: Texte, Defaut: "", LongMax: 20, Position: PosPlanete},
		niveau("energie", "Technologie énergie"),
		niveau("laser", "Technologie laser"),
		niveau("ions", "Technologie ions"),
		niveau("hyperespace", "Technologie hyperespace"),
		niveau("plasma", "Technologie plasma"),
		niveau("combustion", "Réacteur à combustion"),
		niveau("impulsion", "Réacteur à impulsion"),
		niveau("propulsion_hyperespace", "Propulsion hyperespace"),
		niveau("espionnage", "Technologie espionnage"),
		niveau("ordinateur", "Technologie ordinateur"),
		niveau("astrophysique", "Astrophysique"),
		niveau("reseau_recherche", "Réseau de recherche intergalactique"),
		niveau("armes", "Technologie armes"),
		niveau("bouclier", "Technologie bouclier"),
		niveau("protection", "Technologie protection des vaisseaux"),
		{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt", Aide: "Délai minimum entre deux contrôles quand il n'y a rien à lancer.", Type: Entier, Defaut: 10, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "intervalle_max", Libelle: "Contrôle au plus tard", Aide: "Délai maximum entre deux contrôles : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 20, Min: &un, Max: &jour, Duree: DureeMinutes},
	}
}

// vaisseaux : réglages de la tâche « Vaisseaux par planète ». Les clés doivent rester les mêmes
// que celles de pkg/vaisseaux (un test le vérifie). Un type de vaisseau a une case texte « à
// avoir » : vide = jamais touché.
func vaisseaux() []Champ {
	un, dix, vingt, jour, nb, enorme := 1, 10, 20, 1440, 1000000, 2000000000
	champs := []Champ{
		{Cle: "toutes_planetes", Libelle: "Toutes les planètes (mêmes cases partout)", Aide: "Oui : toutes vos planètes (hors exclusions) sont concernées et les cases ci-dessous valent pour chacune ; le réglage planète par planète n'est alors pas utilisé. Non : seules les planètes choisies dans « Planète par planète » sont concernées.", Type: Booleen, Defaut: false},
	}
	for _, v := range []struct{ id, nom string }{
		{"202", "Petit transporteur"}, {"203", "Grand transporteur"}, {"204", "Chasseur léger"}, {"205", "Chasseur lourd"},
		{"206", "Croiseur"}, {"207", "Vaisseau de bataille"}, {"208", "Vaisseau de colonisation"}, {"209", "Recycleur"},
		{"210", "Sonde d'espionnage"}, {"211", "Bombardier"}, {"212", "Satellite solaire"}, {"213", "Destructeur"},
		{"214", "Étoile de la mort"}, {"215", "Traqueur"}, {"217", "Foreuse"}, {"218", "Faucheur"}, {"219", "Éclaireur"},
	} {
		champs = append(champs, Champ{Cle: "cible_" + v.id, Libelle: v.nom + " à avoir", Aide: "Utilisé seulement quand « Toutes les planètes » est allumé : nombre de " + v.nom + " à avoir sur chaque planète (à quai, en vol et en construction). Case vide = ce vaisseau n'est jamais touché ; 0 = aucun souhaité (ses vaisseaux présents peuvent partir en Stationner vers une planète qui en manque).", Type: Texte, Defaut: "", LongMax: 12})
	}
	return append(champs,
		Champ{Cle: "par_planete", Libelle: "Planètes choisies et leurs vaisseaux", Aide: "Utilisé seulement quand « Toutes les planètes » est éteint. Ajoutez vos planètes (une à une ou toutes) puis remplissez les cases de chacune : nombre de vaisseaux à avoir, case vide = jamais touché.", Type: Texte, Defaut: "", LongMax: 12000, Position: PosGrilleVaisseaux},
		Champ{Cle: "transferer_stationnaire", Libelle: "Envoyer les surplus entre planètes (Stationner)", Aide: "Oui : si une autre planète réglée a plus de vaisseaux que son nombre indiqué, le robot envoie le surplus en mission Stationner vers la planète qui en manque avant de construire. Non : aucun vol Stationner n'est envoyé.", Type: Booleen, Defaut: true},
		Champ{Cle: "construire_manquants", Libelle: "Construire les vaisseaux manquants", Aide: "Oui : si les transferts ne couvrent pas le manque (ou sont éteints), le robot lance la construction au chantier spatial de la planète. Non : aucune construction n'est lancée.", Type: Booleen, Defaut: true},
		Champ{Cle: "vitesse", Libelle: "Vitesse des transferts (%)", Aide: "Vitesse des vols Stationner entre planètes : 10 à 100, par pas de 10.", Type: Entier, Defaut: 100, Min: &dix, Max: &cent},
		Champ{Cle: "deut_a_laisser", Libelle: "Deutérium à laisser sur la planète qui envoie", Aide: "Quantité de deutérium qui doit rester sur la planète donneuse après avoir payé le carburant du vol Stationner.", Type: Entier, Defaut: 0, Min: &zero, Max: &enorme},
		Champ{Cle: "max_construire", Libelle: "Limite par type et par passage", Aide: "Nombre maximum de vaisseaux d'un même type mis en production sur une planète à chaque passage. 0 = tout ce que les ressources permettent (limité à 99 999 par commande du jeu).", Type: Entier, Defaut: 0, Min: &zero, Max: &nb},
		Champ{Cle: "exclure", Libelle: "Planètes à ne pas toucher", Aide: "Coordonnées G:S:P séparées par des virgules, par exemple 3:333:15. Ces planètes ne reçoivent, n'envoient et ne construisent aucun vaisseau.", Type: Texte, Defaut: "", LongMax: 300, Position: PosListePlanetes},
		Champ{Cle: "slots_libres", Libelle: "Places de flotte à laisser libres", Aide: "Le robot ne prend jamais ces emplacements pour les vols Stationner, pour garder de la place aux autres flottes.", Type: Entier, Defaut: 1, Min: &zero, Max: &vingt},
		Champ{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt", Aide: "Délai minimum entre deux passages.", Type: Entier, Defaut: 30, Min: &un, Max: &jour, Duree: DureeMinutes},
		Champ{Cle: "intervalle_max", Libelle: "Contrôle au plus tard", Aide: "Délai maximum entre deux passages : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 60, Min: &un, Max: &jour, Duree: DureeMinutes},
	)
}

// ferraillage : réglages de la tâche « Ferraillage automatique ». Les clés doivent rester les mêmes
// que celles de pkg/ferraillage (un test le vérifie). Un type de vaisseau a une case texte « à
// garder » : vide = jamais touché.
func ferraillage() []Champ {
	un, jour := 1, 1440
	champs := []Champ{
		{Cle: "toutes_planetes", Libelle: "Toutes les planètes (mêmes cases partout)", Aide: "Oui : toutes vos planètes sont concernées et les cases ci-dessous valent pour chacune ; le réglage planète par planète n'est alors pas utilisé. Non : seules les planètes choisies dans « Planète par planète » sont concernées.", Type: Booleen, Defaut: false},
	}
	for _, v := range []struct{ id, nom string }{
		{"202", "Petit transporteur"}, {"203", "Grand transporteur"}, {"204", "Chasseur léger"}, {"205", "Chasseur lourd"},
		{"206", "Croiseur"}, {"207", "Vaisseau de bataille"}, {"208", "Vaisseau de colonisation"}, {"209", "Recycleur"},
		{"210", "Sonde d'espionnage"}, {"211", "Bombardier"}, {"212", "Satellite solaire"}, {"213", "Destructeur"},
		{"214", "Étoile de la mort"}, {"215", "Traqueur"}, {"217", "Foreuse"}, {"218", "Faucheur"}, {"219", "Éclaireur"},
	} {
		champs = append(champs, Champ{Cle: "garder_" + v.id, Libelle: v.nom + " à garder", Aide: "Utilisé seulement quand « Toutes les planètes » est allumé : nombre de " + v.nom + " à garder sur chaque planète, le robot ferraille tout ce qui dépasse. Case vide = ce vaisseau n'est jamais ferraillé ; 0 = tous sont ferraillés.", Type: Texte, Defaut: "", LongMax: 12})
	}
	return append(champs,
		Champ{Cle: "par_planete", Libelle: "Planètes choisies et leurs cases", Aide: "Utilisé seulement quand « Toutes les planètes » est éteint. Ajoutez vos planètes (une à une ou toutes) puis remplissez les cases de chacune : nombre de vaisseaux à garder, case vide = jamais touché.", Type: Texte, Defaut: "", LongMax: 12000, Position: PosGrilleVaisseaux},
		Champ{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt", Aide: "Délai minimum entre deux passages.", Type: Entier, Defaut: 30, Min: &un, Max: &jour, Duree: DureeMinutes},
		Champ{Cle: "intervalle_max", Libelle: "Contrôle au plus tard", Aide: "Délai maximum entre deux passages : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 60, Min: &un, Max: &jour, Duree: DureeMinutes},
	)
}

// semaineToujours : toute la semaine allumée (aucune limite), écrite comme la grille de la page l'enregistre.
const semaineToujours = `{"lun":[{"start":"00:00","end":"12:00"},{"start":"12:00","end":"00:00"}],"mar":[{"start":"00:00","end":"12:00"},{"start":"12:00","end":"00:00"}],"mer":[{"start":"00:00","end":"12:00"},{"start":"12:00","end":"00:00"}],"jeu":[{"start":"00:00","end":"12:00"},{"start":"12:00","end":"00:00"}],"ven":[{"start":"00:00","end":"12:00"},{"start":"12:00","end":"00:00"}],"sam":[{"start":"00:00","end":"12:00"},{"start":"12:00","end":"00:00"}],"dim":[{"start":"00:00","end":"12:00"},{"start":"12:00","end":"00:00"}]}`

// semaineParDefaut : tous les jours éveillé de 07:05 à 23:15, comme le réglage d'origine du Sommeil (écrit comme la grille de la page l'enregistre).
const semaineParDefaut = `{"lun":[{"start":"07:05","end":"23:15"}],"mar":[{"start":"07:05","end":"23:15"}],"mer":[{"start":"07:05","end":"23:15"}],"jeu":[{"start":"07:05","end":"23:15"}],"ven":[{"start":"07:05","end":"23:15"}],"sam":[{"start":"07:05","end":"23:15"}],"dim":[{"start":"07:05","end":"23:15"}]}`

// sommeil : réglages de la tâche « Sommeil ». Les clés doivent rester les mêmes que celles de
// pkg/sommeil (un test le vérifie).
func sommeil() []Champ {
	zeroMin, deuxHeures := 0, 120
	return []Champ{
		{Cle: "pas_si_flottes", Libelle: "Ne pas dormir si des flottes sont en vol", Aide: "Si une flotte doit rentrer pendant le sommeil, le robot attend son retour avant de s'endormir.", Type: Booleen, Defaut: true},
		{Cle: "semaine", Libelle: "Heures d'éveil de la semaine", Aide: "Cliquez-glissez pour allumer ou éteindre des heures (au quart d'heure), ou tapez les plages à droite de chaque jour. Les cases allumées sont les heures où le robot est éveillé ; le reste du temps il dort. Un jour sans plage : le robot dort toute la journée. Heure du serveur de jeu.", Type: Texte, Defaut: semaineParDefaut, LongMax: 4000, Position: PosSemaine},
		{Cle: "variation_min", Libelle: "Variation au plus tôt", Aide: "Le début et la fin de chaque plage sont décalés au hasard, avant ou après, d'au moins cette durée. 0 et 0 = pas de variation.", Type: Entier, Defaut: 0, Min: &zeroMin, Max: &deuxHeures, Duree: DureeMinutes},
		{Cle: "variation_max", Libelle: "Variation au plus tard", Aide: "Décalage maximum, avant ou après l'heure réglée. Le décalage est fixe pour un jour donné et change d'un jour à l'autre.", Type: Entier, Defaut: 0, Min: &zeroMin, Max: &deuxHeures, Duree: DureeMinutes},
	}
}

// verifierPlanningExpeditions : les plannings de la semaine des tâches Expéditions (si son planning est
// allumé) et Banque se règlent seulement dans les heures d'éveil du Sommeil. Contrôle fait sur
// l'ensemble des valeurs (une modification du Sommeil seul compte aussi), seulement quand la tâche
// Sommeil est allumée (sinon le robot ne dort jamais).
func verifierPlanningExpeditions(v Valeurs) error {
	if on, _ := v["sommeil"][CleActif].(bool); !on {
		return nil
	}
	som, err := semaine.Lire(fmt.Sprint(v["sommeil"]["semaine"]))
	if err != nil {
		return nil // une grille illisible est déjà refusée champ par champ
	}
	if on, _ := v["expeditions"]["planning_actif"].(bool); on {
		if exp, err := semaine.Lire(fmt.Sprint(v["expeditions"]["semaine"])); err == nil {
			if j, m, hors := exp.HorsDe(som); hors {
				return fmt.Errorf("Expéditions : « Heures d'expéditions de la semaine » : %s à %02d:%02d est en dehors des heures d'éveil du Sommeil. Les expéditions se règlent seulement dans les heures d'éveil (retirez cette plage ou changez le planning Sommeil)", semaine.NomJour(j), m/60, m%60)
			}
		}
	}
	if ban, err := semaine.Lire(fmt.Sprint(v["banque"]["semaine"])); err == nil {
		if j, m, hors := ban.HorsDe(som); hors {
			return fmt.Errorf("Banque : « Heures où la flotte peut être à quai » : %s à %02d:%02d est en dehors des heures d'éveil du Sommeil. Ce planning se règle seulement dans les heures d'éveil (retirez cette plage ou changez le planning Sommeil)", semaine.NomJour(j), m/60, m%60)
		}
	}
	return nil
}

// verifierSommeil : la variation au plus tôt ne dépasse pas la variation au plus tard (sinon la tâche
// Sommeil refuse le réglage et le robot ne dort plus).
func verifierSommeil(v map[string]any) error {
	min, _ := v["variation_min"].(int)
	max, _ := v["variation_max"].(int)
	if min > max {
		return fmt.Errorf("« Variation au plus tôt » : ne peut pas dépasser « Variation au plus tard » (%s)", formaterDuree(max, DureeMinutes))
	}
	return nil
}

func constructionDefenses() []Champ {
	zero, max, un, jour := 0, defenses.Maximum, 1, 1440
	var champs []Champ
	for _, lune := range []bool{false, true} {
		lieu := "chaque planète"
		if lune {
			lieu = "chaque lune"
		}
		for _, d := range defenses.Types {
			if lune && (d.ID == 502 || d.ID == 503) {
				continue
			}
			limite := max
			if d.ID == 407 || d.ID == 408 {
				limite = 1
			}
			champs = append(champs, Champ{Cle: defenses.Cle(lune, d.ID), Libelle: d.Nom + " sur " + lieu, Aide: "Nombre à maintenir sur " + lieu + " (présent et en construction). 0 = ne pas construire ce type. Les pertes seront reconstruites lors des contrôles suivants.", Type: Entier, Defaut: 0, Min: &zero, Max: &limite})
		}
	}
	return append(champs, Champ{Cle: "intervalle", Libelle: "Délai entre les contrôles", Type: Entier, Defaut: 5, Min: &un, Max: &jour, Duree: DureeMinutes})
}

func verifierPauseOrion(v map[string]any) error {
	if v["intervalle_min"].(int) > v["intervalle_max"].(int) {
		return fmt.Errorf("la pause minimale entre les séries de scans dépasse la pause maximale")
	}
	return nil
}

func orion() []Champ {
	un, jour := 1, 1440
	maxHeures := 24
	champs := []Champ{
		{Cle: "livraisons_jce", Libelle: "Livraison JCE", Type: Booleen, Defaut: true, Aide: "Toutes les ressources annoncées doivent être cochées. Décocher suspend les nouveaux départs JcE."},
		{Cle: "livraisons_jce_metal", Libelle: "Métal", Type: Booleen, Defaut: true},
		{Cle: "livraisons_jce_cristal", Libelle: "Cristal", Type: Booleen, Defaut: true},
		{Cle: "livraisons_jce_deuterium", Libelle: "Deutérium", Type: Booleen, Defaut: true},
		{Cle: "livraisons_jcj", Libelle: "Livraison PVP", Type: Booleen, Defaut: false, Aide: "Autoriser « Livraison précieuse » en secteur JcJ. Les transporteurs sont exposés aux attaques des autres joueurs."},
		{Cle: "livraisons_jcj_metal", Libelle: "Métal", Type: Booleen, Defaut: true},
		{Cle: "livraisons_jcj_cristal", Libelle: "Cristal", Type: Booleen, Defaut: true},
		{Cle: "livraisons_jcj_deuterium", Libelle: "Deutérium", Type: Booleen, Defaut: true},
		{Cle: "recyclage", Libelle: "Recycler après les vagues", Type: Booleen, Defaut: true, Aide: "Après chaque vague d’un combat envoyé par Bogam, vérifier la position et envoyer les recycleurs disponibles depuis les planètes cochées si un champ existe. Les places réservées aux récoltes sont respectées."},
		{Cle: "combats_jce", Libelle: "Combats JcE", Type: Booleen, Defaut: false, Aide: "Autoriser uniquement la mission Défense JcE avec la flotte définie ci-dessous. Risque de perte totale."},
		{Cle: "combats_jcj", Libelle: "Combats JcJ", Type: Booleen, Defaut: false, Aide: "Autoriser uniquement Embuscade de pirates en JcJ. Les autres joueurs peuvent attaquer votre flotte."},
		{Cle: "origine", Libelle: "Planètes de départ", Aide: "Bogam choisit la planète cochée la plus proche de la cible qui peut assurer la mission.", Type: Texte, Defaut: "", LongMax: 1000, Position: PosCasesPlanetes},
		{Cle: "heures_avant_sommeil", Libelle: "Heures avant le sommeil", Type: Entier, Defaut: 0, Min: &zero, Max: &maxHeures, Aide: "Bloque les scans et les nouvelles missions avant le coucher prévu. Avec 2 h et un coucher à 23 h, Orion s’arrête de lancer des missions dès 21 h. Le suivi et les relais continuent jusqu’au sommeil. 0 désactive cette protection."},
		{Cle: "intervalle_min", Libelle: "Pause minimale", Type: Entier, Defaut: 10, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "intervalle_max", Libelle: "Pause maximale", Type: Entier, Defaut: 20, Min: &un, Max: &jour, Duree: DureeMinutes},
		{Cle: "portee_scan", Libelle: "Portée du scan (systèmes)", Type: Entier, Defaut: 10, Choix: []int{10, 50, 150}, Aide: "Une portée plus grande peut allonger les trajets."},
		{Cle: "reserve_lithium", Libelle: "Réserve minimale de lithium", Aide: "Quantité à conserver après chaque scan ou retrait. 0 autorise à utiliser tout le solde. Les vols en cours restent suivis.", Type: Entier, Defaut: 0, Min: &zero},
	}
	for _, pvp := range []bool{false, true} {
		for _, v := range projetOrion.NaviresDefense(pvp) {
			champs = append(champs, Champ{Cle: v.Cle, Libelle: v.Nom, Type: Entier, Defaut: 0, Min: &zero})
		}
	}
	return champs
}

func clesDefenseOrion(pvp bool) []string {
	var cles []string
	for _, v := range projetOrion.NaviresDefense(pvp) {
		cles = append(cles, v.Cle)
	}
	return cles
}
