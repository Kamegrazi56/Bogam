"""Fonctionnalités de Bogam : un interrupteur et un délai aléatoire, réglés dans le menu de chacune.

Dix fonctionnalités tournent en arrière-plan, chacune avec sa page dans « Réglages » :
- `lancement` : lancement automatique du serveur dans le lobby (interrupteur seulement : il regarde le lobby
  toutes les 3 secondes, un délai technique qui ne se règle pas) ;
- `surveillance` : vérification que la session de jeu est valide, et relance du serveur si elle est perdue ;
- `constructions` : passages des constructions automatiques ;
- `expeditions` : envoi automatique de flottes en expédition pour remplir les slots libres ;
- `recherche` : lancement automatique des recherches (une file commune à toutes les planètes) jusqu'au niveau voulu ;
- `recherche_vie` : lancement automatique des recherches de formes de vie, une file indépendante par planète ;
- `decouverte_vie` : découverte (gain d'artefacts) : un vaisseau d'exploration par position, en parcourant la galaxie système par système ;
- `import_export` : Marchands → Import / export : payer l'offre du jour avec la ressource choisie, puis récupérer l'objet ;
- `ferrailleur` : Marchands → Ferrailleur : ferrailler les vaisseaux qui dépassent le nombre à garder sur chaque planète ;
- `banque_flotte` : renvoyer de lune en lune la flotte « banque » dès qu'elle arrive (elle ne vole jamais vers une planète) ;
  elle peut tourner même hors des plages du planning (réglage de sa page). À quai, elle est surveillée toutes les 20 à 40 s :
  si sa lune est attaquée, elle repart tout de suite vers une autre lune (pas de réglage dédié : suit l'interrupteur de la banque).
  Regroupement des ressources (réglage facultatif de sa page, GRAZI-93) : les autres planètes envoient leurs ressources vers la planète
  de la lune d'arrivée au moment où la banque arrive, puis, la banque à quai, les transporteurs les montent sur la lune avant son départ.
  Dépense (réglage facultatif de sa page, GRAZI-94) : si la planète de la lune a une construction qui manque de ressources, des vaisseaux de la
  banque les lui portent (avec une marge par planète), Constructions la lance, et la banque attend leur retour avant de repartir.

Sur sa page, chaque fonctionnalité a une carte avec :
- un interrupteur (allumée / éteinte) ;
- pour la surveillance et les constructions, un délai **aléatoire** : « Relancer toutes les X h Y min à X h Y min ».
  Entre deux passages, Bogam attend une durée tirée au hasard entre ces deux bornes (même valeur : délai fixe) ;
- le prochain et le dernier passage, avec ce qui a été fait ;
- pour celles qui ont un délai, un bouton « Forcer le passage » : le prochain passage a lieu tout de suite au lieu
  d'attendre la fin du délai (interrupteur, bot On/Off et planning toujours respectés).

Les valeurs sont dans `<données>/reglages/fonctionnalites.json` (délais en secondes), relues à chaque utilisation.
L'interrupteur des constructions reste dans `constructions.json` : un seul endroit où il est enregistré.
Sans fichier, les valeurs par défaut reprennent le comportement d'avant (délais fixes).
Le suivi (prochain / dernier passage) est gardé en mémoire : il repart de zéro au redémarrage.
"""
import random
import time

from . import construction, planning, reglages
from . import journal as journal_commun

FICHIER = "fonctionnalites.json"
DELAI_MIN = 60  # secondes : 1 minute
DELAI_MAX = 86400  # 24 h

FONCTIONNALITES = [
    {
        "id": "lancement",
        "rubrique": "Connexion",
        "titre": "Lancement du serveur",
        "intro": "Cliquer tout seul sur « Jouer » pour le serveur réglé dans Compte principal, quand le lobby est connecté.",
        "aide": "Éteint : Bogam ne lance rien tout seul, ni à l'ouverture du navigateur, ni au démarrage du conteneur, ni après une session perdue.",
        "avec_delai": False,
        "defaut": {"actif": True, "delai_min": 3, "delai_max": 3},
    },
    {
        "id": "surveillance",
        "rubrique": "Connexion",
        "titre": "Surveillance de la session",
        "intro": "Vérifier que le jeu accepte encore la session et, sinon, relancer le serveur.",
        "aide": "Éteinte : pas de vérification ni de relance. La relance passe par le lancement du serveur : il doit être allumé aussi.",
        "avec_delai": True,
        "defaut": {"actif": True, "delai_min": 60, "delai_max": 60},
    },
    {
        "id": "constructions",
        "rubrique": "Économie",
        "titre": "Constructions",
        "intro": "Monter des bâtiments jusqu'au niveau voulu, planète par planète.",
        "aide": "Éteintes : rien n'est construit (la lecture des planètes reste possible).",
        "avec_delai": True,
        "defaut": {"actif": False, "delai_min": 300, "delai_max": 300},
    },
    {
        "id": "expeditions",
        "rubrique": "Flotte",
        "titre": "Expéditions",
        "intro": "Remplir les slots d'expédition libres en envoyant la flotte réglée en position 16, depuis les planètes de départ choisies.",
        "aide": "Éteintes : aucune flotte n'est envoyée.",
        "avec_delai": True,
        "defaut": {"actif": False, "delai_min": 600, "delai_max": 600},
    },
    {
        "id": "recherche",
        "rubrique": "Économie",
        "titre": "Recherche",
        "intro": "Lancer les recherches jusqu'au niveau voulu. La file de recherche est commune à toutes les planètes : une seule recherche à la fois.",
        "aide": "Éteinte : aucune recherche n'est lancée.",
        "avec_delai": True,
        "defaut": {"actif": False, "delai_min": 600, "delai_max": 600},
    },
    {
        "id": "recherche_vie",
        "rubrique": "Économie",
        "titre": "Recherches formes de vie",
        "intro": "Lancer les recherches des formes de vie jusqu'au niveau voulu. Chaque planète a sa propre file : une recherche à la fois par planète.",
        "aide": "Éteintes : aucune recherche de forme de vie n'est lancée.",
        "avec_delai": True,
        "defaut": {"actif": False, "delai_min": 600, "delai_max": 600},
    },
    {
        "id": "decouverte_vie",
        "rubrique": "Flotte",
        "titre": "Découverte formes de vie",
        "intro": "Gagner des artefacts : depuis la planète choisie, parcourir la galaxie système par système et envoyer un vaisseau d'exploration sur chaque position que le jeu propose.",
        "aide": "Éteinte : aucun vaisseau d'exploration n'est envoyé.",
        "avec_delai": True,
        "defaut": {"actif": False, "delai_min": 1800, "delai_max": 1800},
    },
    {
        "id": "import_export",
        "rubrique": "Économie",
        "titre": "Import / export",
        "intro": "Chez les marchands (Import / export) : payer l'offre du jour avec la ressource choisie, prise sur la planète choisie, puis récupérer l'objet.",
        "aide": "Éteint : rien n'est payé ni récupéré.",
        "avec_delai": True,
        "defaut": {"actif": False, "delai_min": 3600, "delai_max": 3600},
    },
    {
        "id": "ferrailleur",
        "rubrique": "Flotte",
        "titre": "Ferrailleur",
        "intro": "Chez les marchands (Ferrailleur) : ferrailler les vaisseaux qui dépassent le nombre à garder réglé pour chaque planète.",
        "aide": "Éteint : aucun vaisseau n'est ferraillé.",
        "avec_delai": True,
        "defaut": {"actif": False, "delai_min": 3600, "delai_max": 3600},
    },
    {
        "id": "banque_flotte",
        "rubrique": "Flotte",
        "titre": "Banque flotte",
        "intro": "Protéger vos ressources en gardant la flotte « banque » en vol : dès qu'elle arrive sur une des lunes choisies, la renvoyer vers une autre lune, choisie au hasard, à une vitesse au hasard.",
        "aide": "Éteinte : aucune flotte n'est renvoyée.",
        "avec_delai": True,
        "defaut": {"actif": False, "delai_min": 300, "delai_max": 300},
    },
]
PAR_ID = {f["id"]: f for f in FONCTIONNALITES}


def fonctionnalite(fonction_id: str) -> dict:
    if fonction_id not in PAR_ID:
        raise reglages.ErreurReglages(["Fonctionnalité inconnue."])
    return PAR_ID[fonction_id]


def _fichier() -> dict:
    return reglages._lire_fichier(FICHIER)


def _delai_valide(valeur) -> int | None:
    if isinstance(valeur, bool) or not isinstance(valeur, int) or not 1 <= valeur <= DELAI_MAX:
        return None
    return valeur


def etat(fonction_id: str) -> dict:
    """{"actif", "delai_min", "delai_max"} actuels, en secondes (valeur par défaut si absente ou invalide)."""
    defaut = PAR_ID[fonction_id]["defaut"]
    brut = _fichier().get(fonction_id)
    brut = brut if isinstance(brut, dict) else {}
    mini = _delai_valide(brut.get("delai_min"))
    maxi = _delai_valide(brut.get("delai_max"))
    if mini is None or maxi is None or mini > maxi:
        mini, maxi = defaut["delai_min"], defaut["delai_max"]
    if fonction_id == "constructions":
        actif = construction.objectifs()["actif"]  # un seul endroit où cet interrupteur est enregistré
    else:
        actif = brut["actif"] if isinstance(brut.get("actif"), bool) else defaut["actif"]
    return {"actif": actif, "delai_min": mini, "delai_max": maxi}


def hors_planning(fonction_id: str) -> bool:
    """Cette fonctionnalité agit-elle même hors des plages du planning ? (seule la banque flotte a ce réglage ; le bouton On/Off du bandeau l'arrête toujours)"""
    return fonction_id == "banque_flotte" and reglages._lire_fichier("banque_flotte.json").get("hors_planning") is True


def actif(fonction_id: str) -> bool:
    return etat(fonction_id)["actif"]


def delai(fonction_id: str) -> float:
    """Durée à attendre avant le prochain passage : tirée au hasard entre le minimum et le maximum réglés."""
    e = etat(fonction_id)
    return random.uniform(e["delai_min"], e["delai_max"])


def valeurs_formulaire(fonction_id: str) -> dict:
    """Ce que le formulaire affiche : interrupteur et délais en heures / minutes."""
    e = etat(fonction_id)
    h_min, m_min = divmod(e["delai_min"] // 60, 60)
    h_max, m_max = divmod(e["delai_max"] // 60, 60)
    return {"actif": "1" if e["actif"] else "", "h_min": str(h_min), "m_min": str(m_min), "h_max": str(h_max), "m_max": str(m_max)}


def _entier(texte, maximum: int) -> int | None:
    texte = str(texte).strip()
    if not texte.isascii() or not texte.isdigit() or int(texte) > maximum:
        return None
    return int(texte)


def enregistrer(fonction_id: str, saisie: dict) -> None:
    """Vérifie la saisie de la carte puis l'enregistre. Rien n'est écrit si une valeur est refusée.

    Clés : `actif` ("1" = allumée) ; pour une fonctionnalité à délai : `h_min`, `m_min`, `h_max`, `m_max`
    (heures entières, minutes de 0 à 59). Le délai doit aller de 1 minute à 24 h, minimum <= maximum."""
    f = fonctionnalite(fonction_id)
    nouvelles = {"actif": saisie.get("actif") == "1"}
    if f["avec_delai"]:
        bornes, erreurs = {}, []
        for cle, libelle in (("min", "minimum"), ("max", "maximum")):
            h, m = _entier(saisie.get(f"h_{cle}", ""), 24), _entier(saisie.get(f"m_{cle}", ""), 59)
            if h is None or m is None:
                erreurs.append(f"Le délai {libelle} doit être en heures (0 à 24) et minutes (0 à 59), en nombres entiers.")
            else:
                bornes[f"delai_{cle}"] = (h * 60 + m) * 60
        for cle, secondes in bornes.items():
            if not DELAI_MIN <= secondes <= DELAI_MAX:
                erreurs.append(f"Le délai {'minimum' if cle == 'delai_min' else 'maximum'} doit aller de 1 minute à 24 heures.")
        if not erreurs and bornes["delai_min"] > bornes["delai_max"]:
            erreurs.append("Le délai minimum ne peut pas dépasser le délai maximum.")
        if erreurs:
            raise reglages.ErreurReglages(erreurs)
        nouvelles.update(bornes)
    donnees = _fichier()  # on garde les clés qui ne sont pas dans la page
    if fonction_id == "constructions":
        construction.enregistrer_actif(nouvelles.pop("actif"))
    ancien = donnees.get(fonction_id) if isinstance(donnees.get(fonction_id), dict) else {}
    donnees[fonction_id] = {**ancien, **nouvelles}
    reglages._ecrire_fichier(FICHIER, donnees)


# --- Suivi : prochain et dernier passage (en mémoire) -----------------------------------------

_suivi: dict[str, dict] = {}


def reinitialiser_suivi() -> None:
    _suivi.clear()
    _forces.clear()


# --- Forcer le passage : ne pas attendre la fin du délai ---------------------------------------

FORCAGE_VALIDITE = 600  # secondes : une demande non prise en compte (jeu fermé, bot en pause...) est oubliée après 10 min
_forces: dict[str, float] = {}  # fonctionnalité -> instant (monotonic) de la demande


def forcer(fonction_id: str) -> None:
    """Demande un passage tout de suite, sans attendre la fin du délai. Les interrupteurs, le bot On/Off et le planning restent respectés."""
    if not fonctionnalite(fonction_id)["avec_delai"]:
        raise reglages.ErreurReglages(["Cette fonctionnalité n'a pas de délai à passer."])
    _forces[fonction_id] = time.monotonic()


def forcage_demande(fonction_id: str) -> bool:
    demande = _forces.get(fonction_id)
    if demande is not None and time.monotonic() - demande > FORCAGE_VALIDITE:
        del _forces[fonction_id]
        return False
    return demande is not None


def consommer_forcage(fonction_id: str) -> None:
    """Le passage forcé a commencé : la demande est faite."""
    _forces.pop(fonction_id, None)


def planifier(fonction_id: str, dans_secondes: float) -> None:
    """Note que le prochain passage aura lieu dans `dans_secondes`."""
    _suivi.setdefault(fonction_id, {})["prochain"] = time.time() + dans_secondes


def noter_passage(fonction_id: str, resume: str) -> None:
    """Note qu'un passage vient d'avoir lieu, et ce qu'il a fait."""
    _suivi.setdefault(fonction_id, {}).update(dernier=time.time(), resume=resume)
    if not (fonction_id == "surveillance" and resume == "session valide"):  # la vérification de routine ne remplit pas le journal
        journal_commun.ajouter(fonctionnalite(fonction_id)["titre"], f"Passage terminé : {resume}.")


def _duree(secondes: float) -> str:
    minutes = max(1, round(secondes / 60))
    if minutes < 60:
        return f"{minutes} min"
    heures, reste = divmod(minutes, 60)
    return f"{heures} h {reste:02d}" if reste else f"{heures} h"


def texte_suivi(fonction_id: str, maintenant: float | None = None) -> str:
    """Phrase affichée sous la carte : prochain passage, dernier passage et son résultat."""
    maintenant = time.time() if maintenant is None else maintenant
    s = _suivi.get(fonction_id, {})
    if not actif(fonction_id):
        prochain = "aucun (éteinte)"
    elif pause := planning.raison_pause(hors_planning(fonction_id)):
        prochain = f"en pause ({pause})"
    elif forcage_demande(fonction_id):
        prochain = "forcé, dans quelques secondes"
    elif s.get("prochain") is None:
        prochain = "dès que le jeu est ouvert"
    elif s["prochain"] <= maintenant:
        prochain = "maintenant"
    else:
        prochain = f"dans {_duree(s['prochain'] - maintenant)}"
    if s.get("dernier") is None:
        dernier = "aucun depuis le démarrage"
    else:
        dernier = f"il y a {_duree(maintenant - s['dernier'])}" + (f" — {s['resume']}" if s.get("resume") else "")
    return f"Prochain passage : {prochain} · Dernier passage : {dernier}"
