package reglage

// Catalogue liste les tâches du robot réglables depuis l'onglet. Chaque tâche a un
// interrupteur « Actif » (ajouté automatiquement, désactivé par défaut).
//
// Une tâche passe à Disponible: true, avec ses Champs, quand le robot sait vraiment
// l'exécuter (une sous-tâche par tâche). Tant que Disponible est faux, l'interrupteur
// s'enregistre mais le robot ne fait rien : la page le dit clairement.
func Catalogue() []Section {
	return []Section{
		{Cle: "sommeil", Titre: "Sommeil", Description: "Heures où le robot ne fait rien."},
		{Cle: "batiments", Titre: "Construction des bâtiments", Description: "Mines et bâtiments, jusqu'aux niveaux choisis."},
		{Cle: "recherches", Titre: "Recherches", Description: "Recherches lancées automatiquement, jusqu'aux niveaux choisis."},
		{Cle: "defense", Titre: "Défense contre les attaques", Description: "Réaction du robot quand une attaque arrive."},
		{Cle: "expeditions", Titre: "Expéditions", Description: "Envoi d'expéditions."},
		{Cle: "cargos", Titre: "Cargos et rapatriement", Description: "Cargos construits au besoin, ressources ramenées vers une planète."},
		{Cle: "debris", Titre: "Récolte des champs de débris", Description: "Récolte des champs de débris."},
		{Cle: "farm", Titre: "Farm (attaques de ressources)", Description: "Espionnage puis attaque de cibles."},
		{Cle: "colonisation", Titre: "Colonisation", Description: "Colonisation de nouvelles planètes."},
		{Cle: "decouverte", Titre: "Découverte", Description: "Envoi de découvertes."},
		{Cle: "formes_de_vie", Titre: "Formes de vie", Description: "Bâtiments et recherches des formes de vie."},
	}
}
