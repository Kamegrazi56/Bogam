"""Banque flotte : Bogam renvoie la flotte « banque » de lune en lune dès qu'elle arrive sur une lune.

Ce que le joueur a demandé (GRAZI-90) : dans Ogame, une flotte qui vole de lune à lune ne peut pas être repérée ni espionnée
par un autre joueur (un « ghost ») : c'est la « banque » qui protège les ressources en vol. Si elle vole d'une lune vers une planète,
un autre joueur peut phalanger la planète et la voir : elle doit donc voler UNIQUEMENT de lune à lune. Le joueur la fait voler sur
de longues durées ; Bogam doit voir la flotte arrivée sur une lune et la renvoyer aussitôt. La fonctionnalité doit pouvoir
tourner, ou non, EN DEHORS du planning quand celui-ci est utilisé.

Ce qui a été OBSERVÉ sur le vrai jeu (univers Galileo, 29/11/2026, en lecture seule, sans rien envoyer) :
- la page Mouvements de flotte (`component=movement`) montre la banque du joueur : `#fleet<id>.fleetDetails` avec
  `data-mission-type="4"` (mission « Stationner »), départ « Lune [3:281:14] », arrivée « Lune [3:190:15] », des millions de
  vaisseaux et un chargement de plusieurs milliards de ressources. C'est donc bien la mission Stationner (4), de lune à lune,
  avec le chargement ;
- la page Flotte (`component=fleetdispatch&cp=<lune>`) fonctionne pour une lune comme pour une planète : `currentPlanet.type`
  vaut 3 (lune), `shipsOnPlanet` ([{id, number}]) donne les vaisseaux présents sur la lune, `metalOnPlanet`, `crystalOnPlanet` et
  `deuteriumOnPlanet` ses ressources, `fleetCount` / `maxFleetCount` les slots du compte ;
- `fleetDispatcher.targetPlanet` ({galaxy, system, position, type}) vaut d'abord la lune elle-même (type 3) ; l'étape 2 a les
  champs `#galaxy`, `#system`, `#position`, les boutons de type de cible `#pbutton` (planète), `#mbutton` (lune), `#dbutton`
  (débris), la mission Stationner `#missionButton4` (« on » quand elle est possible), et les boutons de chargement
  `#selectMaxMetal`, `#selectMaxCrystal`, `#selectMaxDeuterium` ; les valeurs chargées sont `fleetDispatcher.cargoMetal`,
  `cargoCrystal`, `cargoDeuterium`. Le bouton d'envoi est `#sendFleet`.
- la liste des planètes (`#planetList`) donne, pour chaque planète, le lien `a.moonlink` de sa lune (`…&cp=<lune>`) : la lune a
  les mêmes coordonnées que sa planète.

PAS OBSERVÉ (aucun envoi réel n'a été fait pour cette fonctionnalité) : l'aspect exact de l'étape 2 avec une vraie flotte, le
message du jeu après l'envoi. Bogam vérifie donc chaque étape AVANT de cliquer sur « Envoyer » et refuse sinon.

Règle de Bogam : à chaque passage, pour chaque lune choisie, il lit les vaisseaux présents. S'il y a au moins un vaisseau d'un type
coché, il envoie TOUS les vaisseaux de ces types, avec tout le métal, le cristal et le deutérium que le jeu permet de charger, en
mission Stationner vers une AUTRE lune de la liste, tirée au hasard : jamais la lune où la flotte se trouve, et si possible pas celle
d'où elle vient (il y a plusieurs flottes possibles : chaque lune est traitée à part). La vitesse est elle aussi tirée au hasard, entre
le minimum et le maximum réglés, pour que les durées de vol varient (plus la vitesse est basse, plus le vol est long).
La destination est toujours une lune de la liste, jamais une planète. Les vaisseaux d'un type non coché restent sur place.

Demandé ensuite par le joueur (GRAZI-90, 29/11/2026) : « Ma banque est ma flotte qui est en vol, une seule ou plusieurs. Le trajet doit
varier et faire varier les durées de vol. »
OBSERVÉ (29/11/2026, rien envoyé) : la vitesse se règle à l'étape 2, dans `#speedPercentage` (10 pas : `.step[data-step=1..10]`, de
10 % à 100 %), SEULEMENT une fois une mission choisie (avant, un cadre « Vous ne pouvez pas commencer cette mission » recouvre la zone).
Le pas choisi est lu dans `fleetDispatcher.speedPercent` (1 à 10) et la durée affichée change (`#duration`). Le champ caché `#speed` n'est
pas mis à jour à l'écran : c'est `speedPercent` qui fait foi. Bogam règle donc la vitesse APRÈS la mission et AVANT le chargement des
ressources (par prudence : la consommation de deutérium dépend normalement de la vitesse ; non vérifié avec une vraie flotte), et refuse l'envoi si le pas n'a pas été retenu.

Durées de vol variables (GRAZI-92) : le joueur règle une durée MINIMUM et MAXIMUM de vol (en heures, saisie possible en jours). OBSERVÉ
(29/11/2026, lecture seule) : `fleetDispatcher.getDuration()` donne la durée en secondes et `#duration` l'affiche (« 73:02:05 h », les
heures ne sont pas coupées à 24) ; `fleetDispatcher.fleetHelper.calcDuration(distance, vitesseMax, pas, mission)` est le calcul du jeu
lui-même (pas = 1 à 10). Une fois destination et mission choisies, Bogam demande donc au jeu la durée de CHAQUE pas de vitesse (sans
cliquer ni rien envoyer), garde les pas dont la durée tombe dans l'intervalle, tire une durée cible au hasard dans l'intervalle et prend
le pas dont la durée en est la plus proche. Si aucun pas ne convient pour cette destination, il essaie une autre lune ; si aucune lune ne
convient, il n'envoie rien et le dit dans le journal. Après le clic sur le pas, la durée affichée par le jeu est relue et doit tomber dans
l'intervalle, sinon l'envoi est refusé. L'heure d'arrivée prévue (maintenant + durée) est gardée en mémoire (`vols_en_cours`) et notée dans
le journal. Sans durée réglée, l'ancien comportement reste : vitesse au hasard entre le minimum et le maximum de vitesse. Quand les deux
sont réglés, la durée doit être respectée avec un pas dans la plage de vitesse.
NON OBSERVÉ : la durée affichée avec une vraie banque (la flotte est composée de millions de vaisseaux : la vitesse maximale du jeu est celle du plus lent).

Sécurité contre les attaques (GRAZI-91) : tant que la banque est À QUAI (des vaisseaux des types cochés sont sur une lune du trajet),
Bogam regarde toutes les 20 à 40 secondes si le jeu annonce une attaque sur cette lune. OBSERVÉ (29/11/2026, lecture seule, aucune
flotte hostile à ce moment-là) : `component=eventlist&action=fetchEventBox&asJson=1` renvoie un petit JSON avec les compteurs
`hostile`, `neutral` et `friendly` (0 / 5 / 9 ce jour-là) ; `component=eventlist&action=catchEvents&ajax=1` (en-tête
`X-Requested-With: XMLHttpRequest`) renvoie du JSON dont `content.eventlist` est le HTML de la liste des événements : une ligne
`tr.eventFleet` par flotte, avec `data-mission-type`, `data-return-flight` (true/false) et `data-arrival-time` (heure UNIX), un
`td.countDown` dont le `span` porte la classe `friendly` (OBSERVÉ sur la banque : « Propre flotte | Stationner »), `neutral` (expéditions)
ou `hostile`, puis `td.destFleet` (icône `planetIcon moon` ou `planetIcon planet`) et `td.destCoords` (« [3:190:15] »).
NON OBSERVÉ (aucune attaque en cours ce jour-là) : l'aspect exact d'une ligne ennemie. Bogam suppose la même mise en page que les
lignes observées avec la classe `hostile` et les missions Attaquer (1) et Attaque groupée (2) du jeu ; il ne réagit qu'aux lignes
`hostile`, aller (pas retour), de mission 1 ou 2, vers une lune du trajet. Il n'agit pas sur l'espionnage, ni sur une attaque visant
une planète. Si une attaque vise la lune où la banque est à quai, la flotte repart tout de suite vers une autre lune au hasard
(même envoi, mêmes vérifications que le passage normal), en priorité sur tout le reste.

Sécurité : une flotte envoyée ne se rattrape pas (elle est seulement rappelable). Bogam vérifie les vaisseaux, la destination, le type
de cible (lune), la mission et le bouton « Envoyer » AVANT de cliquer, puis relit le nombre de flottes : s'il n'a pas augmenté, il se
SUSPEND jusqu'à ce que les réglages soient enregistrés de nouveau ou que Bogam redémarre.
"""
import asyncio
import contextlib
import json
import random
import re
import time

from . import construction, expeditions, humain, reglages
from . import journal as journal_commun

FICHIER = "banque_flotte.json"
MISSION = 4  # OBSERVÉ : « Stationner », la mission de la banque du joueur (data-mission-type="4")
TYPE_LUNE = 3  # OBSERVÉ : `currentPlanet.type` d'une lune
JOURNAL_MAX = 30
PAS_VITESSE = 10  # OBSERVÉ : la vitesse va de 1 à 10 (10 % à 100 %)
SURVEILLANCE_MIN, SURVEILLANCE_MAX = 20, 40  # secondes entre deux regards sur les attaques (tirées au hasard : pas d'habitude lisible)
MISSIONS_ATTAQUE = (1, 2)  # Attaquer, Attaque groupée (numéros du jeu ; 4, 15 et 18 vus sur les lignes observées)
ALERTES_MAX = 200
REGROUPEMENT_DEFAUT = {"actif": False, "seuil": 10, "reste": 1, "ecart": 10, "quai_max": 60}  # seuil et reste en millions, écart et quai_max en minutes
REGROUPEMENT_MAX = {"seuil": 1_000_000, "reste": 1_000_000, "ecart": 720, "quai_max": 1440}  # au-delà : probablement une faute de frappe
DEPENSE_DEFAUT = {"actif": False, "attente_max": 30}  # attente_max : minutes maximum d'attente de la banque pour la dépense, depuis son arrivée à quai
DEPENSE_ATTENTE_MAX = 1440
MARGE_DEFAUT = 10  # pour cent ajoutés à ce qui manque pour une construction (réglable par planète)
MARGE_MAX = 100
DUREE_HEURES_MAX = 24 * 60  # 60 jours : au-delà, la saisie est refusée (probablement une faute de frappe)
TITRE = "Banque flotte"  # nom de la fonctionnalité, aussi utilisé dans le journal commun
NAVIRES = expeditions.NAVIRES  # vaisseaux que la page Flotte propose (OBSERVÉ le 29/11/2026)
NOM_NAVIRE = dict(NAVIRES)
RESSOURCES = (("metal", "métal", "Metal"), ("crystal", "cristal", "Crystal"), ("deuterium", "deutérium", "Deuterium"))

_SCRIPT_ETAT = """
() => {
  const meta = document.querySelector('meta[name=ogame-planet-id]');
  return {
    cp: meta ? meta.content : null,
    planete: window.currentPlanet || null,
    flottes: window.fleetCount, maxFlottes: window.maxFleetCount,
    vacances: window.isOnVacation === true,
    navires: Object.fromEntries((window.shipsOnPlanet || []).map(s => [String(s.id), s.number])),
  };
}
"""

_SCRIPT_ENVOI = """
() => {
  const d = window.fleetDispatcher, p = window.currentPlanet;
  const cible = d && d.targetPlanet;
  const actif = id => !!document.getElementById(id) && /\\bon\\b/.test(document.getElementById(id).className);
  return {
    navires: Object.fromEntries(((d && d.shipsToSend) || []).map(s => [String(s.id), s.number])),
    cible: cible ? {galaxy: cible.galaxy, system: cible.system, position: cible.position, type: cible.type} : null,
    depart: p ? {galaxy: p.galaxy, system: p.system, position: p.position, type: p.type} : null,
    mission: d ? d.mission : null,
    vitesse: d ? d.speedPercent : null,
    duree: d ? d.getDuration() : null,
    duree_affichee: (document.getElementById('duration') || {}).textContent || null,
    mission_possible: actif('button%(mission)d'),
    envoi_possible: actif('sendFleet'),
    chargement: d ? {metal: d.cargoMetal, crystal: d.cargoCrystal, deuterium: d.cargoDeuterium} : null,
  };
}
""" % {"mission": MISSION}

_SCRIPT_DUREES = """
() => {
  const d = window.fleetDispatcher, h = d.fleetHelper;
  const distance = d.getDistance(), vitesseMax = d.getMaxSpeed(), durees = {};
  for (let pas = 1; pas <= %d; pas++) durees[pas] = h.calcDuration(distance, vitesseMax, pas, d.mission);
  return durees;
}
""" % PAS_VITESSE

# --- Réglages ---------------------------------------------------------------------------------


def _lunes_connues() -> list[dict]:
    """Lunes lues dans le jeu : [{cp (de la lune), nom, coord}] — le nom est celui de la planète à laquelle la lune appartient."""
    return [
        {"cp": str(p["lune"]), "nom": f"Lune de {p.get('nom', '')}".strip(), "coord": p.get("coord", "")}
        for p in construction.catalogue()["planetes"]
        if isinstance(p, dict) and str(p.get("lune") or "").isdigit()
    ]


def lunes_connues() -> list[dict]:
    return _lunes_connues()


def reglage() -> dict:
    """{"lunes": [cp, ...], "vaisseaux": [id, ...], "hors_planning": bool, "vitesse_min": 1..10, "vitesse_max": 1..10,
    "duree_min": heures ou None, "duree_max": heures ou None} — les valeurs invalides du fichier sont ignorées (vitesse : en pas de 10 %,
    par défaut de 10 % à 100 % ; durée : les deux ou aucune, aucune par défaut)."""
    f = reglages._lire_fichier(FICHIER)
    brutes = f.get("lunes") if isinstance(f.get("lunes"), list) else []
    lunes = list(dict.fromkeys(str(cp) for cp in brutes if isinstance(cp, (str, int)) and not isinstance(cp, bool) and str(cp).isdigit()))
    brut_v = f.get("vaisseaux") if isinstance(f.get("vaisseaux"), list) else []
    vaisseaux = [i for i, _ in NAVIRES if i in {str(v) for v in brut_v}]
    mini, maxi = f.get("vitesse_min"), f.get("vitesse_max")
    valides = all(isinstance(v, int) and not isinstance(v, bool) and 1 <= v <= PAS_VITESSE for v in (mini, maxi)) and mini <= maxi
    mini, maxi = (mini, maxi) if valides else (1, PAS_VITESSE)
    d_min, d_max = f.get("duree_min"), f.get("duree_max")
    durees_ok = all(isinstance(v, int) and not isinstance(v, bool) and 1 <= v <= DUREE_HEURES_MAX for v in (d_min, d_max)) and d_min <= d_max
    d_min, d_max = (d_min, d_max) if durees_ok else (None, None)
    return {"lunes": lunes, "vaisseaux": vaisseaux, "hors_planning": f.get("hors_planning") is True, "vitesse_min": mini, "vitesse_max": maxi,
            "duree_min": d_min, "duree_max": d_max, "regroupement": regroupement_lu(f.get("regroupement")), "depense": depense_lu(f.get("depense"))}


def depense_lu(brut) -> dict:
    """Réglages de la dépense des ressources (GRAZI-94) : {actif, attente_max (minutes), marges: {cp de la planète: pour cent}}.
    Une valeur invalide du fichier est remplacée par sa valeur par défaut (une marge invalide est simplement ignorée)."""
    brut = brut if isinstance(brut, dict) else {}
    attente = brut.get("attente_max")
    marges = brut.get("marges") if isinstance(brut.get("marges"), dict) else {}
    return {"actif": brut.get("actif") is True, "attente_max": attente if _entier_valide(attente, DEPENSE_ATTENTE_MAX) else DEPENSE_DEFAUT["attente_max"],
            "marges": {str(cp): m for cp, m in marges.items() if str(cp).isdigit() and isinstance(m, int) and not isinstance(m, bool) and 0 <= m <= MARGE_MAX}}


def marge_de(depense: dict, cp_planete: str) -> int:
    """Marge (pour cent) réglée pour la planète `cp_planete`, ou la marge par défaut."""
    return depense.get("marges", {}).get(str(cp_planete), MARGE_DEFAUT)


def planetes_avec_lune() -> list[dict]:
    """Planètes connues qui ont une lune : [{cp, nom, lune}] (pour régler la marge de la dépense planète par planète)."""
    return [{"cp": str(p["cp"]), "nom": p.get("nom") or f"planète {p['cp']}", "lune": str(p["lune"])}
            for p in construction.catalogue()["planetes"]
            if isinstance(p, dict) and str(p.get("cp") or "").isdigit() and str(p.get("lune") or "").isdigit()]


def _entier_valide(valeur, maximum: int) -> bool:
    return isinstance(valeur, int) and not isinstance(valeur, bool) and 1 <= valeur <= maximum


def regroupement_lu(brut) -> dict:
    """Réglages du regroupement des ressources (GRAZI-93) : {actif, seuil (millions), reste (millions), ecart (minutes), quai_max (minutes)}.
    Une valeur invalide du fichier est remplacée par sa valeur par défaut."""
    brut = brut if isinstance(brut, dict) else {}
    lu = {cle: (brut.get(cle) if _entier_valide(brut.get(cle), REGROUPEMENT_MAX[cle]) else REGROUPEMENT_DEFAUT[cle]) for cle in REGROUPEMENT_MAX}
    lu["actif"] = brut.get("actif") is True
    return lu


def enregistrer(lunes: list[str], vaisseaux: list[str], hors_planning: bool, vitesse_min: int = 1, vitesse_max: int = PAS_VITESSE,
                duree_min: int | None = None, duree_max: int | None = None, regroupement: dict | None = None, depense: dict | None = None) -> None:
    """`lunes` : identifiants des lunes cochées ; `vaisseaux` : types de vaisseaux cochés ; `hors_planning` : agir même hors des
    plages du planning ; `vitesse_min` / `vitesse_max` : pas de vitesse (1 à 10 = 10 % à 100 %), tirée au hasard entre les deux ;
    `duree_min` / `duree_max` : durée de vol voulue, en heures (les deux ou aucune) ;
    `regroupement` : réglages du regroupement des ressources (voir `regroupement_lu` ; None = on garde ceux du fichier) ;
    `depense` : réglages de la dépense (voir `depense_lu` : actif, attente_max, marges ; None = on garde ceux du fichier). Refuse tout (rien d'écrit) si une valeur est mauvaise. Enregistrer lève aussi la suspension de sécurité.

    Aucune lune cochée = rien n'est réglé (la fonctionnalité n'a alors rien à faire). Sinon il en faut au moins deux (la flotte
    doit voler d'une lune à une autre) et au moins un type de vaisseau."""
    connues = [m["cp"] for m in _lunes_connues()]
    choisies = list(dict.fromkeys(str(cp) for cp in lunes))
    erreurs = []
    if [cp for cp in choisies if cp not in connues]:
        erreurs.append("Lune inconnue : relisez d'abord vos planètes (page Constructions) pour que Bogam connaisse vos lunes.")
    if len(choisies) == 1:
        erreurs.append("Choisissez au moins deux lunes : la flotte doit voler d'une lune à une autre.")
    types = [str(v) for v in vaisseaux]
    if [v for v in types if v not in NOM_NAVIRE]:
        erreurs.append("Type de vaisseau inconnu.")
    if len(choisies) >= 2 and not types:
        erreurs.append("Cochez au moins un type de vaisseau : celui de votre flotte banque.")
    bornes_ok = all(isinstance(v, int) and not isinstance(v, bool) and 1 <= v <= PAS_VITESSE for v in (vitesse_min, vitesse_max))
    if not bornes_ok:
        erreurs.append("La vitesse doit aller de 10 % à 100 %.")
    elif vitesse_min > vitesse_max:
        erreurs.append("La vitesse minimum ne peut pas dépasser la vitesse maximum.")
    if (duree_min is None) != (duree_max is None):
        erreurs.append("Réglez la durée minimum ET la durée maximum de vol (ou laissez les deux vides).")
    elif duree_min is not None:
        if not all(isinstance(v, int) and not isinstance(v, bool) and 1 <= v <= DUREE_HEURES_MAX for v in (duree_min, duree_max)):
            erreurs.append(f"La durée de vol doit être un nombre entier d'heures, de 1 h à {DUREE_HEURES_MAX // 24} jours.")
        elif duree_min > duree_max:
            erreurs.append("La durée minimum ne peut pas dépasser la durée maximum.")
    if regroupement is not None:
        noms = {"seuil": "Le seuil par planète", "reste": "Le reste avant de relancer la banque", "ecart": "L'écart d'arrivée", "quai_max": "Le temps maximum à quai"}
        for cle, nom in noms.items():
            if not _entier_valide(regroupement.get(cle), REGROUPEMENT_MAX[cle]):
                erreurs.append(f"Regroupement : {nom.lower()} doit être un nombre entier de 1 à {REGROUPEMENT_MAX[cle]}.")
    if depense is not None:
        if not _entier_valide(depense.get("attente_max"), DEPENSE_ATTENTE_MAX):
            erreurs.append(f"Dépense : l'attente maximale de la banque doit être un nombre entier de minutes, de 1 à {DEPENSE_ATTENTE_MAX}.")
        marges = depense.get("marges") if isinstance(depense.get("marges"), dict) else {}
        for cp, m in marges.items():
            if not (isinstance(m, int) and not isinstance(m, bool) and 0 <= m <= MARGE_MAX):
                nom = next((p["nom"] for p in planetes_avec_lune() if p["cp"] == str(cp)), f"planète {cp}")
                erreurs.append(f"Dépense : la marge de {nom} doit être un nombre entier de 0 à {MARGE_MAX} (pour cent).")
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    donnees = reglages._lire_fichier(FICHIER)  # on garde les clés qui ne sont pas dans la page
    if depense is not None:
        donnees["depense"] = {"actif": depense.get("actif") is True, "attente_max": depense["attente_max"],
                              "marges": {str(cp): m for cp, m in (depense.get("marges") or {}).items()}}
    if regroupement is not None:
        donnees["regroupement"] = {"actif": regroupement.get("actif") is True, **{cle: regroupement[cle] for cle in REGROUPEMENT_MAX}}
    donnees.update(
        lunes=[cp for cp in connues if cp in choisies],  # ordre de la liste des planètes
        vaisseaux=[i for i, _ in NAVIRES if i in types],
        hors_planning=bool(hors_planning), vitesse_min=vitesse_min, vitesse_max=vitesse_max, duree_min=duree_min, duree_max=duree_max,
    )
    reglages._ecrire_fichier(FICHIER, donnees)
    lever_suspension()
    from . import regroupement  # import tardif : ce module dépend de celui-ci
    regroupement.lever_suspension()
    from . import depense as depense_module
    depense_module.lever_suspension()
    _derniere_decision.clear()
    _venue_de.clear()
    _a_quai.clear()
    _alertes_vues.clear()


def valeurs_formulaire(saisie: dict | None = None) -> dict:
    """Ce que le formulaire affiche : la saisie refusée (si elle existe) sinon les valeurs enregistrées."""
    r = reglage()
    if saisie is None:
        return r
    return {
        "lunes": list(saisie["lunes"]), "vaisseaux": list(saisie["vaisseaux"]), "hors_planning": bool(saisie["hors_planning"]),
        "vitesse_min": saisie["vitesse_min"], "vitesse_max": saisie["vitesse_max"],
        "duree_min": saisie.get("duree_min"), "duree_max": saisie.get("duree_max"),
        "regroupement": regroupement_lu(saisie.get("regroupement")), "depense": depense_lu(saisie.get("depense")),
    }


def a_lancer() -> bool:
    """Y a-t-il de quoi renvoyer la flotte ? Il faut au moins deux lunes connues, un type de vaisseau (et pas de suspension)."""
    r = reglage()
    connues = {m["cp"] for m in _lunes_connues()}
    return len([cp for cp in r["lunes"] if cp in connues]) >= 2 and bool(r["vaisseaux"]) and not suspension["raison"]


# --- Suivi en mémoire : suspension et journal ----------------------------------------------------

journal: list[str] = []
suspension = {"raison": ""}
_derniere_decision: dict[str, str] = {}  # lune -> dernière raison notée, pour ne pas répéter la même ligne
_a_quai: set[str] = set()  # lunes où le dernier passage a vu la banque (à quai) : tant qu'il y en a, la surveillance des attaques tourne
_alertes_vues: list[str] = []  # numéros des lignes d'attaque déjà notées dans le journal (pas deux fois la même alerte)
verrou = asyncio.Lock()  # un seul envoi de la banque à la fois (passage normal ou départ d'urgence)
_vols: dict[str, dict] = {}  # lune d'arrivée -> {depuis, duree (s), arrivee (heure UNIX prévue), vitesse} du dernier envoi (en mémoire)
_venue_de: dict[str, str] = {}  # lune d'arrivée -> lune d'où la flotte vient d'être envoyée (en mémoire : oubliée au redémarrage)


def vols_en_cours() -> dict[str, dict]:
    """Copie des vols envoyés depuis le démarrage et dont l'arrivée est notée : {cp de la lune d'arrivée: {depuis, duree, arrivee, vitesse}}
    (heure d'arrivée = heure UNIX prévue au moment de l'envoi). Utile aux fonctions qui suivent la banque."""
    return {cp: dict(v) for cp, v in _vols.items()}


def noter(texte: str) -> None:
    journal.insert(0, time.strftime("%d/%m %H:%M") + " — " + texte)
    del journal[JOURNAL_MAX:]
    journal_commun.ajouter(TITRE, texte)


def suspendre(raison: str) -> None:
    suspension["raison"] = raison
    noter(f"SUSPENDU : {raison} Aucune flotte ne sera plus renvoyée tant que les réglages ne sont pas enregistrés de nouveau.")


def lever_suspension() -> None:
    suspension["raison"] = ""


def _noter_si_change(cle: str, texte: str) -> None:
    if _derniere_decision.get(cle) != texte:  # une ligne seulement quand la situation change
        _derniere_decision[cle] = texte
        noter(texte)


# --- Décision (sans navigateur : facile à tester) -------------------------------------------------


def coordonnees(texte: str) -> tuple[int, int, int] | None:
    """« [2:98:15] » → (2, 98, 15)."""
    m = re.fullmatch(r"\s*\[?(\d+):(\d+):(\d+)\]?\s*", str(texte))
    return (int(m.group(1)), int(m.group(2)), int(m.group(3))) if m else None


def choisir_destination(lunes: list[dict], cp: str, venue_de: str | None = None, tirer=random.choice) -> dict | None:
    """Une AUTRE lune de la liste, tirée au hasard : jamais `cp` (la lune où se trouve la flotte) et, s'il y a le choix, pas
    `venue_de` (la lune d'où elle vient). None s'il n'y a pas d'autre lune. `lunes` : [{cp, nom, coord}]."""
    autres = [m for m in lunes if m["cp"] != cp]
    if cp not in {m["cp"] for m in lunes} or not autres:
        return None
    sans_retour = [m for m in autres if m["cp"] != venue_de]
    return tirer(sans_retour or autres)


def choisir_vitesse(vitesse_min: int, vitesse_max: int, tirer=random.randint) -> int:
    """Pas de vitesse (1 à 10 = 10 % à 100 %) tiré au hasard entre le minimum et le maximum réglés."""
    return tirer(vitesse_min, vitesse_max)


def contrainte_duree(r: dict) -> dict | None:
    """Intervalle de durée voulu, en secondes, avec la plage de vitesse : {min, max, pas_min, pas_max} ; None si aucune durée n'est réglée."""
    if r.get("duree_min") is None or r.get("duree_max") is None:
        return None
    return {"min": r["duree_min"] * 3600, "max": r["duree_max"] * 3600, "pas_min": r["vitesse_min"], "pas_max": r["vitesse_max"]}


def choisir_pas(durees: dict, contrainte: dict, tirer=random.uniform) -> int | None:
    """Pas de vitesse (1 à 10) dont la durée tombe dans l'intervalle voulu, ou None s'il n'y en a aucun.

    `durees` : {pas: durée en secondes}, telle que le jeu la calcule pour la destination choisie. On tire une durée cible au hasard dans
    l'intervalle puis on prend le pas permis dont la durée en est la plus proche : les durées varient d'un envoi à l'autre."""
    permis = {}
    for pas, duree in durees.items():
        if (isinstance(pas, int) and contrainte["pas_min"] <= pas <= contrainte["pas_max"] and isinstance(duree, (int, float))
                and contrainte["min"] <= duree <= contrainte["max"]):
            permis[pas] = duree
    if not permis:
        return None
    cible = tirer(contrainte["min"], contrainte["max"])
    return min(permis, key=lambda pas: (abs(permis[pas] - cible), pas))


def duree_affichee_secondes(texte) -> int | None:
    """« 73:02:05 h » (affichage du jeu) → 262925 secondes ; None si le texte n'a pas cette forme."""
    m = re.fullmatch(r"\s*(\d+):(\d{2}):(\d{2})\s*h?\s*", str(texte or ""))
    return int(m.group(1)) * 3600 + int(m.group(2)) * 60 + int(m.group(3)) if m else None


def texte_duree(secondes: float) -> str:
    """Durée lisible : « 1 j 4 h 05 min », « 6 h 30 min »."""
    minutes = int(round(secondes / 60))
    jours, minutes = divmod(minutes, 1440)
    heures, minutes = divmod(minutes, 60)
    return " ".join(([f"{jours} j"] if jours else []) + ([f"{heures} h"] if jours or heures else []) + [f"{minutes:02d} min" if (jours or heures) else f"{minutes} min"])


def decider(lu: dict | None, cp: str, vaisseaux: list[str]) -> tuple[dict[str, int], str]:
    """Renvoie ({id: nombre à envoyer}, explication). Le dictionnaire est vide s'il n'y a rien à faire (avec la raison)."""
    if not isinstance(lu, dict) or not isinstance(lu.get("navires"), dict) or not isinstance(lu.get("planete"), dict):
        return {}, "la page Flotte n'a pas pu être lue : rien n'est fait"
    if str(lu.get("cp")) != str(cp):
        return {}, f"la page lue ({lu.get('cp')}) n'est pas celle de la lune du réglage ({cp}) : rien n'est fait"
    if lu["planete"].get("type") != TYPE_LUNE:
        return {}, "la page lue n'est pas une lune : rien n'est fait"
    if lu.get("vacances"):
        return {}, "le compte est en mode vacances : rien n'est fait"
    plan = {}
    for ident in vaisseaux:
        n = lu["navires"].get(ident)
        if isinstance(n, int) and not isinstance(n, bool) and n > 0:
            plan[ident] = n
    if not plan:
        return {}, "la flotte n'est pas là"
    flottes, maxi = lu.get("flottes"), lu.get("maxFlottes")
    if not all(isinstance(v, int) and not isinstance(v, bool) for v in (flottes, maxi)):
        return {}, "les slots de flotte n'ont pas pu être lus : rien n'est fait"
    if flottes >= maxi:
        return {}, f"la flotte est là mais tous les slots de flotte sont pris ({flottes}/{maxi}) : elle ne peut pas repartir"
    return plan, "la flotte est arrivée"


def _nombre(n: int) -> str:
    return f"{n:,}".replace(",", " ")


def resume_flotte(plan: dict[str, int]) -> str:
    return ", ".join(f"{_nombre(n)} {NOM_NAVIRE.get(i, i).lower()}" for i, n in plan.items())


def resume_chargement(chargement: dict | None) -> str:
    chargement = chargement if isinstance(chargement, dict) else {}
    return ", ".join(f"{libelle} {_nombre(int(chargement.get(cle) or 0))}" for cle, libelle, _ in RESSOURCES)


def envoi_conforme(lu: dict | None, plan: dict[str, int], coord: tuple[int, int, int], vitesse: int | None = None, contrainte: dict | None = None) -> str:
    """Vérification AVANT « Envoyer » : renvoie le motif du refus, ou « » si tout est conforme (vaisseaux, destination = une
    LUNE aux coordonnées voulues, mission Stationner retenue, vitesse voulue retenue, bouton d'envoi actif)."""
    if not isinstance(lu, dict):
        return "l'état de l'envoi n'a pas pu être lu"
    if lu.get("navires") != plan:
        return f"les vaisseaux saisis ne sont pas ceux voulus ({lu.get('navires')})"
    cible = lu.get("cible")
    if not isinstance(cible, dict) or (cible.get("galaxy"), cible.get("system"), cible.get("position")) != coord:
        return f"destination inattendue ({cible})"
    if cible.get("type") != TYPE_LUNE:
        return "la destination n'est pas une lune : rien n'est envoyé"
    if lu.get("mission") != MISSION:
        return "la mission Stationner n'a pas été retenue"
    if vitesse is not None and lu.get("vitesse") != vitesse:
        return f"la vitesse voulue ({vitesse * 10} %) n'a pas été retenue par le jeu"
    if contrainte is not None:  # durée voulue : celle que le jeu calcule ET celle qu'il affiche doivent être dans l'intervalle
        duree, affichee = lu.get("duree"), duree_affichee_secondes(lu.get("duree_affichee"))
        if not isinstance(duree, (int, float)) or isinstance(duree, bool) or not contrainte["min"] <= duree <= contrainte["max"]:
            return f"la durée de vol du jeu ({duree}) n'est pas dans l'intervalle réglé"
        if affichee is None or abs(affichee - duree) > 1 or not contrainte["min"] <= affichee <= contrainte["max"]:
            return f"la durée affichée par le jeu ({lu.get('duree_affichee')}) n'est pas celle attendue"
    if not lu.get("envoi_possible"):
        return "le bouton « Envoyer la flotte » n'est pas actif (le jeu refuse cet envoi)"
    return ""


def envoi_constate(avant: dict | None, apres: dict | None, plan: dict[str, int]) -> bool:
    """Après l'envoi : les vaisseaux du plan ont quitté la lune, ou le nombre de flottes en vol a augmenté."""
    if not isinstance(avant, dict) or not isinstance(apres, dict):
        return False
    navires = apres.get("navires") if isinstance(apres.get("navires"), dict) else None
    partis = navires is not None and all(isinstance(navires.get(i), int) and navires[i] < n for i, n in plan.items())
    plus_de_flottes = isinstance(apres.get("flottes"), int) and apres["flottes"] > avant.get("flottes", 10**9)
    return partis or plus_de_flottes


# --- Actions dans le jeu ------------------------------------------------------------------------


def adresse_flotte(hote: str, cp: str = "") -> str:
    return construction.adresse_page(hote, "fleetdispatch", cp)


async def lire_etat(page) -> dict:
    return await construction._evaluer(page, _SCRIPT_ETAT)


class EnvoiRefuse(Exception):
    """Une vérification a échoué AVANT le clic sur « Envoyer » : rien n'est parti."""


class AucuneDuree(EnvoiRefuse):
    """Aucun pas de vitesse ne donne une durée de vol dans l'intervalle réglé pour cette destination : on peut essayer une autre lune."""


async def preparer_envoi(page, plan: dict[str, int], coord: tuple[int, int, int], vitesse: int | None = None, contrainte: dict | None = None) -> dict:
    """Étapes 1 et 2 jusqu'au bouton « Envoyer » (non cliqué). Renvoie le dernier état lu ; lève EnvoiRefuse si une vérification échoue.
    `contrainte` (voir `contrainte_duree`) : la vitesse est alors choisie ici, d'après les durées calculées par le jeu pour cette destination
    (AucuneDuree si aucune ne convient) ; `vitesse` est ignorée."""
    for ident, nombre in plan.items():
        selecteur = f"#shipsChosen li.technology[data-technology='{ident}'] input"
        if await page.locator(selecteur).count() != 1:
            raise EnvoiRefuse(f"champ introuvable pour {NOM_NAVIRE.get(ident, ident)}")
        await expeditions._taper(page, selecteur, str(nombre))
    lu = await construction._evaluer(page, _SCRIPT_ENVOI)
    if lu["navires"] != plan:
        raise EnvoiRefuse(f"les vaisseaux saisis ne sont pas ceux voulus ({lu['navires']})")
    await page.locator("#continueToFleet2").click(timeout=8000)
    try:
        await page.locator("#fleet2").wait_for(state="visible", timeout=8000)
    except Exception:
        raise EnvoiRefuse("la page de destination ne s'est pas ouverte")
    for champ, valeur in zip(("#galaxy", "#system", "#position"), coord):
        await expeditions._taper(page, champ, str(valeur))
    lu = await construction._evaluer(page, _SCRIPT_ENVOI)
    if not lu["cible"] or lu["cible"].get("type") != TYPE_LUNE:
        await page.locator("#mbutton").click(timeout=8000)  # la cible doit être la LUNE de ces coordonnées
    try:
        await page.wait_for_function(
            "(c) => { const t = window.fleetDispatcher && window.fleetDispatcher.targetPlanet;"
            " return !!t && t.galaxy === c[0] && t.system === c[1] && t.position === c[2] && t.type === %d; }" % TYPE_LUNE,
            arg=list(coord), timeout=10000,
        )
    except Exception:
        raise EnvoiRefuse(f"la destination {coord[0]}:{coord[1]}:{coord[2]} (lune) n'a pas été prise en compte")
    try:
        await page.wait_for_function(
            "() => { const b = document.getElementById('button%d'); return !!b && /\\bon\\b/.test(b.className); }" % MISSION,
            timeout=10000,
        )
    except Exception:
        raise EnvoiRefuse("la mission Stationner n'est pas proposée par le jeu pour cette destination")
    await page.locator(f"#missionButton{MISSION}").click(timeout=8000)
    try:
        await page.wait_for_function("() => window.fleetDispatcher && window.fleetDispatcher.mission === %d" % MISSION, timeout=8000)
    except Exception:
        raise EnvoiRefuse("la mission Stationner n'a pas été retenue")
    if contrainte is not None:
        durees = await construction._evaluer(page, _SCRIPT_DUREES)
        vitesse = choisir_pas(durees, contrainte) if isinstance(durees, dict) else None
        if vitesse is None:
            raise AucuneDuree("aucune vitesse ne donne une durée de vol dans l'intervalle réglé pour cette destination")
    if vitesse is not None:  # OBSERVÉ : la vitesse ne se règle qu'une fois la mission choisie, et avant le chargement (consommation)
        pas = page.locator(f"#speedPercentage .step[data-step='{vitesse}']")
        if await pas.count() != 1:
            raise EnvoiRefuse("le réglage de vitesse est introuvable")
        await pas.click(timeout=8000)
        try:
            await page.wait_for_function("(v) => window.fleetDispatcher && window.fleetDispatcher.speedPercent === v", arg=vitesse, timeout=8000)
        except Exception:
            raise EnvoiRefuse(f"la vitesse {vitesse * 10} % n'a pas été retenue")
    for _, _, nom in RESSOURCES:  # tout ce que le jeu permet de charger : c'est le but de la banque
        bouton = page.locator(f"#selectMax{nom}")
        if await bouton.count() == 1:
            await bouton.click(timeout=8000)
            await page.wait_for_timeout(300)
    lu = await construction._evaluer(page, _SCRIPT_ENVOI)
    motif = envoi_conforme(lu, plan, coord, vitesse, contrainte)
    if motif:
        raise EnvoiRefuse(motif)
    return lu


async def envoyer(page, plan: dict[str, int], coord: tuple[int, int, int], vitesse: int | None = None, contrainte: dict | None = None) -> dict:
    """Prépare puis envoie UNE flotte. Après le clic, le jeu recharge la page.
    Renvoie {"chargement": …, "vitesse": pas retenu (1 à 10), "duree": durée de vol en secondes (None si illisible)}."""
    lu = await preparer_envoi(page, plan, coord, vitesse, contrainte)
    await humain.pause()
    await page.locator("#sendFleet").click(timeout=8000)
    await page.wait_for_timeout(4000)
    try:
        await page.wait_for_load_state("load", timeout=20000)
    except Exception:
        pass
    duree = lu.get("duree")
    return {"chargement": lu.get("chargement") or {}, "vitesse": lu.get("vitesse"),
            "duree": duree if isinstance(duree, (int, float)) and not isinstance(duree, bool) else None}


def presents(lu: dict | None, cp: str, vaisseaux: list[str]) -> dict[str, int]:
    """Vaisseaux des types cochés présents sur la lune `cp` d'après la page Flotte lue ({} si la page est illisible ou n'est pas celle de cette lune)."""
    if not isinstance(lu, dict) or not isinstance(lu.get("navires"), dict) or not isinstance(lu.get("planete"), dict):
        return {}
    if str(lu.get("cp")) != str(cp) or lu["planete"].get("type") != TYPE_LUNE:
        return {}
    return {i: n for i in vaisseaux if isinstance(n := lu["navires"].get(i), int) and not isinstance(n, bool) and n > 0}


async def _renvoyer(page, hote: str, lunes: list[dict], lune: dict, r: dict, lu: dict, plan: dict[str, int], motif: str = "") -> str:
    """Envoie la flotte `plan` de `lune` vers une autre lune de `lunes` (au hasard), puis vérifie qu'elle est partie.
    Renvoie « envoyee », « refus » (rien n'est parti, on peut continuer) ou « suspendu » (l'état est incertain : plus rien ne part).
    `motif` : précision ajoutée à la ligne du journal (par exemple l'attaque qui a déclenché le départ)."""
    cp, nom = lune["cp"], lune["nom"]
    suivante = choisir_destination(lunes, cp, _venue_de.get(cp))
    contrainte = contrainte_duree(r)
    vitesse = None if contrainte else choisir_vitesse(r["vitesse_min"], r["vitesse_max"])
    if suivante is None or coordonnees(suivante["coord"]) is None:
        _noter_si_change(cp, f"{nom} : la flotte est là mais aucune autre lune n'est connue : rien n'est envoyé.")
        return "refus"
    # Avec une durée voulue : si cette destination ne donne aucune durée dans l'intervalle, on essaie les autres lunes (au hasard).
    autres = [m for m in lunes if m["cp"] not in (cp, suivante["cp"]) and coordonnees(m["coord"])]
    essais = [(m, contrainte) for m in [suivante] + random.sample(autres, k=len(autres))] if contrainte else [(suivante, None)]
    urgence = bool(motif)  # départ d'urgence (attaque) : mieux vaut une durée hors intervalle qu'une flotte qui reste sous le feu
    if contrainte and urgence:
        essais.append((suivante, None))
    _derniere_decision.pop(cp, None)
    envoi = None
    for essai, (suivante, contrainte_essai) in enumerate(essais):
        try:
            if essai:  # nouvel essai : on repart d'une page Flotte propre
                await page.goto(adresse_flotte(hote, cp), wait_until="load", timeout=45000)
                construction.verifier_jeu(page, hote)
            vitesse_essai = vitesse if contrainte_essai is None else None
            if contrainte_essai is None and vitesse_essai is None:
                vitesse_essai = choisir_vitesse(r["vitesse_min"], r["vitesse_max"])
            envoi = await envoyer(page, plan, coordonnees(suivante["coord"]), vitesse_essai, contrainte_essai)
            if contrainte and contrainte_essai is None:
                motif += " (durée de vol hors de l'intervalle réglé : aucune ne convenait et la flotte est attaquée)"
            break
        except AucuneDuree:
            continue
        except EnvoiRefuse as refus:
            _noter_si_change(f"refus-{cp}", f"{nom} : la flotte est là mais rien n'est envoyé — {refus}.")
            return "refus"
        except construction.SessionPerdue:
            raise
        except Exception as erreur:  # le clic a peut-être eu lieu : on ne réessaie pas sans avoir relu les compteurs
            detail = (str(erreur).splitlines() or [""])[0][:100]
            suspendre(f"erreur pendant l'envoi depuis {nom} ({type(erreur).__name__} : {detail}).")
            return "suspendu"
    if envoi is None:
        _noter_si_change(f"refus-{cp}", f"{nom} : la flotte est là mais rien n'est envoyé — aucune lune du trajet ne permet une durée de vol "
                                       f"entre {texte_duree(contrainte['min'])} et {texte_duree(contrainte['max'])} (avec la plage de vitesse réglée).")
        return "refus"
    chargement, vitesse, duree = envoi["chargement"], envoi["vitesse"] or vitesse, envoi.get("duree")
    _derniere_decision.pop(f"refus-{cp}", None)
    # Contrôle : le nombre de flottes en vol doit avoir augmenté, et les vaisseaux envoyés ne sont plus sur la lune.
    await humain.pause(1.0, 2.5)
    await page.goto(adresse_flotte(hote, cp), wait_until="load", timeout=45000)
    construction.verifier_jeu(page, hote)
    apres = await lire_etat(page)
    if not envoi_constate(lu, apres, plan):
        suspendre(f"après l'envoi depuis {nom}, les vaisseaux sont encore sur la lune et le nombre de flottes n'a pas augmenté : à vérifier dans le jeu (page Mouvements de flotte).")
        return "suspendu"
    _venue_de[suivante["cp"]] = cp
    _a_quai.discard(cp)
    _vols.pop(cp, None)  # la flotte qui était arrivée ici est repartie
    arrivee = None
    if duree:
        arrivee = int(time.time() + duree)
        _vols[suivante["cp"]] = {"depuis": cp, "duree": int(duree), "arrivee": arrivee, "vitesse": vitesse}
    vol = f", vol de {texte_duree(duree)}, arrivée prévue vers {time.strftime('%d/%m %H:%M', time.localtime(arrivee))}" if duree else ""
    noter(f"{nom} : flotte renvoyée vers {suivante['nom']} {suivante['coord']} à {vitesse * 10} % de vitesse{vol} "
          f"({resume_flotte(plan)} ; chargement : {resume_chargement(chargement)}){motif}.")
    return "envoyee"


async def passage(contexte, hote: str) -> int:
    """Un passage : renvoie la flotte de chaque lune où elle est arrivée. Renvoie le nombre de flottes envoyées."""
    r = reglage()
    lunes = [m for cp in r["lunes"] for m in _lunes_connues() if m["cp"] == cp]
    if len(lunes) < 2 or not r["vaisseaux"] or suspension["raison"]:
        return 0
    envoyees = 0
    async with verrou:
        page = await contexte.new_page()
        try:
            # Échauffement comme pour les constructions : première page du jeu SANS planète choisie.
            await page.goto(adresse_flotte(hote), wait_until="load", timeout=45000)
            construction.verifier_jeu(page, hote)
            for lune in lunes:
                if suspension["raison"]:
                    break
                cp, nom = lune["cp"], lune["nom"]
                await humain.pause(1.0, 2.5)
                await page.goto(adresse_flotte(hote, cp), wait_until="load", timeout=45000)
                construction.verifier_jeu(page, hote)
                lu = await lire_etat(page)
                if presents(lu, cp, r["vaisseaux"]):
                    _a_quai.add(cp)  # la banque est à quai : la surveillance des attaques peut commencer
                elif isinstance(lu, dict) and str(lu.get("cp")) == cp:
                    _a_quai.discard(cp)
                plan, raison = decider(lu, cp, r["vaisseaux"])
                if not plan:
                    _noter_si_change(cp, f"{nom} : {raison}.")
                    continue
                from . import depense, regroupement  # import tardif : ces modules dépendent de celui-ci
                # GRAZI-93 : la banque attend à quai que les ressources soient montées ; GRAZI-94 : et que la dépense soit faite.
                # Les deux sont toujours appelés (chacun enregistre l'arrivée de la banque).
                retenues = [regroupement.retient(cp, r), depense.retient(cp, r)]
                retenue = " ; ".join(m for m in retenues if m)
                if retenue:
                    _noter_si_change(cp, f"{nom} : la flotte est là, elle attend — {retenue}.")
                    continue
                resultat = await _renvoyer(page, hote, lunes, lune, r, lu, plan)
                if resultat == "suspendu":
                    return envoyees
                envoyees += resultat == "envoyee"
        finally:
            await page.close()
    return envoyees


# --- Sécurité : repartir tout de suite si la lune est attaquée (GRAZI-91) --------------------------


def delai_surveillance() -> float:
    """Attente avant le prochain regard sur les attaques : 20 à 40 s, tirée au hasard."""
    return random.uniform(SURVEILLANCE_MIN, SURVEILLANCE_MAX)


def a_surveiller() -> bool:
    """Faut-il regarder les attaques ? Seulement si la banque est à quai sur une lune du trajet et que rien ne la suspend."""
    r = reglage()
    return bool(_a_quai.intersection(r["lunes"])) and a_lancer()


def nombre_hostiles(texte: str) -> int | None:
    """Compteur `hostile` de la réponse de `fetchEventBox` (None si la réponse est illisible)."""
    try:
        valeur = json.loads(texte).get("hostile")
    except (ValueError, AttributeError):
        return None
    return valeur if isinstance(valeur, int) and not isinstance(valeur, bool) else None


def html_evenements(texte: str) -> str | None:
    """HTML de la liste des événements (réponse de `catchEvents`) ; None si la réponse est illisible."""
    try:
        html = json.loads(texte)["content"]["eventlist"]
    except (ValueError, KeyError, TypeError):
        return None
    return html if isinstance(html, str) else None


def attaques_sur_lunes(html: str, lunes: list[dict]) -> list[dict]:
    """Attaques (et attaques groupées) ennemies qui visent une des `lunes` [{cp, nom, coord}], d'après la liste des événements.

    Une ligne compte seulement si : flotte `hostile`, vol aller (pas un retour), mission Attaquer ou Attaque groupée, destination aux
    coordonnées d'une lune de la liste et pas une planète (même coordonnées : on regarde l'icône de la destination). L'espionnage, les
    flottes amies ou neutres et les attaques sur une planète sont ignorés. Renvoie [{id, mission, arrivee, lune}] triées par heure d'arrivée."""
    par_coord = {coordonnees(m["coord"]): m for m in lunes if coordonnees(m["coord"])}
    trouvees = []
    for ligne in re.split(r'(?=<tr[^>]*class="eventFleet")', html or "")[1:]:
        ligne = ligne.split("</tr>", 1)[0] if "</tr>" in ligne else ligne
        entete = re.match(r"<tr[^>]*>", ligne)
        entete = entete.group(0) if entete else ""
        mission = re.search(r'data-mission-type="(\d+)"', entete)
        retour = re.search(r'data-return-flight="(\w+)"', entete)
        if not mission or int(mission.group(1)) not in MISSIONS_ATTAQUE or not retour or retour.group(1) != "false":
            continue
        decompte = re.search(r'<td class="countDown">.*?class="([^"]*)"', ligne, re.S)
        if not decompte or "hostile" not in decompte.group(1).split():
            continue
        destination = re.search(r'<td class="destCoords">.*?\[(\d+):(\d+):(\d+)\]', ligne, re.S)
        if not destination:
            continue
        lune = par_coord.get(tuple(int(v) for v in destination.groups()))
        if lune is None:
            continue
        icone = re.search(r'<td class="destFleet">.*?planetIcon\s+(\w+)', ligne, re.S)
        if icone and icone.group(1) == "planet":  # même coordonnées que la lune mais c'est la planète qui est visée
            continue
        ident = re.search(r'id="eventRow-(\d+)"', entete)
        arrivee = re.search(r'data-arrival-time="(\d+)"', entete)
        trouvees.append({"id": ident.group(1) if ident else "", "mission": int(mission.group(1)),
                         "arrivee": int(arrivee.group(1)) if arrivee else None, "lune": lune})
    return sorted(trouvees, key=lambda a: (a["arrivee"] is None, a["arrivee"] or 0))


async def _lire_texte(contexte, adresse: str) -> str | None:
    """Lecture d'une adresse du jeu avec la session du joueur, sans ouvrir de page. None si le jeu ne répond pas correctement."""
    reponse = await contexte.request.get(adresse, headers={"X-Requested-With": "XMLHttpRequest"}, timeout=15000)
    return await reponse.text() if reponse.ok else None


def _heure(instant: int | None) -> str:
    return time.strftime("%H:%M:%S", time.localtime(instant)) if instant else "heure inconnue"


async def surveiller(contexte, hote: str, ouvrir_contexte) -> int:
    """Un regard sur les attaques. `contexte` : session du joueur (lectures sans page) ; `ouvrir_contexte` : fonction asynchrone qui
    ouvre un second contexte pour envoyer la flotte (fermé ensuite par cette fonction). Renvoie le nombre de flottes parties en urgence.

    Rien n'est lu si la banque n'est pas à quai ; rien n'est envoyé si la banque n'est pas (ou plus) sur la lune attaquée."""
    if not a_surveiller():
        return 0
    base = f"https://{hote}/game/index.php?page=ingame&component=eventlist"
    texte = await _lire_texte(contexte, base + "&action=fetchEventBox&asJson=1")
    hostiles = nombre_hostiles(texte) if texte else None
    if hostiles is None:
        _noter_si_change("surveillance-lecture", "Surveillance des attaques : la liste des alertes du jeu n'a pas pu être lue (nouvel essai dans quelques secondes).")
        return 0
    _derniere_decision.pop("surveillance-lecture", None)
    if hostiles == 0:
        _derniere_decision.pop("surveillance-hostile", None)
        return 0
    html = html_evenements(await _lire_texte(contexte, base + "&action=catchEvents&ajax=1") or "")
    if html is None:
        _noter_si_change("surveillance-lecture", "Surveillance des attaques : le jeu annonce une flotte hostile mais la liste des événements n'a pas pu être lue (nouvel essai dans quelques secondes).")
        return 0
    r = reglage()
    lunes = [m for cp in r["lunes"] for m in _lunes_connues() if m["cp"] == cp]
    attaques = attaques_sur_lunes(html, lunes)
    if not attaques:
        _noter_si_change("surveillance-hostile", f"Surveillance des attaques : {hostiles} flotte(s) hostile(s) annoncée(s), aucune n'est une attaque sur une lune de la banque : rien à faire.")
        return 0
    for a in attaques:
        if a["id"] not in _alertes_vues:
            _alertes_vues.append(a["id"])
            del _alertes_vues[:-ALERTES_MAX]
            noter(f"ALERTE : {'attaque groupée' if a['mission'] == 2 else 'attaque'} ennemie sur {a['lune']['nom']} {a['lune']['coord']}, arrivée prévue à {_heure(a['arrivee'])}.")
    visees = []
    for a in attaques:  # la plus proche dans le temps d'abord
        if a["lune"]["cp"] not in visees:
            visees.append(a["lune"]["cp"])
    parties = 0
    secondaire = await ouvrir_contexte()
    try:
        async with verrou:
            page = await secondaire.new_page()
            try:
                for cp in visees:
                    if suspension["raison"]:
                        break
                    lune = next(m for m in lunes if m["cp"] == cp)
                    await page.goto(adresse_flotte(hote, cp), wait_until="load", timeout=45000)
                    construction.verifier_jeu(page, hote)
                    lu = await lire_etat(page)
                    if not presents(lu, cp, r["vaisseaux"]):
                        if isinstance(lu, dict) and str(lu.get("cp")) == cp:
                            _a_quai.discard(cp)  # la banque n'est pas (plus) là : rien à protéger
                        continue
                    plan, raison = decider(lu, cp, r["vaisseaux"])
                    if not plan:
                        noter(f"ALERTE : {lune['nom']} est attaquée et la banque y est, mais elle ne peut pas partir : {raison}.")
                        continue
                    # Repartir vers une lune qui n'est pas elle-même attaquée, s'il y a le choix.
                    sures = [m for m in lunes if m["cp"] == cp or m["cp"] not in visees]
                    resultat = await _renvoyer(page, hote, sures if len(sures) >= 2 else lunes, lune, r, lu, plan, " — départ immédiat : attaque annoncée")
                    if resultat == "suspendu":
                        break
                    if resultat == "refus":
                        noter(f"ALERTE : {lune['nom']} est attaquée et la banque y est, mais le départ a été refusé : voir le journal ci-dessus.")
                    parties += resultat == "envoyee"
            finally:
                await page.close()
    finally:
        with contextlib.suppress(Exception):
            await secondaire.close()
    return parties
