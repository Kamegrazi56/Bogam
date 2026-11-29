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

Sécurité : une flotte envoyée ne se rattrape pas (elle est seulement rappelable). Bogam vérifie les vaisseaux, la destination, le type
de cible (lune), la mission et le bouton « Envoyer » AVANT de cliquer, puis relit le nombre de flottes : s'il n'a pas augmenté, il se
SUSPEND jusqu'à ce que les réglages soient enregistrés de nouveau ou que Bogam redémarre.
"""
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
    mission_possible: actif('button%(mission)d'),
    envoi_possible: actif('sendFleet'),
    chargement: d ? {metal: d.cargoMetal, crystal: d.cargoCrystal, deuterium: d.cargoDeuterium} : null,
  };
}
""" % {"mission": MISSION}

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
    """{"lunes": [cp, ...], "vaisseaux": [id, ...], "hors_planning": bool, "vitesse_min": 1..10, "vitesse_max": 1..10} — les valeurs
    invalides du fichier sont ignorées (vitesse : en pas de 10 %, par défaut de 10 % à 100 %)."""
    f = reglages._lire_fichier(FICHIER)
    brutes = f.get("lunes") if isinstance(f.get("lunes"), list) else []
    lunes = list(dict.fromkeys(str(cp) for cp in brutes if isinstance(cp, (str, int)) and not isinstance(cp, bool) and str(cp).isdigit()))
    brut_v = f.get("vaisseaux") if isinstance(f.get("vaisseaux"), list) else []
    vaisseaux = [i for i, _ in NAVIRES if i in {str(v) for v in brut_v}]
    mini, maxi = f.get("vitesse_min"), f.get("vitesse_max")
    valides = all(isinstance(v, int) and not isinstance(v, bool) and 1 <= v <= PAS_VITESSE for v in (mini, maxi)) and mini <= maxi
    mini, maxi = (mini, maxi) if valides else (1, PAS_VITESSE)
    return {"lunes": lunes, "vaisseaux": vaisseaux, "hors_planning": f.get("hors_planning") is True, "vitesse_min": mini, "vitesse_max": maxi}


def enregistrer(lunes: list[str], vaisseaux: list[str], hors_planning: bool, vitesse_min: int = 1, vitesse_max: int = PAS_VITESSE) -> None:
    """`lunes` : identifiants des lunes cochées ; `vaisseaux` : types de vaisseaux cochés ; `hors_planning` : agir même hors des
    plages du planning ; `vitesse_min` / `vitesse_max` : pas de vitesse (1 à 10 = 10 % à 100 %), tirée au hasard entre les deux. Refuse tout (rien d'écrit) si une valeur est mauvaise. Enregistrer lève aussi la suspension de sécurité.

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
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    donnees = reglages._lire_fichier(FICHIER)  # on garde les clés qui ne sont pas dans la page
    donnees.update(
        lunes=[cp for cp in connues if cp in choisies],  # ordre de la liste des planètes
        vaisseaux=[i for i, _ in NAVIRES if i in types],
        hors_planning=bool(hors_planning), vitesse_min=vitesse_min, vitesse_max=vitesse_max,
    )
    reglages._ecrire_fichier(FICHIER, donnees)
    lever_suspension()
    _derniere_decision.clear()
    _venue_de.clear()


def valeurs_formulaire(saisie: dict | None = None) -> dict:
    """Ce que le formulaire affiche : la saisie refusée (si elle existe) sinon les valeurs enregistrées."""
    r = reglage()
    if saisie is None:
        return r
    return {
        "lunes": list(saisie["lunes"]), "vaisseaux": list(saisie["vaisseaux"]), "hors_planning": bool(saisie["hors_planning"]),
        "vitesse_min": saisie["vitesse_min"], "vitesse_max": saisie["vitesse_max"],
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
_venue_de: dict[str, str] = {}  # lune d'arrivée -> lune d'où la flotte vient d'être envoyée (en mémoire : oubliée au redémarrage)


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


def envoi_conforme(lu: dict | None, plan: dict[str, int], coord: tuple[int, int, int], vitesse: int | None = None) -> str:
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


async def preparer_envoi(page, plan: dict[str, int], coord: tuple[int, int, int], vitesse: int | None = None) -> dict:
    """Étapes 1 et 2 jusqu'au bouton « Envoyer » (non cliqué). Renvoie le dernier état lu ; lève EnvoiRefuse si une vérification échoue."""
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
    motif = envoi_conforme(lu, plan, coord, vitesse)
    if motif:
        raise EnvoiRefuse(motif)
    return lu


async def envoyer(page, plan: dict[str, int], coord: tuple[int, int, int], vitesse: int | None = None) -> dict:
    """Prépare puis envoie UNE flotte. Après le clic, le jeu recharge la page. Renvoie le chargement envoyé."""
    lu = await preparer_envoi(page, plan, coord, vitesse)
    await humain.pause()
    await page.locator("#sendFleet").click(timeout=8000)
    await page.wait_for_timeout(4000)
    try:
        await page.wait_for_load_state("load", timeout=20000)
    except Exception:
        pass
    return lu.get("chargement") or {}


async def passage(contexte, hote: str) -> int:
    """Un passage : renvoie la flotte de chaque lune où elle est arrivée. Renvoie le nombre de flottes envoyées."""
    r = reglage()
    lunes = [m for cp in r["lunes"] for m in _lunes_connues() if m["cp"] == cp]
    if len(lunes) < 2 or not r["vaisseaux"] or suspension["raison"]:
        return 0
    envoyees = 0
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
            plan, raison = decider(lu, cp, r["vaisseaux"])
            if not plan:
                _noter_si_change(cp, f"{nom} : {raison}.")
                continue
            suivante = choisir_destination(lunes, cp, _venue_de.get(cp))
            vitesse = choisir_vitesse(r["vitesse_min"], r["vitesse_max"])
            coord = coordonnees(suivante["coord"]) if suivante else None
            if suivante is None or coord is None:
                _noter_si_change(cp, f"{nom} : la flotte est là mais aucune autre lune n'est connue : rien n'est envoyé.")
                continue
            _derniere_decision.pop(cp, None)
            try:
                chargement = await envoyer(page, plan, coord, vitesse)
            except EnvoiRefuse as refus:
                _noter_si_change(f"refus-{cp}", f"{nom} : la flotte est là mais rien n'est envoyé — {refus}.")
                continue
            except construction.SessionPerdue:
                raise
            except Exception as erreur:  # le clic a peut-être eu lieu : on ne réessaie pas sans avoir relu les compteurs
                motif = (str(erreur).splitlines() or [""])[0][:100]
                suspendre(f"erreur pendant l'envoi depuis {nom} ({type(erreur).__name__} : {motif}).")
                return envoyees
            _derniere_decision.pop(f"refus-{cp}", None)
            # Contrôle : le nombre de flottes en vol doit avoir augmenté, et les vaisseaux envoyés ne sont plus sur la lune.
            await humain.pause(1.0, 2.5)
            await page.goto(adresse_flotte(hote, cp), wait_until="load", timeout=45000)
            construction.verifier_jeu(page, hote)
            apres = await lire_etat(page)
            if not envoi_constate(lu, apres, plan):
                suspendre(f"après l'envoi depuis {nom}, les vaisseaux sont encore sur la lune et le nombre de flottes n'a pas augmenté : à vérifier dans le jeu (page Mouvements de flotte).")
                return envoyees
            envoyees += 1
            _venue_de[suivante["cp"]] = cp
            noter(f"{nom} : flotte renvoyée vers {suivante['nom']} {suivante['coord']} à {vitesse * 10} % de vitesse "
                  f"({resume_flotte(plan)} ; chargement : {resume_chargement(chargement)}).")
    finally:
        await page.close()
    return envoyees
