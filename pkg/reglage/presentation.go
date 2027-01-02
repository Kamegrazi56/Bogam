package reglage

import (
	"encoding/json"
	"strings"

	"github.com/alaingilbert/ogame/pkg/defenses"
	"github.com/alaingilbert/ogame/pkg/habillage"
)

// Présentation de la page Réglage : familles de tâches, encart « à savoir avant activation » et
// groupes de champs de chaque rubrique. C'est de l'affichage seulement : le catalogue (clés, types,
// limites, valeurs par défaut) et la validation ne dépendent pas de ce fichier. Un champ qui ne
// figure dans aucun groupe est affiché quand même, dans « Autres paramètres » : aucun réglage ne
// peut disparaître de la page (un test vérifie que tous sont rangés).

type famille struct {
	Titre string   `json:"titre"`
	Cles  []string `json:"cles"` // clés des sections, dans l'ordre d'affichage
}

type groupe struct {
	Titre string   `json:"titre"`
	Note  string   `json:"note,omitempty"`
	Cles  []string `json:"cles"` // clés des champs
}

type rubrique struct {
	Intro        string   `json:"intro"`        // une phrase qui dit à quoi sert la tâche
	Consequences string   `json:"consequences"` // détail des risques et conditions (ouvert à la demande)
	Groupes      []groupe `json:"groupes"`
}

type presentation struct {
	Familles  []famille           `json:"familles"`
	Rubriques map[string]rubrique `json:"rubriques"`
}

const rythme = "Rythme"

func presentationPage() presentation {
	return presentation{
		Familles: []famille{
			{Titre: "Rythme", Cles: []string{"sommeil"}},
			{Titre: "Développement", Cles: []string{"batiments", "centre_controle", "orion", "recherches", "formes_de_vie"}},
			{Titre: "Flotte et ressources", Cles: []string{"slots", "expeditions", "cargos", "vaisseaux", "ferraillage", "import_export", "marche", "debris", "farm"}},
			{Titre: "Protection et exploration", Cles: []string{"banque", "defense", defenses.Section, "colonisation", "decouverte"}},
		},
		Rubriques: map[string]rubrique{
			"slots": {
				Intro:        "Chaque ligne limite les départs d’une fonction.",
				Consequences: "Les vols en cours continuent. Pour les transports et les replis, seuls les vols lancés par Bogam après la mise à jour sont identifiables.",
				Groupes:      []groupe{{Titre: "Vols simultanés", Cles: []string{"expeditions", "espionnage", "debris", "colonisation", "cargos", "vaisseaux", "banque", "rapatriement", "defense", "construire", "batiments", "recherches", "orion"}}},
			},
			"sommeil": {
				Intro:        "Choisissez les heures où le robot est éveillé.",
				Consequences: "Le robot n'agit que pendant les heures d'éveil de la grille de la semaine (heure du serveur de jeu) ; le reste du temps, il ne fait rien. Un jour sans plage : il dort toute la journée.",
				Groupes: []groupe{
					{Titre: "Heures d'éveil de la semaine", Note: "Les cases allumées sont les heures d'éveil ; le robot dort le reste du temps.", Cles: []string{"semaine"}},
					{Titre: "Variation au hasard", Note: "Décale le début et la fin de chaque plage d'éveil (chaque réveil et chaque coucher), avant ou après, d'une durée tirée entre les deux valeurs. 0 et 0 : aucune variation.", Cles: []string{"variation_min", "variation_max"}},
					{Titre: "Flottes en vol", Cles: []string{"pas_si_flottes"}},
				},
			},
			"batiments": {
				Intro:        "Choisissez jusqu'à quel niveau construire chaque bâtiment.",
				Consequences: "Dépense de vraies ressources. Un bâtiment réglé à 0 n'est pas construit. Si l'échange de ressources entre planètes est allumé, des grands transporteurs livrent ce qui manque entre planètes (carburant consommé, jamais les lunes).",
				Groupes: []groupe{
					{Titre: "Échange de ressources entre planètes", Note: "Éteint par défaut : chaque planète attend ses propres ressources. Allumé : des grands transporteurs complètent ce qui manque depuis vos autres planètes (jamais les lunes), en coordination avec l'onglet Construire et la tâche Recherches.", Cles: []string{"echange_ressources"}},
					{Titre: "Mines et énergie", Cles: []string{"mine_metal", "mine_cristal", "synthetiseur_deuterium", "centrale_solaire", "centrale_fusion"}},
					{Titre: "Stockage", Cles: []string{"entrepot_metal", "entrepot_cristal", "reservoir_deuterium"}},
					{Titre: "Production et infrastructure", Cles: []string{"priorite_usines", "usine_robots", "chantier_spatial", "laboratoire", "silo_missiles", "usine_nanites", "terraformeur", "dock_spatial", "scanner_anomalies"}},
					{Titre: "Lunes", Cles: []string{"lune_base", "lune_usine_robots", "lune_porte_saut", "lune_phalange", "lune_chantier"}},
					{Titre: "Rythme et exclusions", Cles: []string{"intervalle_min", "intervalle_max", "exclure"}},
				},
			},
			"centre_controle": {
				Intro:        "Choisissez le niveau maximum de chaque bâtiment du centre.",
				Consequences: "Dépense de vraies ressources. Un bâtiment réglé à 0 n'est pas développé. Avec « Échanger des ressources entre planètes » dans Bâtiments, le Centre utilise les mêmes grands transporteurs et emplacements de flotte.",
				Groupes: []groupe{
					{Titre: "Niveaux maximum", Cles: []string{"collecte", "lithium", "recyclage_metal", "cristaux", "analyse", "reservoir_deuterium", "catalyseur"}},
					{Titre: "Rythme et exclusions", Cles: []string{"intervalle_min", "intervalle_max", "exclure"}},
				},
			},
			"orion": {
				Intro:        "Choisissez les missions par secteur. Les livraisons utilisent uniquement des transporteurs. En JcJ, Bogam prend en charge Livraison précieuse et Embuscade de pirates.",
				Consequences: "Pour les livraisons, Bogam prévoit un relais si une flotte manuelle repart trop tôt. Les gains sont récupérés après la dernière vague. Le jeu les livre ensuite sur la planète de départ. Le bot n’achète pas d’antimatière.",
				Groupes: []groupe{
					{Titre: "Départ", Cles: []string{"origine", "heures_avant_sommeil"}},
					{Titre: "Types de missions autorisés", Note: "Cochez toutes les ressources proposées par une livraison pour l’autoriser. Sans ressource cochée, aucun départ de livraison dans ce secteur. Chaque secteur utilise sa propre flotte de combat. Les retraits déjà suivis continuent après décochage.", Cles: []string{"livraisons_jce", "livraisons_jce_metal", "livraisons_jce_cristal", "livraisons_jce_deuterium", "livraisons_jcj", "livraisons_jcj_metal", "livraisons_jcj_cristal", "livraisons_jcj_deuterium", "combats_jce", "combats_jcj"}},
					{Titre: "Après le combat", Cles: []string{"recyclage"}, Note: "Le recyclage vise le champ visible à la position de l’anomalie, y compris les débris déjà présents."},
					{Titre: "Flotte de Défense JcE", Note: "Défense JcE uniquement. Quantités maximales autorisées. Au moins un vaisseau de combat requis. Bogam essaie plusieurs compositions, exige 10 victoires locales sur 10 sur toutes les vagues et une victoire OGame par vague. Seuls les essais locaux conservent les dégâts de coque entre les vagues. Perte totale possible.", Cles: clesDefenseOrion(false)},
					{Titre: "Flotte de combat JcJ", Note: "Embuscade de pirates JcJ uniquement. Quantités maximales autorisées. Au moins un vaisseau de combat requis. Bogam essaie plusieurs compositions, exige 10 victoires locales sur 10 sur toutes les vagues et une victoire OGame par vague. Seuls les essais locaux conservent les dégâts de coque entre les vagues. Perte totale possible.", Cles: clesDefenseOrion(true)},
					{Titre: "Pause entre les séries", Note: "Sans mission compatible, Bogam lance jusqu’à trois scans espacés de 5 à 20 secondes, puis tire la durée de la pause au hasard entre ces deux bornes.", Cles: []string{"intervalle_min", "intervalle_max"}},
					{Titre: "Scanner", Note: "Avant chaque scan, Bogam vérifie le niveau maximum disponible et l’utilise si la réserve de lithium le permet.", Cles: []string{"portee_scan", "reserve_lithium"}},
				},
			},
			"recherches": {
				Intro:        "Choisissez jusqu'à quel niveau lancer chaque recherche.",
				Consequences: "Dépense de vraies ressources. Une recherche réglée à 0 n'est pas lancée. Si l'échange de ressources entre planètes est allumé, des grands transporteurs livrent ce qui manque depuis vos autres planètes (carburant consommé, jamais les lunes).",
				Groupes: []groupe{
					{Titre: "Échange de ressources entre planètes", Note: "Éteint par défaut : la planète de recherche attend ses propres ressources. Allumé : des grands transporteurs complètent ce qui manque depuis vos autres planètes (jamais les lunes), en coordination avec l'onglet Construire et la tâche Bâtiments.", Cles: []string{"echange_ressources"}},
					{Titre: "Planète de travail", Cles: []string{"planete"}},
					{Titre: "Énergie et technologies avancées", Cles: []string{"energie", "laser", "ions", "hyperespace", "plasma"}},
					{Titre: "Propulsion", Cles: []string{"combustion", "impulsion", "propulsion_hyperespace"}},
					{Titre: "Informatique et exploration", Cles: []string{"espionnage", "ordinateur", "astrophysique", "reseau_recherche"}},
					{Titre: "Combat", Cles: []string{"armes", "bouclier", "protection"}},
					{Titre: rythme, Cles: []string{"intervalle_min", "intervalle_max"}},
				},
			},
			"formes_de_vie": {
				Intro:        "Les vignettes montrent les quatre variantes de chaque emplacement. Pour les recherches, le niveau s'applique à la technologie choisie dans le jeu sur chaque planète.",
				Consequences: "Dépense de vraies ressources. Un niveau réglé à 0 ne lance ni bâtiment ni recherche.",
				Groupes: []groupe{
					{Titre: "Bâtiments 1 à 5", Cles: []string{"base_population", "base_nourriture", "base_techno", "batiment_t2", "batiment_t3"}},
					{Titre: "Bâtiments 6 à 12", Cles: []string{"batiment_6", "batiment_7", "batiment_8", "batiment_9", "batiment_10", "batiment_11", "batiment_12"}},
					{Titre: "Recherches de palier 1", Cles: []string{"tech_11", "tech_12", "tech_13", "tech_14", "tech_15", "tech_16"}},
					{Titre: "Recherches de palier 2", Cles: []string{"tech_21", "tech_22", "tech_23", "tech_24", "tech_25", "tech_26"}},
					{Titre: "Recherches de palier 3", Cles: []string{"tech_31", "tech_32", "tech_33", "tech_34", "tech_35", "tech_36"}},
					{Titre: "Rythme et exclusions", Cles: []string{"intervalle_min", "intervalle_max", "exclure"}},
				},
			},
			"expeditions": {
				Intro:        "Choisissez les départs et la composition des flottes.",
				Consequences: "Choisissez au moins un départ. Les envois suivent les heures d’éveil et, si activé, le planning des expéditions.",
				Groupes: []groupe{
					{Titre: "Départs", Note: "Destination par défaut : position 16 du système de départ.", Cles: []string{"origines", "max_par_depart", "ordre_aleatoire"}},
					{Titre: "Vaisseaux par expédition", Note: "Quantité par type. Case vide = 0.", Cles: []string{"vaisseau_202", "vaisseau_203", "vaisseau_204", "vaisseau_205", "vaisseau_206", "vaisseau_207", "vaisseau_208", "vaisseau_209", "vaisseau_210", "vaisseau_211", "vaisseau_213", "vaisseau_214", "vaisseau_215", "vaisseau_218", "vaisseau_219"}},
					{Titre: "Durée et carburant", Cles: []string{"duree", "carburant", "slots_libres"}},
					{Titre: "Envois et retours", Cles: []string{"attente_flotte_min", "attente_flotte_max", "attendre_toutes", "attendre_majorite", "attente_tour_min", "attente_tour_max", "repartir", "repartir_portee"}},
					{Titre: "Planning des expéditions", Note: "Programmation facultative pendant les heures d’éveil.", Cles: []string{"planning_actif", "semaine"}},
				},
			},
			"cargos": {
				Intro:        "Fixez un objectif de construction et une destination.",
				Consequences: "Objectif à 0 = aucune construction. Choisissez une cible fixe ou le suivi de la banque pour envoyer des ressources. Respecte le sommeil.",
				Groupes: []groupe{
					{Titre: "Construction des cargos", Cles: []string{"grands_cargos", "cargos_a_garder", "cargos_par_passage", "limiter_capacite", "sans_lunes_construction"}},
					{Titre: "Destination des ressources", Cles: []string{"cible", "cible_lune", "ressources_min", "sauter_si_transport", "sans_lunes_rapatriement"}},
					{Titre: "Rapatrier vers la banque", Cles: []string{"suivre_banque", "ecart_banque"}},
					{Titre: "Deutérium à laisser", Cles: []string{"deut_a_laisser", "deut_lunes_seulement"}},
					{Titre: "Parcours et exclusions", Cles: []string{"ordre_hasard", "exclure"}},
					{Titre: "Rythme", Cles: []string{"slots_libres", "intervalle_min", "intervalle_max"}},
				},
			},
			"vaisseaux": {
				Intro:        "Réglez un objectif par type de vaisseau.",
				Consequences: "Le total inclut les vaisseaux à quai, en vol et en construction. Selon vos options, le robot transfère les surplus puis construit les manquants. Case vide = type ignoré. 0 = surplus transférable. Planètes uniquement.",
				Groupes: []groupe{
					{Titre: "Objectifs communs", Note: "Activez « Toutes les planètes » pour appliquer ces objectifs aux planètes incluses.", Cles: []string{"toutes_planetes", "cible_202", "cible_203", "cible_208", "cible_209", "cible_210", "cible_212", "cible_217", "cible_219", "cible_204", "cible_205", "cible_206", "cible_207", "cible_211", "cible_213", "cible_214", "cible_215", "cible_218"}},
					{Titre: "Objectifs par planète", Note: "Désactivez « Toutes les planètes » pour régler chaque planète séparément.", Cles: []string{"par_planete"}},
					{Titre: "Transferts et construction", Cles: []string{"transferer_stationnaire", "construire_manquants", "vitesse", "deut_a_laisser", "max_construire"}},
					{Titre: "Rythme et exclusions", Cles: []string{"slots_libres", "exclure", "intervalle_min", "intervalle_max"}},
				},
			},
			"marche": {
				Intro:        "Cochez les ressources que les marchands à renvoyer achètent. Laissez les autres décochées pour les conserver.",
				Consequences: "Toutes les 15 minutes hors pause et sommeil, Bogam échange une unité, même avec un marchand déjà payé. Si le taux exige davantage ou si le stock ou la place manque, le marchand reste disponible. Aucun appel de marchand ni dépense d’antimatière.",
				Groupes:      []groupe{{Titre: "Renvoyer le marchand qui achète", Cles: []string{"metal", "cristal", "deuterium"}}},
			},
			"import_export": {
				Intro:        "Bogam achète l’offre du jour et récupère l’objet dans votre inventaire.",
				Consequences: "Une tentative de paiement par jour du serveur, hors pause et sommeil. Aucun point d’honneur dépensé. En cas de doute après paiement, vérifiez le marchand et le journal avant toute intervention manuelle.",
				Groupes:      []groupe{{Titre: "Budget quotidien", Cles: []string{"prix_max"}}},
			},
			"ferraillage": {
				Intro:        "Indiquez combien de vaisseaux garder par type.",
				Consequences: "Le ferraillage rend une partie du coût. Choisissez les planètes et les quantités à garder. Case vide = type ignoré. 0 = ferrailler tout ce type. Les lunes et les défenses sont exclues.",
				Groupes: []groupe{
					{Titre: "Objectifs communs", Note: "Activez « Toutes les planètes » pour garder les mêmes quantités partout.", Cles: []string{"toutes_planetes", "garder_202", "garder_203", "garder_208", "garder_209", "garder_210", "garder_212", "garder_217", "garder_219", "garder_204", "garder_205", "garder_206", "garder_207", "garder_211", "garder_213", "garder_214", "garder_215", "garder_218"}},
					{Titre: "Objectifs par planète", Note: "Désactivez « Toutes les planètes » pour régler chaque planète séparément.", Cles: []string{"par_planete"}},
					{Titre: rythme, Cles: []string{"intervalle_min", "intervalle_max"}},
				},
			},
			"debris": {
				Intro:        "Choisissez les champs à récolter et les seuils.",
				Consequences: "Recycleurs pour les débris de planète, éclaireurs pour l’espace profond. Utilise les vaisseaux disponibles. Respecte le sommeil.",
				Groupes: []groupe{
					{Titre: "Champs à récolter", Cles: []string{"champs_propres", "espace_profond"}},
					{Titre: "Seuils minimum", Cles: []string{"min_propres", "min_espace_profond"}},
					{Titre: "Rythme", Cles: []string{"slots_libres", "intervalle_min", "intervalle_max"}},
				},
			},
			"farm": {
				Intro:        "Réglez la portée et la flotte à envoyer.",
				Consequences: "Choisissez un départ et une portée. Le robot utilise les sondes et les cargos disponibles sur la planète de départ.",
				Groupes: []groupe{
					{Titre: "Départ et portée", Cles: []string{"origine", "portee", "exclure"}},
					{Titre: "Espionnage", Cles: []string{"sondes", "cibles_par_passage", "garder_rapport"}},
					{Titre: "Choix des cibles", Cles: []string{"ressources_min", "rang_max", "duree_vol_max"}},
					{Titre: "Flotte d'attaque", Cles: []string{"vitesse", "grands_cargos", "cargos_garder", "cargos_min", "surplus"}},
					{Titre: "Rythme", Cles: []string{"max_slots", "slots_libres", "intervalle_min", "intervalle_max"}},
				},
			},
			"banque": {
				Intro:        "Choisissez les lunes du trajet, les vaisseaux de la banque et les heures où elle peut être à quai.",
				Consequences: "La flotte cochée est envoyée en mission Stationner d'une lune à une autre, avec toutes les ressources de la lune, à chaque fois qu'elle se pose sur une lune du trajet (elle attend d'abord les rapatriements de cargos en route vers cette lune). Le vol est choisi pour arriver dans une heure autorisée du planning. Cela consomme du carburant. Rien ne part tant que deux lunes, un type de vaisseau et une heure du planning ne sont pas choisis. Les types non cochés ne bougent jamais. La commande /pause arrête la banque ; le sommeil l'arrête seulement si « Continuer pendant le sommeil » est éteint. Le rapatriement (éteint par défaut) envoie, depuis les planètes qui dépassent un des seuils, des grands transporteurs chargés de ressources vers la planète liée à la lune d'arrivée de la banque, puis de cette planète vers la lune juste avant la pose : dépense du carburant et engage de vrais vaisseaux ; la banque attend déjà les transports en route vers sa lune.",
				Groupes: []groupe{
					{Titre: "Arrêt ponctuel à quai", Note: "Choisissez une date et une heure serveur. Bogam vise une arrivée à trois minutes près, avec rappel si nécessaire. En cas de retard, il attend la pose. Une fois la flotte détectée sur une lune du trajet, Banque se désactive et vous avertit sur Discord si celui-ci est connecté. La flotte reste visible.", Cles: []string{"arret_quai"}},
					{Titre: "Reconnaissance des vols manuels", Note: "Une fois l’empreinte enregistrée, Bogam recherche automatiquement votre banque. Pendant la recherche, il programme un contrôle après 30 à 90 secondes et vérifie toutes les 15 secondes si ce délai est écoulé. Comptez environ deux minutes pour repérer un départ manuel. Une fois la banque repérée, le prochain contrôle est prévu quelques secondes après son arrivée, avec une attente maximale de 15 minutes. Pour consulter la liste immédiatement, cliquez sur « Lister les flottes en vol ».", Cles: []string{"vol_designe", "empreinte_vaisseau", "empreinte_quantite", "empreinte_minimum"}},
					{Titre: "Lunes du trajet", Note: "Cochez les lunes (trouvées par le scan de vos planètes) que la banque prend en compte. Elle vole de l'une à l'autre, jamais vers une planète.", Cles: []string{"lunes"}},
					{Titre: "Vaisseaux de la banque", Note: "Cochez les types de vaisseaux qui forment la banque : tous ceux posés sur une lune du trajet partent.", Cles: []string{"vaisseau_202", "vaisseau_203", "vaisseau_204", "vaisseau_205", "vaisseau_206", "vaisseau_207", "vaisseau_208", "vaisseau_209", "vaisseau_210", "vaisseau_211", "vaisseau_213", "vaisseau_214", "vaisseau_215", "vaisseau_218", "vaisseau_219"}},
					{Titre: "Planning : heures où la flotte peut être à quai", Note: "Allumez, jour par jour, les heures où la flotte a le droit d'être posée sur une lune. Le reste du temps elle doit être en vol : le robot choisit la lune et la vitesse pour que chaque vol finisse dans une heure allumée. Si aucun vol ne convient, il attend le prochain créneau. Seules les heures d'éveil du Sommeil sont modifiables.", Cles: []string{"semaine"}},
					{Titre: "Sommeil", Cles: []string{"agir_sommeil"}},
					{Titre: "Rapatriement vers la banque", Note: "Fonction indépendante de « Rapatrier vers la banque » de la tâche Cargos (n'allumez pas les deux). Une planète au-dessus d'un des seuils (les mêmes pour toutes les planètes) envoie tout vers la planète liée à la lune d'arrivée de la banque (grands transporteurs, mission Transporter) ; quelques minutes avant la pose, les cargos de cette planète portent les ressources sur la lune, autant d'allers-retours que nécessaire.", Cles: []string{"rapat_actif", "rapat_seuil_metal", "rapat_seuil_cristal", "rapat_seuil_deuterium"}},
					{Titre: "Rapatriement : marges et réserves", Cles: []string{"rapat_fenetre_min", "rapat_arrivee_marge_s", "rapat_avance_max_min", "rapat_pose_marge_s", "rapat_laisser", "rapat_slots_libres"}},
				},
			},
			defenses.Section: {
				Intro:        "Choisissez les défenses à maintenir sur chaque planète et sur chaque lune.",
				Consequences: "Les objectifs restent enregistrés après redémarrage. Le robot reconstruit les pertes, compte la file de production, respecte les prérequis, le sommeil et la pause. 0 = aucune construction pour ce type. Les boucliers sont limités à un exemplaire ; les missiles sont réservés aux planètes et à la capacité du silo.",
				Groupes:      groupesDefenses(),
			},
			"defense": {
				Intro:        "Choisissez la surveillance des attaques et le repli de la flotte.",
				Consequences: "Surveille les attaques et écrit une alerte dans le journal. Si un repli est choisi, la flotte y part : dépense du carburant. Rien ne part tant que la destination de repli n'est pas choisie.",
				Groupes: []groupe{
					{Titre: "Surveillance et alerte", Cles: []string{"ignorer_sondes", "liste_blanche", "alarme"}},
					{Titre: "Mise à l'abri de la flotte", Cles: []string{"destination", "ressources"}},
					{Titre: rythme, Cles: []string{"surveiller_sommeil", "intervalle_min", "intervalle_max"}},
				},
			},
			"colonisation": {
				Intro:        "Choisissez le départ et les zones à coloniser.",
				Consequences: "Dépense de vrais vaisseaux. Rien ne part tant que la planète de départ et les zones ne sont pas choisies.",
				Groupes: []groupe{
					{Titre: "Départ et zones", Cles: []string{"origine", "cibles", "position_aleatoire"}},
					{Titre: "Critères de la planète", Cles: []string{"cases_min", "temp_min", "temp_max"}},
					{Titre: "Réserves", Cles: []string{"planetes_libres", "slots_libres"}},
					{Titre: rythme, Cles: []string{"intervalle_min", "intervalle_max"}},
				},
			},
			"decouverte": {
				Intro:        "Choisissez la planète de départ des découvertes.",
				Consequences: "Dépense de vraies ressources. Rien ne part tant que la planète de départ n'est pas choisie.",
				Groupes: []groupe{
					{Titre: "Départ", Cles: []string{"origine"}},
					{Titre: "Limites", Cles: []string{"max_slots", "slots_libres", "max_echecs"}},
					{Titre: rythme, Cles: []string{"intervalle_min", "intervalle_max"}},
				},
			},
		},
	}
}

// pageHTML est la page servie : le modèle HTML (page.go) avec la présentation et les icônes officielles insérées.
var pageHTML = construirePage()

const (
	marquePresentation = "/*PRESENTATION*/null"
	marqueIcones       = "/*ICONES_SVG*/{}"
)

var correspondanceIcones = map[string]string{
	"slots":           "reg-vaisseaux",
	"sommeil":         "reg-sommeil",
	"batiments":       "reg-batiments",
	"centre_controle": "reg-centre-controle",
	"recherches":      "reg-recherches",
	"formes_de_vie":   "reg-formes-de-vie",
	"expeditions":     "reg-expeditions",
	"cargos":          "reg-cargos",
	"vaisseaux":       "reg-vaisseaux",
	"marche":          "reg-banque",
	"import_export":   "reg-banque",
	"ferraillage":     "reg-ferraillage",
	"debris":          "reg-debris",
	"farm":            "reg-farm",
	"banque":          "reg-banque",
	"defense":         "reg-defense",
	defenses.Section:  "reg-defense",
	"colonisation":    "reg-colonisation",
	"decouverte":      "reg-decouverte",
}

func construirePage() []byte {
	b, err := json.Marshal(presentationPage()) // les < > & sont échappés : sûr dans une balise script
	if err != nil {
		panic(err)
	}
	p := strings.Replace(page, marquePresentation, string(b), 1)
	p = strings.Replace(p, marqueIcones, habillage.IconesJSON(correspondanceIcones, 24), 1)
	return []byte(habillage.Habiller(p, "/reglage"))
}

func groupesDefenses() []groupe {
	groupes := []groupe{{Titre: "Objectifs sur toutes les planètes", Note: "Chaque planète maintient ces quantités avec ses propres ressources."}, {Titre: "Objectifs sur toutes les lunes", Note: "Chaque lune maintient ces quantités avec ses propres ressources. Les missiles ne sont pas disponibles sur les lunes."}}
	for _, d := range defenses.Types {
		groupes[0].Cles = append(groupes[0].Cles, defenses.Cle(false, d.ID))
		if d.ID != 502 && d.ID != 503 {
			groupes[1].Cles = append(groupes[1].Cles, defenses.Cle(true, d.ID))
		}
	}
	return append(groupes, groupe{Titre: rythme, Cles: []string{"intervalle"}})
}
