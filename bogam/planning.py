"""Marche / arrêt du bot : un bouton On/Off (bandeau du haut) et un planning de la semaine (Réglages → Planning).

Le bot agit seulement si :
- le bouton du bandeau est sur On ;
- et, quand « Suivre le planning » est coché, l'heure actuelle tombe dans une plage du jour.

Hors de ces conditions, Bogam ne fait plus rien tout seul : pas de clic de lancement, pas de surveillance de la session,
pas de passage de constructions. Ses réglages ne changent pas. Une action demandée à la main (par exemple « Lire mes
planètes ») reste possible, et un passage déjà commencé se termine.

Le planning : pour chaque jour (lundi à dimanche), des plages « de HH:MM à HH:MM » pendant lesquelles le bot est actif.
Un jour sans plage = bot inactif toute la journée (quand le planning est suivi). Une plage ne passe pas minuit : pour
travailler de 22 h à 6 h, on met 22:00 → 00:00 la veille et 00:00 → 06:00 le lendemain. Une fin à 00:00 veut dire minuit.

Les heures sont celles de Paris (le jeu est en français) : le conteneur est en UTC, on ne s'y fie pas.
Valeurs dans `<données>/reglages/planning.json`, relues à chaque utilisation. Sans fichier : bot allumé, planning non suivi
(le comportement d'avant : Bogam travaille tout le temps).
"""
import re
from datetime import datetime, timedelta
from zoneinfo import ZoneInfo

from . import reglages

FICHIER = "planning.json"
FUSEAU = "Europe/Paris"
JOURS = ["lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi", "dimanche"]  # position = datetime.weekday()
PLAGES_MAX = 8  # par jour
_HEURE = re.compile(r"^([01]\d|2[0-3]):([0-5]\d)$")
FIN_JOURNEE = 24 * 60


def _maintenant() -> datetime:
    return datetime.now(ZoneInfo(FUSEAU))


def _minutes(texte) -> int | None:
    m = _HEURE.match(texte) if isinstance(texte, str) else None
    return int(m.group(1)) * 60 + int(m.group(2)) if m else None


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


def jours() -> dict[str, list[tuple[str, str]]]:
    """{jour: [(début, fin), ...]} en texte « HH:MM », triées ; les plages invalides du fichier sont ignorées."""
    brut = _fichier().get("jours")
    brut = brut if isinstance(brut, dict) else {}
    sortie = {}
    for jour in JOURS:
        plages = []
        for p in brut.get(jour) if isinstance(brut.get(jour), list) else []:
            valide = _plage(p.get("debut"), p.get("fin")) if isinstance(p, dict) else None
            if valide:
                plages.append(valide)
        sortie[jour] = [(_texte(d), "00:00" if f == FIN_JOURNEE else _texte(f)) for d, f in sorted(plages)]
    return sortie


def _plages_du_jour(jour: str) -> list[tuple[int, int]]:
    return sorted(p for d, f in jours()[jour] if (p := _plage(d, f)))


def en_marche(maintenant: datetime | None = None) -> bool:
    """Le bot a-t-il le droit d'agir en ce moment ? (bouton sur On, et dans une plage si le planning est suivi)"""
    if not allume():
        return False
    if not planning_suivi():
        return True
    maintenant = maintenant or _maintenant()
    minutes = maintenant.hour * 60 + maintenant.minute
    return any(d <= minutes < f for d, f in _plages_du_jour(JOURS[maintenant.weekday()]))


def prochaine_reprise(maintenant: datetime | None = None) -> datetime | None:
    """Prochain début de plage (dans les 7 jours qui viennent), ou None s'il n'y en a pas."""
    maintenant = maintenant or _maintenant()
    candidats = []
    for decalage in range(8):
        jour = maintenant + timedelta(days=decalage)
        for debut, _ in _plages_du_jour(JOURS[jour.weekday()]):
            instant = jour.replace(hour=debut // 60, minute=debut % 60, second=0, microsecond=0)
            if instant > maintenant:
                candidats.append(instant)
    return min(candidats, default=None)


def _quand(instant: datetime, maintenant: datetime) -> str:
    ecart = (instant.date() - maintenant.date()).days
    jour = "aujourd'hui" if ecart == 0 else "demain" if ecart == 1 else JOURS[instant.weekday()]
    return f"{jour} à {instant:%H:%M}"


def statut(maintenant: datetime | None = None) -> dict:
    """Ce que le bandeau et la page Planning affichent : {allume, planning_suivi, en_marche, texte}."""
    maintenant = maintenant or _maintenant()
    on, suivi = allume(), planning_suivi()
    marche = en_marche(maintenant)
    if not on:
        texte = "Bot éteint : il ne fait rien tant que le bouton n'est pas sur On."
    elif marche:
        texte = "Bot en marche" + (" (dans une plage du planning)." if suivi else ".")
    else:
        reprise = prochaine_reprise(maintenant)
        texte = "En pause : hors des plages du planning. " + (
            f"Reprise {_quand(reprise, maintenant)}." if reprise else "Aucune plage n'est définie : il ne reprendra pas seul."
        )
    return {"allume": on, "planning_suivi": suivi, "en_marche": marche, "texte": texte}


def raison_pause() -> str:
    """Courte phrase pour les écrans de suivi, ou « » si le bot a le droit d'agir."""
    s = statut()
    if s["en_marche"]:
        return ""
    return "bot éteint (bouton du bandeau)" if not s["allume"] else "hors des plages du planning"


def regler_allume(valeur: bool) -> None:
    """Bouton du bandeau : seul l'interrupteur change, le planning est gardé tel quel."""
    donnees = _fichier()
    donnees["allume"] = bool(valeur)
    reglages._ecrire_fichier(FICHIER, donnees)


def saisie_depuis_formulaire(formulaire) -> dict[str, list[tuple[str, str]]]:
    """Les plages tapées dans la page : champs `debut-<jour>-<n>` et `fin-<jour>-<n>`. Les lignes vides sont ignorées."""
    sortie = {}
    for jour in JOURS:
        lignes = []
        for cle in formulaire.keys():
            m = re.fullmatch(rf"debut-{jour}-(\d+)", cle)
            if not m:
                continue
            debut = str(formulaire.get(cle, "")).strip()
            fin = str(formulaire.get(f"fin-{jour}-{m.group(1)}", "")).strip()
            if debut or fin:
                lignes.append((int(m.group(1)), debut, fin))
        sortie[jour] = [(d, f) for _, d, f in sorted(lignes)]
    return sortie


def enregistrer(suivre: bool, saisie: dict[str, list[tuple[str, str]]]) -> None:
    """Vérifie les plages puis enregistre le planning. Rien n'est écrit si une plage est refusée.
    Le bouton On/Off n'est pas touché."""
    erreurs, propres = [], {}
    for jour in JOURS:
        valides = []
        plages = saisie.get(jour, [])
        if len(plages) > PLAGES_MAX:
            erreurs.append(f"{jour.capitalize()} : {PLAGES_MAX} plages au plus.")
        for debut, fin in plages:
            p = _plage(debut, fin)
            if p is None:
                erreurs.append(
                    f"{jour.capitalize()} : la plage « {debut or '?'} → {fin or '?'} » est refusée "
                    "(il faut deux heures HH:MM, la fin après le début ; fin à 00:00 = minuit)."
                )
            else:
                valides.append(p)
        valides.sort()
        for (_, fin_a), (debut_b, _) in zip(valides, valides[1:]):
            if debut_b < fin_a:
                erreurs.append(f"{jour.capitalize()} : deux plages se chevauchent.")
                break
        propres[jour] = [{"debut": _texte(d), "fin": _texte(f % FIN_JOURNEE)} for d, f in valides]
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    donnees = _fichier()  # on garde le bouton On/Off et les clés qui ne sont pas dans la page
    donnees.update(planning_actif=bool(suivre), jours=propres)
    reglages._ecrire_fichier(FICHIER, donnees)
