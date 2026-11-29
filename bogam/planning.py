"""Marche / arrêt du bot : un bouton On/Off (bandeau du haut) et un planning de la semaine (Réglages → Planning).

Le bot agit seulement si :
- le bouton du bandeau est sur On ;
- et, quand « Utiliser le planning » est coché, l'heure actuelle tombe dans une plage du jour.

Hors de ces conditions, Bogam ne fait plus rien tout seul : pas de clic de lancement, pas de surveillance de la session,
pas de passage de constructions. Ses réglages ne changent pas. Une action demandée à la main (par exemple « Lire mes
planètes ») reste possible, et un passage déjà commencé se termine.

Le planning : pour chaque jour (lundi à dimanche), une ou plusieurs plages « de HH:MM à HH:MM » pendant lesquelles le bot
est actif (tracées à la souris sur la barre du jour, ou écrites dans le champ : `06:30-12:00, 14:00-22:30`).
Un jour sans plage = bot inactif toute la journée (quand le planning est utilisé). Une plage ne passe pas minuit, mais une
plage qui finit à 24:00 et celle du lendemain qui commence à 00:00 se rejoignent : le bot ne s'arrête pas à minuit.

Décalage aléatoire (deux nombres de minutes saisis par l'utilisateur) : le début et la fin de CHAQUE plage sont décalés
d'un tirage indépendant, entre le minimum et le maximum, avant ou après l'heure écrite. Le tirage de la fin se fait au réveil,
celui du début de la plage suivante au moment où le bot s'arrête : on connaît donc toujours la prochaine heure. Un tirage,
une fois fait, ne change plus (il est gardé dans `planning_tirages.json`, même après un redémarrage). Enregistrer le planning
efface les tirages à venir : ils sont refaits avec les nouveaux réglages.

Les heures sont celles de Paris (le jeu est en français) : le conteneur est en UTC, on ne s'y fie pas.
Valeurs dans `<données>/reglages/planning.json`, relues à chaque utilisation. Sans fichier : bot allumé, planning non utilisé
(le comportement d'avant : Bogam travaille tout le temps), décalage de 1 à 60 minutes.
"""
import random
import re
import threading
from datetime import datetime, timedelta
from zoneinfo import ZoneInfo

from . import reglages

FICHIER = "planning.json"
FICHIER_TIRAGES = "planning_tirages.json"
FUSEAU = "Europe/Paris"
JOURS = ["lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi", "dimanche"]  # position = datetime.weekday()
PLAGES_MAX = 8  # par jour
DECALAGE_DEFAUT = (1, 60)  # minutes
DECALAGE_MAX = 120  # minutes
_HEURE = re.compile(r"^(24:00|([01]?\d|2[0-3]):([0-5]\d))$")
_PLAGE_TEXTE = re.compile(r"^\s*(\d{1,2}:\d{2})\s*[-–—]\s*(\d{1,2}:\d{2})\s*$")
FIN_JOURNEE = 24 * 60
_verrou = threading.Lock()  # un seul tirage à la fois (la page et les boucles de Bogam lisent en même temps)


def _maintenant() -> datetime:
    return datetime.now(ZoneInfo(FUSEAU))


def _naif(instant: datetime) -> datetime:
    """Heure de Paris sans fuseau : les calculs se font sur l'heure du mur (24:00 = minuit suivant)."""
    return instant.astimezone(ZoneInfo(FUSEAU)).replace(tzinfo=None) if instant.tzinfo else instant


def _minutes(texte) -> int | None:
    m = _HEURE.match(texte) if isinstance(texte, str) else None
    if not m:
        return None
    return FIN_JOURNEE if texte == "24:00" else int(texte.split(":")[0]) * 60 + int(texte.split(":")[1])


def _texte(minutes: int) -> str:
    return f"{minutes // 60:02d}:{minutes % 60:02d}"


def _plage(debut, fin) -> tuple[int, int] | None:
    """(début, fin) en minutes depuis minuit, ou None si la plage est invalide. Une fin à 00:00 = minuit (24:00)."""
    d, f = _minutes(debut), _minutes(fin)
    if d is None or f is None:
        return None
    if f == 0 and d > 0:
        f = FIN_JOURNEE
    return (d, f) if d < f else None


def _fichier() -> dict:
    return reglages._lire_fichier(FICHIER)


def allume() -> bool:
    valeur = _fichier().get("allume")
    return valeur if isinstance(valeur, bool) else True


def planning_suivi() -> bool:
    return _fichier().get("planning_actif") is True


def decalage() -> tuple[int, int]:
    """(minimum, maximum) du décalage aléatoire, en minutes (valeur par défaut si absent ou invalide)."""
    brut = _fichier().get("decalage")
    brut = brut if isinstance(brut, dict) else {}
    mini, maxi = brut.get("min"), brut.get("max")
    valides = all(isinstance(v, int) and not isinstance(v, bool) and 0 <= v <= DECALAGE_MAX for v in (mini, maxi))
    return (mini, maxi) if valides and mini <= maxi else DECALAGE_DEFAUT


def decalage_champs() -> tuple[str, str]:
    return tuple(str(v) for v in decalage())


def jours() -> dict[str, list[tuple[str, str]]]:
    """{jour: [(début, fin), ...]} en texte « HH:MM » (« 24:00 » = minuit), triées ; les plages invalides du fichier sont ignorées."""
    brut = _fichier().get("jours")
    brut = brut if isinstance(brut, dict) else {}
    sortie = {}
    for jour in JOURS:
        plages = []
        for p in brut.get(jour) if isinstance(brut.get(jour), list) else []:
            valide = _plage(p.get("debut"), p.get("fin")) if isinstance(p, dict) else None
            if valide:
                plages.append(valide)
        sortie[jour] = [(_texte(d), _texte(f)) for d, f in sorted(plages)]
    return sortie


def textes() -> dict[str, str]:
    """{jour: « 06:30-12:00, 14:00-22:30 »} : ce que le champ de chaque jour affiche."""
    return {jour: ", ".join(f"{d}-{f}" for d, f in plages) for jour, plages in jours().items()}


def _plages_du_jour(jour: str) -> list[tuple[int, int]]:
    return sorted(p for d, f in jours()[jour] if (p := _plage(d, f)))


# --- Plages et décalages ---------------------------------------------------------------------------


def _plages_autour(maintenant: datetime) -> list[tuple[datetime, datetime]]:
    """Les plages écrites, mises bout à bout sur une ligne de temps : 24:00 un jour et 00:00 le lendemain se rejoignent.
    Renvoie des (début, fin) en heure du mur, autour d'aujourd'hui (une semaine avant, deux après)."""
    minuit = maintenant.replace(hour=0, minute=0, second=0, microsecond=0)
    brutes = []
    for decalage_jour in range(-7, 15):
        jour = minuit + timedelta(days=decalage_jour)
        for debut, fin in _plages_du_jour(JOURS[jour.weekday()]):
            brutes.append((jour + timedelta(minutes=debut), jour + timedelta(minutes=fin)))
    brutes.sort()
    jointes: list[tuple[datetime, datetime]] = []
    for debut, fin in brutes:
        if jointes and debut <= jointes[-1][1]:
            jointes[-1] = (jointes[-1][0], max(jointes[-1][1], fin))
        else:
            jointes.append((debut, fin))
    return jointes


def _toute_la_semaine() -> bool:
    for jour in JOURS:
        plages = _plages_du_jour(jour)
        if not plages or plages[0][0] != 0 or plages[-1][1] != FIN_JOURNEE:
            return False
        if any(a[1] < b[0] for a, b in zip(plages, plages[1:])):
            return False
    return True


def _borne(duree: timedelta | None) -> int:
    """Décalage maximal (minutes) permis dans un intervalle : au plus la moitié, pour que deux bords ne se croisent jamais."""
    if duree is None:
        return 10**6
    return max(0, (int(duree.total_seconds() // 60) - 2) // 2)


def _tirage(genre: str, nominal: datetime, avant: timedelta | None, apres: timedelta | None, maintenant: datetime) -> int:
    """Décalage (minutes, négatif = plus tôt) du bord `genre` (« debut » ou « fin ») prévu à l'heure `nominal`.
    Tiré une seule fois au hasard (minimum à maximum, avant ou après), puis gardé."""
    cle = f"{genre}-{nominal:%Y-%m-%dT%H:%M}"
    with _verrou:
        tirages = reglages._lire_fichier(FICHIER_TIRAGES)
        deja = tirages.get(cle)
        if isinstance(deja, int) and not isinstance(deja, bool):
            return deja
        mini, maxi = decalage()
        valeur = random.randint(mini, maxi) * random.choice((-1, 1))
        valeur = max(-_borne(avant), min(_borne(apres), valeur))
        limite = f"{maintenant - timedelta(days=10):%Y-%m-%dT%H:%M}"
        tirages = {k: v for k, v in tirages.items() if k.split("-", 1)[-1] >= limite}  # on oublie les vieux tirages
        tirages[cle] = valeur
        reglages._ecrire_fichier(FICHIER_TIRAGES, tirages)
        return valeur


def _oublier_tirages_futurs(maintenant: datetime) -> None:
    """Après un changement du planning : les tirages déjà passés restent (le bot n'est pas dérangé), les autres sont refaits."""
    with _verrou:
        tirages = reglages._lire_fichier(FICHIER_TIRAGES)
        limite = f"{maintenant:%Y-%m-%dT%H:%M}"
        gardes = {k: v for k, v in tirages.items() if k.split("-", 1)[-1] <= limite}
        if gardes != tirages:
            reglages._ecrire_fichier(FICHIER_TIRAGES, gardes)


def _etat(maintenant: datetime) -> dict:
    """{"actif", "reprise", "arret"} : le bot est-il dans une plage (décalages compris), et quand reprend-il / s'arrête-t-il.
    Le décalage du début d'une plage est tiré quand on arrive à lui, celui de la fin quand la plage commence."""
    if _toute_la_semaine():
        return {"actif": True, "reprise": None, "arret": None}
    plages = _plages_autour(maintenant)
    marge = timedelta(minutes=2 * DECALAGE_MAX + 2)
    for i, (debut, fin) in enumerate(plages):
        if fin + marge < maintenant:
            continue
        avant = debut - plages[i - 1][1] if i > 0 else None
        apres = plages[i + 1][0] - fin if i + 1 < len(plages) else None
        reel_debut = debut + timedelta(minutes=_tirage("debut", debut, avant, fin - debut, maintenant))
        if maintenant < reel_debut:
            return {"actif": False, "reprise": reel_debut, "arret": None}
        reel_fin = fin + timedelta(minutes=_tirage("fin", fin, fin - debut, apres, maintenant))
        if maintenant < reel_fin:
            return {"actif": True, "reprise": None, "arret": reel_fin}
    return {"actif": False, "reprise": None, "arret": None}


# --- Ce que le reste de Bogam demande -------------------------------------------------------------


def en_marche(maintenant: datetime | None = None) -> bool:
    """Le bot a-t-il le droit d'agir en ce moment ? (bouton sur On, et dans une plage si le planning est utilisé)"""
    if not allume():
        return False
    if not planning_suivi():
        return True
    return _etat(_naif(maintenant or _maintenant()))["actif"]


def autorise(hors_planning: bool = False, maintenant: datetime | None = None) -> bool:
    """Comme `en_marche`, sauf pour une fonctionnalité réglée « même hors planning » : seul le bouton On/Off du bandeau compte alors."""
    return allume() if hors_planning else en_marche(maintenant)


def _quand(instant: datetime, maintenant: datetime) -> str:
    ecart = (instant.date() - maintenant.date()).days
    jour = "aujourd'hui" if ecart == 0 else "demain" if ecart == 1 else JOURS[instant.weekday()]
    return f"{jour} à {instant:%H:%M}"


def statut(maintenant: datetime | None = None) -> dict:
    """Ce que le bandeau et la page Planning affichent : {allume, planning_suivi, en_marche, texte}."""
    maintenant = _naif(maintenant or _maintenant())
    on, suivi = allume(), planning_suivi()
    etat = _etat(maintenant) if suivi else {"actif": True, "reprise": None, "arret": None}
    marche = on and etat["actif"]
    if not on:
        texte = "Bot éteint : il ne fait rien tant que le bouton n'est pas sur On."
    elif marche:
        texte = "Bot en marche" + (" (dans une plage du planning)." if suivi else ".")
        if etat["arret"]:
            texte += f" Arrêt prévu {_quand(etat['arret'], maintenant)}."
    else:
        texte = "En pause : hors des plages du planning. " + (
            f"Reprise {_quand(etat['reprise'], maintenant)}." if etat["reprise"]
            else "Aucune plage n'est définie : il ne reprendra pas seul."
        )
    return {"allume": on, "planning_suivi": suivi, "en_marche": marche, "texte": texte}


def raison_pause(hors_planning: bool = False) -> str:
    """Courte phrase pour les écrans de suivi, ou « » si le bot a le droit d'agir.
    `hors_planning` : la fonctionnalité agit même hors des plages du planning (seul le bouton On/Off l'arrête)."""
    s = statut()
    if s["en_marche"] or (hors_planning and s["allume"]):
        return ""
    return "bot éteint (bouton du bandeau)" if not s["allume"] else "hors des plages du planning"


def regler_allume(valeur: bool) -> None:
    """Bouton du bandeau : seul l'interrupteur change, le planning est gardé tel quel."""
    donnees = _fichier()
    donnees["allume"] = bool(valeur)
    reglages._ecrire_fichier(FICHIER, donnees)


# --- Saisie de la page ---------------------------------------------------------------------------


def textes_depuis_formulaire(formulaire) -> dict[str, str]:
    """Le texte tapé (ou tracé) pour chaque jour : champs `plages-<jour>`."""
    return {jour: str(formulaire.get(f"plages-{jour}", "")).strip() for jour in JOURS}


def _lire_texte(jour: str, texte: str) -> tuple[list[tuple[str, str]], list[str]]:
    """« 06:30-12:00, 14:00-22:30 » → ([("06:30", "12:00"), ("14:00", "22:30")], erreurs)."""
    plages, erreurs = [], []
    for morceau in (m for m in re.split(r"[;,]", texte) if m.strip()):
        m = _PLAGE_TEXTE.match(morceau)
        if not m:
            erreurs.append(f"{jour.capitalize()} : « {morceau.strip()} » n'est pas une plage (écrivez par exemple 06:30-22:30).")
            continue
        plages.append(tuple(f"{int(h):02d}:{mn}" for h, mn in (x.split(":") for x in m.groups())))
    return plages, erreurs


def _verifier_decalage(decalage_saisi) -> tuple[tuple[int, int] | None, list[str]]:
    message = (f"Décalage aléatoire : deux nombres entiers de minutes entre 0 et {DECALAGE_MAX}, "
               "le premier au plus égal au second.")
    try:
        valeurs = [str(v).strip() for v in decalage_saisi]
        if len(valeurs) != 2 or not all(v.isascii() and v.isdigit() for v in valeurs):
            return None, [message]
        mini, maxi = int(valeurs[0]), int(valeurs[1])
    except TypeError:
        return None, [message]
    if not 0 <= mini <= maxi <= DECALAGE_MAX:
        return None, [message]
    return (mini, maxi), []


def enregistrer(suivre: bool, saisie: dict, decalage_saisi=None) -> None:
    """Vérifie le planning puis l'enregistre. Rien n'est écrit si une plage ou le décalage est refusé.
    `saisie[jour]` : le texte du champ (« 06:30-12:00, 14:00-22:30 ») ou une liste de (début, fin).
    `decalage_saisi` : (minimum, maximum) en minutes, ou None pour ne pas le changer.
    Le bouton On/Off n'est pas touché."""
    erreurs, propres = [], {}
    for jour in JOURS:
        plages = saisie.get(jour, [])
        if isinstance(plages, str):
            plages, e = _lire_texte(jour, plages)
            erreurs += e
        valides = []
        if len(plages) > PLAGES_MAX:
            erreurs.append(f"{jour.capitalize()} : {PLAGES_MAX} plages au plus.")
        for debut, fin in plages:
            p = _plage(debut, fin)
            if p is None:
                erreurs.append(
                    f"{jour.capitalize()} : la plage « {debut or '?'} → {fin or '?'} » est refusée "
                    "(il faut deux heures HH:MM, la fin après le début ; fin à 24:00 ou 00:00 = minuit)."
                )
            else:
                valides.append(p)
        valides.sort()
        for (_, fin_a), (debut_b, _) in zip(valides, valides[1:]):
            if debut_b < fin_a:
                erreurs.append(f"{jour.capitalize()} : deux plages se chevauchent.")
                break
        propres[jour] = [{"debut": _texte(d), "fin": _texte(f)} for d, f in valides]
    nouveau_decalage = None
    if decalage_saisi is not None:
        nouveau_decalage, e = _verifier_decalage(decalage_saisi)
        erreurs += e
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    donnees = _fichier()  # on garde le bouton On/Off et les clés qui ne sont pas dans la page
    donnees.update(planning_actif=bool(suivre), jours=propres)
    if nouveau_decalage:
        donnees["decalage"] = {"min": nouveau_decalage[0], "max": nouveau_decalage[1]}
    reglages._ecrire_fichier(FICHIER, donnees)
    _oublier_tirages_futurs(_naif(_maintenant()))
