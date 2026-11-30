package reglage

// Catalogue liste les tâches du robot réglables depuis l'onglet. Chaque tâche a un
// interrupteur « Actif » (ajouté automatiquement, désactivé par défaut).
//
// Une tâche passe à Disponible: true, avec ses Champs, quand le robot sait vraiment
// l'exécuter (une sous-tâche par tâche). Tant que Disponible est faux, l'interrupteur
// s'enregistre mais le robot ne fait rien : la page le dit clairement.
func Catalogue() []Section {
	return []Section{
		{Cle: "sommeil", Titre: "Sommeil", Description: "Heures où le robot ne fait rien. Les heures sont celles du serveur de jeu.", Disponible: true, Champs: []Champ{
			{Cle: "coucher", Libelle: "Heure du coucher", Aide: "Le robot s'arrête à cette heure (HH:MM).", Type: Heure, Defaut: "23:15"},
			{Cle: "reveil", Libelle: "Heure du réveil", Aide: "Le robot reprend à cette heure (HH:MM). Doit être différente du coucher.", Type: Heure, Defaut: "07:05"},
			{Cle: "pas_si_flottes", Libelle: "Ne pas dormir si des flottes sont en vol", Aide: "Si une flotte doit rentrer pendant le sommeil, le robot attend son retour avant de s'endormir.", Type: Booleen, Defaut: true},
		}},
		{Cle: "batiments", Titre: "Construction des bâtiments", Description: "Mines et bâtiments, montés un par un jusqu'aux niveaux maximum choisis. Dépense de vraies ressources. Mettre 0 pour ne pas construire un bâtiment.", Disponible: true, Champs: batiments()},
		{Cle: "recherches", Titre: "Recherches", Description: "Recherches lancées automatiquement, jusqu'aux niveaux choisis."},
		{Cle: "defense", Titre: "Défense contre les attaques", Description: "Réaction du robot quand une attaque arrive."},
		{Cle: "expeditions", Titre: "Expéditions", Description: "Envoi d'expéditions."},
		{Cle: "cargos", Titre: "Cargos et rapatriement", Description: "Cargos construits au besoin, ressources ramenées vers une planète."},
		{Cle: "debris", Titre: "Récolte des champs de débris", Description: "Récolte des champs de débris."},
		{Cle: "farm", Titre: "Farm (attaques de ressources)", Description: "Espionnage puis attaque de cibles."},
		{Cle: "colonisation", Titre: "Colonisation", Description: "Colonisation de nouvelles planètes."},
		{Cle: "decouverte", Titre: "Découverte", Description: "Envoi de découvertes."},
		{Cle: "formes_de_vie", Titre: "Formes de vie", Description: "Bâtiments et recherches des formes de vie, montés un par un jusqu'aux niveaux maximum choisis, sur les planètes qui ont une forme de vie. Dépense de vraies ressources. Mettre 0 pour ne pas lancer un bâtiment ou une recherche.", Disponible: true, Champs: formesDeVie()},
	}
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
		niveauMax("lune_base", "Lune : base lunaire"),
		niveauMax("lune_usine_robots", "Lune : usine de robots"),
		niveauMax("lune_porte_saut", "Lune : porte de saut spatial"),
		niveauMax("lune_phalange", "Lune : phalange de capteur"),
		niveauMax("lune_chantier", "Lune : chantier spatial"),
		{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt (minutes)", Aide: "Délai minimum entre deux contrôles d'une planète quand il n'y a rien à lancer.", Type: Entier, Defaut: 10, Min: &un, Max: &jour},
		{Cle: "intervalle_max", Libelle: "Contrôle au plus tard (minutes)", Aide: "Délai maximum entre deux contrôles : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 20, Min: &un, Max: &jour},
		{Cle: "exclure", Libelle: "Planètes à ne pas toucher", Aide: "Coordonnées G:S:P séparées par des virgules, par exemple 3:333:15. S'applique aussi à la lune de cette planète.", Type: Texte, Defaut: "", LongMax: 300},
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
		{Cle: "intervalle_min", Libelle: "Contrôle au plus tôt (minutes)", Aide: "Délai minimum entre deux contrôles d'une planète quand il n'y a rien à lancer.", Type: Entier, Defaut: 30, Min: &un, Max: &jour},
		{Cle: "intervalle_max", Libelle: "Contrôle au plus tard (minutes)", Aide: "Délai maximum entre deux contrôles : le délai exact est tiré au hasard entre les deux.", Type: Entier, Defaut: 60, Min: &un, Max: &jour},
		{Cle: "exclure", Libelle: "Planètes à ne pas toucher", Aide: "Coordonnées G:S:P séparées par des virgules, par exemple 3:333:15.", Type: Texte, Defaut: "", LongMax: 300},
	}
}

const rech = "Seules les recherches déjà choisies dans un emplacement de la page Recherche de forme de vie du jeu sont lancées. Le numéro est la position de l'emplacement (1 à 18). Niveau maximum voulu (0 = ne pas rechercher)."
