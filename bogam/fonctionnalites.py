"""Fonctionnalités de Bogam : un interrupteur et un délai aléatoire pour chacune.

Trois fonctionnalités tournent en arrière-plan :
- `lancement` : lancement automatique du serveur dans le lobby ;
- `surveillance` : vérification que la session de jeu est valide, et relance du serveur si elle est perdue ;
- `constructions` : passages des constructions automatiques.

Pour chacune, la page « Réglages → Fonctionnalités » règle :
- un interrupteur (allumé / éteint) ;
- un délai **aléatoire** : entre deux passages, Bogam attend une durée tirée au hasard entre un minimum et
  un maximum (en secondes), pour ne pas agir à intervalle fixe. Minimum = maximum : délai fixe.

Les valeurs sont dans `<données>/reglages/fonctionnalites.json`, relues à chaque utilisation. L'interrupteur des
constructions reste dans `constructions.json` (le même que celui de Réglages → Constructions) : un seul endroit
où il est enregistré. Sans fichier, les valeurs par défaut reprennent le comportement d'avant (délais fixes).
"""
import random

from . import construction, reglages

FICHIER = "fonctionnalites.json"
DELAI_MIN = 1  # secondes
DELAI_MAX = 86400  # 24 h

FONCTIONNALITES = [
    {
        "id": "lancement",
        "titre": "Lancement automatique du serveur",
        "aide": "Quand le navigateur de l'onglet Écran est sur le lobby et connecté, Bogam clique sur « Jouer » pour le "
                "« Serveur à lancer » (Réglages → Compte principal). Éteint : il ne lance rien tout seul, ni au "
                "démarrage du conteneur, ni après une session perdue. Le délai est celui entre deux recherches du serveur dans le lobby.",
        "defaut": {"actif": True, "delai_min": 3, "delai_max": 3},
    },
    {
        "id": "surveillance",
        "titre": "Surveillance de la session de jeu",
        "aide": "Vérifie que le jeu accepte encore la session et, sinon, relance le serveur. Elle utilise le lancement "
                "automatique : il doit être allumé. Le délai est celui entre deux vérifications.",
        "defaut": {"actif": True, "delai_min": 60, "delai_max": 60},
    },
    {
        "id": "constructions",
        "titre": "Constructions automatiques",
        "aide": "Améliore les bâtiments jusqu'aux objectifs réglés dans Réglages → Constructions. Éteint : rien n'est "
                "construit (la lecture des planètes reste possible). Le délai est celui entre deux passages.",
        "defaut": {"actif": False, "delai_min": 300, "delai_max": 300},
    },
]
PAR_ID = {f["id"]: f for f in FONCTIONNALITES}


def _fichier() -> dict:
    return reglages._lire_fichier(FICHIER)


def _delai_valide(valeur) -> int | None:
    if isinstance(valeur, bool) or not isinstance(valeur, int) or not DELAI_MIN <= valeur <= DELAI_MAX:
        return None
    return valeur


def etat(fonction_id: str) -> dict:
    """{"actif", "delai_min", "delai_max"} actuels (valeur par défaut si absente ou invalide)."""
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


def actif(fonction_id: str) -> bool:
    return etat(fonction_id)["actif"]


def delai(fonction_id: str) -> float:
    """Durée à attendre avant le prochain passage : tirée au hasard entre le minimum et le maximum réglés."""
    e = etat(fonction_id)
    return random.uniform(e["delai_min"], e["delai_max"])


def etats() -> dict:
    return {f["id"]: etat(f["id"]) for f in FONCTIONNALITES}


def _lire_saisie(f: dict, saisie: dict) -> tuple[dict, list[str]]:
    """Valeurs de la saisie pour la fonctionnalité `f` (cases du formulaire) et les erreurs trouvées."""
    fid, erreurs, delais = f["id"], [], {}
    for cle, libelle in (("delai_min", "délai minimum"), ("delai_max", "délai maximum")):
        texte = str(saisie.get(f"{cle}-{fid}", "")).strip()
        if not texte.isascii() or not texte.isdigit() or not DELAI_MIN <= int(texte) <= DELAI_MAX:
            erreurs.append(f"{f['titre']} : le {libelle} doit être un nombre entier de secondes, de {DELAI_MIN} à {DELAI_MAX}.")
        else:
            delais[cle] = int(texte)
    if len(delais) == 2 and delais["delai_min"] > delais["delai_max"]:
        erreurs.append(f"{f['titre']} : le délai minimum ne peut pas dépasser le délai maximum.")
    return {"actif": saisie.get(f"actif-{fid}") == "1", **delais}, erreurs


def enregistrer(saisie: dict) -> None:
    """Vérifie toute la saisie puis l'enregistre. Rien n'est écrit si une valeur est refusée.

    Clés attendues : `actif-<id>` ("1" = allumé), `delai_min-<id>` et `delai_max-<id>` (secondes entières)."""
    nouvelles, erreurs = {}, []
    for f in FONCTIONNALITES:
        valeurs, e = _lire_saisie(f, saisie)
        nouvelles[f["id"]] = valeurs
        erreurs += e
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    _ecrire(nouvelles)


def _ecrire(nouvelles: dict) -> None:
    donnees = _fichier()  # on garde les clés qui ne sont pas dans la page
    for fid, v in nouvelles.items():
        if fid == "constructions":
            construction.enregistrer_actif(v["actif"])
            v = {k: x for k, x in v.items() if k != "actif"}
        else:
            v = dict(v)
        donnees[fid] = v
    reglages._ecrire_fichier(FICHIER, donnees)


def restaurer_defaut() -> None:
    _ecrire({f["id"]: dict(f["defaut"]) for f in FONCTIONNALITES})


def saisie_depuis(etats_: dict) -> dict:
    """Valeurs affichées dans le formulaire, à partir d'états : {clé de case: texte}."""
    sortie = {}
    for fid, e in etats_.items():
        sortie[f"actif-{fid}"] = "1" if e["actif"] else ""
        sortie[f"delai_min-{fid}"] = str(e["delai_min"])
        sortie[f"delai_max-{fid}"] = str(e["delai_max"])
    return sortie
