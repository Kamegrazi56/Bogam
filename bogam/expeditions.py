"""Expéditions automatiques : Bogam remplit les slots d'expédition en envoyant la flotte réglée en position 16.

Ce qui a été OBSERVÉ sur le vrai jeu (univers Galileo, 29/11/2026, avec l'accord de l'utilisateur, une flotte de test
envoyée depuis G3-399 : 5000 grands transporteurs + 1 éclaireur) :
- la page `component=fleetdispatch` (Flotte) affiche « Flottes : 1/26 » et « Expéditions : 0/8 » (`#slots`), et son code
  contient les mêmes valeurs : `expeditionCount`, `maxExpeditionCount`, `fleetCount`, `maxFleetCount`. Les slots sont ceux
  du COMPTE : la page d'une autre planète (`&cp=<cp>`) donne les mêmes nombres. Une expédition occupe un slot
  d'expédition ET un slot de flotte ;
- `&cp=<cp>` choisit la planète de départ ; `shipsOnPlanet` ([{id, number}]) donne les vaisseaux présents sur elle ;
- étape 1 : un champ par vaisseau (`#shipsChosen li.technology[data-technology=<id>] input`), puis `#continueToFleet2` ;
- étape 2 : la destination vaut par défaut les coordonnées de la planète de départ ; on change seulement `#position`
  (16). La mission Expédition est `#missionButton15` (`#button15` a la classe « on » quand elle est possible) ; le temps
  d'expédition (`#expeditiontime`) vaut 1 h par défaut et n'est pas touché ; `#sendFleet` envoie ;
- après l'envoi, le jeu recharge la page : les compteurs passent à « 1/8 » et « 2/26 » et les vaisseaux partis disparaissent
  de la planète. L'expédition apparaît dans `component=movement` (`data-mission-type="15"`).

Règle (demandée par l'utilisateur) : l'utilisateur règle la flotte à envoyer et les planètes de départ. À chaque passage,
Bogam lit les slots libres puis, planète après planète (dans l'ordre des réglages), envoie la flotte autant de fois que
les slots libres ET les vaisseaux de la planète le permettent, sans dépasser le nombre maximum réglé pour cette planète
(case vide : pas de limite autre que les slots et les vaisseaux). Ce maximum compte les expéditions envoyées depuis la
planète pendant UN passage. Les lunes ne sont pas gérées.

Sécurité : une flotte envoyée ne se rattrape pas. Bogam vérifie chaque étape AVANT de cliquer sur « Envoyer », et après
chaque envoi il relit les compteurs : s'ils n'ont pas bougé, il se SUSPEND (plus aucun envoi) jusqu'à ce que les réglages
soient enregistrés de nouveau ou que Bogam redémarre.
"""
import time

from . import construction, humain, reglages
from . import journal as journal_commun

FICHIER = "expeditions.json"
MISSION = 15  # OBSERVÉ : « Expédition »
POSITION = 16  # demandé par l'utilisateur : la position « profondeurs de l'espace » de la galaxie et du système du départ
QUANTITE_MAX = 999_999_999
MAX_PAR_PLANETE = 99  # plafond du réglage « expéditions par passage et par planète »
JOURNAL_MAX = 30

# OBSERVÉ (29/11/2026) sur la page Flotte : (identifiant du vaisseau, nom affiché par le jeu)
NAVIRES = [
    ("202", "Petit transporteur"), ("203", "Grand transporteur"), ("204", "Chasseur léger"), ("205", "Chasseur lourd"),
    ("206", "Croiseur"), ("207", "Vaisseau de bataille"), ("208", "Vaisseau de colonisation"), ("209", "Recycleur"),
    ("210", "Sonde d'espionnage"), ("211", "Bombardier"), ("213", "Destructeur"), ("214", "Étoile de la mort"),
    ("215", "Traqueur"), ("218", "Faucheur"), ("219", "Éclaireur"),
]
NOM_NAVIRE = dict(NAVIRES)

_SCRIPT_ETAT = """
() => ({
  exp: window.expeditionCount, maxExp: window.maxExpeditionCount,
  flottes: window.fleetCount, maxFlottes: window.maxFleetCount,
  vacances: window.isOnVacation === true,
  navires: Object.fromEntries((window.shipsOnPlanet || []).map(s => [String(s.id), s.number])),
  planete: window.currentPlanet || null,
})
"""

_SCRIPT_ENVOI = """
() => {
  const d = window.fleetDispatcher, p = window.currentPlanet;
  const cible = d && d.targetPlanet;
  return {
    navires: Object.fromEntries(((d && d.shipsToSend) || []).map(s => [String(s.id), s.number])),
    cible: cible ? {galaxy: cible.galaxy, system: cible.system, position: cible.position} : null,
    depart: p ? {galaxy: p.galaxy, system: p.system, position: p.position} : null,
    mission: d ? d.mission : null,
    mission_possible: !!document.getElementById('button%(mission)d') && /\\bon\\b/.test(document.getElementById('button%(mission)d').className),
    envoi_possible: !!document.getElementById('sendFleet') && /\\bon\\b/.test(document.getElementById('sendFleet').className),
  };
}
""" % {"mission": MISSION}

# --- Réglages ---------------------------------------------------------------------------------


def reglage() -> dict:
    """{"flotte": {id_vaisseau: nombre}, "planetes": [cp, ...], "max_par_planete": {cp: nombre}} — les valeurs invalides
    du fichier sont ignorées. Une planète sans nombre dans `max_par_planete` n'a pas de limite (que les slots et les vaisseaux)."""
    f = reglages._lire_fichier(FICHIER)
    brut = f.get("flotte") if isinstance(f.get("flotte"), dict) else {}
    flotte = {
        i: n for i, _ in NAVIRES
        if isinstance(n := brut.get(i), int) and not isinstance(n, bool) and 1 <= n <= QUANTITE_MAX
    }
    brutes = f.get("planetes") if isinstance(f.get("planetes"), list) else []
    planetes = [str(cp) for cp in brutes if isinstance(cp, (str, int)) and str(cp).isdigit()]
    planetes = list(dict.fromkeys(planetes))
    brut_max = f.get("max_par_planete") if isinstance(f.get("max_par_planete"), dict) else {}
    maxima = {
        cp: n for cp in planetes
        if isinstance(n := brut_max.get(cp), int) and not isinstance(n, bool) and 1 <= n <= MAX_PAR_PLANETE
    }
    return {"flotte": flotte, "planetes": planetes, "max_par_planete": maxima}


def enregistrer(saisie: dict, planetes: list[str]) -> None:
    """`saisie` : {"navire-<id>": "texte"} (case vide : aucun vaisseau de ce type) et {"max-<cp>": "texte"} (case vide :
    pas de limite pour cette planète) ; `planetes` : cp cochés.

    Refuse tout (rien d'écrit) si une valeur est mauvaise. Seules les planètes lues dans le jeu (catalogue des
    constructions) sont acceptées. Enregistrer lève aussi la suspension de sécurité."""
    erreurs, flotte = [], {}
    for ident, nom in NAVIRES:
        texte = str(saisie.get(f"navire-{ident}", "")).strip().replace(" ", "").replace(".", "")
        if not texte:
            continue
        if not texte.isascii() or not texte.isdigit() or not 1 <= int(texte) <= QUANTITE_MAX:
            erreurs.append(f"{nom} : un nombre entier de 1 à {QUANTITE_MAX:,}".replace(",", " ") + ", ou la case vide.")
            continue
        flotte[ident] = int(texte)
    connues = [p["cp"] for p in construction.catalogue()["planetes"]]
    choisies = list(dict.fromkeys(str(cp) for cp in planetes))
    inconnues = [cp for cp in choisies if cp not in connues]
    if inconnues:
        erreurs.append("Planète de départ inconnue : lisez d'abord vos planètes (page Constructions).")
    maxima = {}
    for cp in choisies:
        texte = str(saisie.get(f"max-{cp}", "")).strip()
        if not texte:
            continue
        nom = next((p["nom"] for p in construction.catalogue()["planetes"] if p["cp"] == cp), cp)
        if not texte.isascii() or not texte.isdigit() or not 1 <= int(texte) <= MAX_PAR_PLANETE:
            erreurs.append(f"{nom} : nombre maximum d'expéditions, un entier de 1 à {MAX_PAR_PLANETE}, ou la case vide.")
            continue
        maxima[cp] = int(texte)
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    donnees = reglages._lire_fichier(FICHIER)  # on garde les clés qui ne sont pas dans la page
    ordre = [cp for cp in connues if cp in choisies]  # ordre de la liste des planètes
    donnees.update(flotte=flotte, planetes=ordre, max_par_planete={cp: maxima[cp] for cp in ordre if cp in maxima})
    reglages._ecrire_fichier(FICHIER, donnees)
    lever_suspension()


def planetes_connues() -> list[dict]:
    """Planètes lues dans le jeu : [{cp, nom, coord}]."""
    return [{k: p.get(k, "") for k in ("cp", "nom", "coord")} for p in construction.catalogue()["planetes"]]


def valeurs_formulaire(saisie: dict | None = None, planetes: list[str] | None = None) -> dict:
    """Ce que le formulaire affiche : la saisie refusée (si elle existe) sinon les valeurs enregistrées."""
    r = reglage()
    return {
        "flotte": {i: (saisie or {}).get(f"navire-{i}", str(r["flotte"].get(i, ""))) for i, _ in NAVIRES},
        "planetes": planetes if planetes is not None else r["planetes"],
        "max": {cp: (saisie or {}).get(f"max-{cp}", str(r["max_par_planete"].get(cp, ""))) for cp in
                [p["cp"] for p in construction.catalogue()["planetes"]]},
    }


def a_lancer() -> bool:
    """Y a-t-il de quoi envoyer ? Il faut une flotte et au moins une planète de départ (et pas de suspension)."""
    r = reglage()
    return bool(r["flotte"] and r["planetes"]) and not suspension["raison"]


# --- Suivi en mémoire : slots lus, suspension et journal ----------------------------------------

journal: list[str] = []
etat_slots: dict = {"expeditions": None, "flottes": None, "lu_le": ""}  # {"expeditions": (utilisés, max), ...}
suspension = {"raison": ""}
_derniere_decision: dict[str, str] = {}


def noter(texte: str) -> None:
    journal.insert(0, time.strftime("%d/%m %H:%M") + " — " + texte)
    del journal[JOURNAL_MAX:]
    journal_commun.ajouter("Expéditions", texte)


def suspendre(raison: str) -> None:
    suspension["raison"] = raison
    noter(f"SUSPENDU : {raison} Aucune expédition ne sera plus envoyée tant que les réglages ne sont pas enregistrés de nouveau.")


def lever_suspension() -> None:
    suspension["raison"] = ""
    _derniere_decision.clear()


def _noter_si_change(cle: str, texte: str) -> None:
    if _derniere_decision.get(cle) != texte:  # une ligne seulement quand la situation change
        _derniere_decision[cle] = texte
        noter(texte)


# --- Décision (sans navigateur : facile à tester) -----------------------------------------------


def _entier(valeur) -> int | None:
    return valeur if isinstance(valeur, int) and not isinstance(valeur, bool) and valeur >= 0 else None


def lire_compteurs(etat: dict | None) -> tuple[int, int, int, int] | None:
    """(expéditions utilisées, max, flottes utilisées, max), ou None si la page n'a pas pu être lue."""
    if not isinstance(etat, dict):
        return None
    valeurs = tuple(_entier(etat.get(k)) for k in ("exp", "maxExp", "flottes", "maxFlottes"))
    return None if None in valeurs else valeurs


def combien(etat: dict | None, flotte: dict) -> tuple[int, str]:
    """Combien de flottes envoyer MAINTENANT depuis la planète lue ? Renvoie (nombre, explication)."""
    compteurs = lire_compteurs(etat)
    if compteurs is None or not isinstance(etat.get("navires"), dict):
        return 0, "la page Flotte n'a pas pu être lue : rien n'est fait"
    if etat.get("vacances"):
        return 0, "le compte est en mode vacances : rien n'est fait"
    exp, max_exp, flottes, max_flottes = compteurs
    if exp >= max_exp:
        return 0, f"tous les slots d'expédition sont pris ({exp}/{max_exp})"
    if flottes >= max_flottes:
        return 0, f"tous les slots de flotte sont pris ({flottes}/{max_flottes})"
    par_navires = []
    for ident, voulu in flotte.items():
        present = _entier(etat["navires"].get(ident)) or 0
        if present < voulu:
            return 0, f"pas assez de {NOM_NAVIRE.get(ident, ident)} sur cette planète ({present} sur {voulu} demandés)"
        par_navires.append(present // voulu)
    return min(max_exp - exp, max_flottes - flottes, *par_navires), "slots libres et vaisseaux suffisants"


def _resume_flotte(flotte: dict) -> str:
    return " + ".join(f"{n} {NOM_NAVIRE.get(i, i)}" for i, n in flotte.items())


# --- Actions dans le jeu ------------------------------------------------------------------------


def adresse_flotte(hote: str, cp: str = "") -> str:
    return construction.adresse_page(hote, "fleetdispatch", cp)


async def lire_etat(page) -> dict:
    return await construction._evaluer(page, _SCRIPT_ETAT)


async def _taper(page, selecteur: str, valeur: str) -> None:
    """Comme un joueur : clic dans le champ, ancien contenu effacé, touches tapées une à une, puis Tab."""
    champ = page.locator(selecteur)
    await champ.click(timeout=8000)
    await champ.press("Control+A")
    await champ.press("Delete")
    await champ.press_sequentially(valeur, delay=60)
    await champ.press("Tab")


class EnvoiRefuse(Exception):
    """Une vérification a échoué AVANT le clic sur « Envoyer » : rien n'est parti."""


async def preparer_envoi(page, flotte: dict) -> None:
    """Étapes 1 et 2 jusqu'au bouton « Envoyer » (non cliqué). Lève EnvoiRefuse si une vérification échoue."""
    for ident, nombre in flotte.items():
        selecteur = f"#shipsChosen li.technology[data-technology='{ident}'] input"
        if await page.locator(selecteur).count() != 1:
            raise EnvoiRefuse(f"champ introuvable pour {NOM_NAVIRE.get(ident, ident)}")
        await _taper(page, selecteur, str(nombre))
    lu = await construction._evaluer(page, _SCRIPT_ENVOI)
    if lu["navires"] != flotte:
        raise EnvoiRefuse(f"les vaisseaux saisis ne sont pas ceux voulus ({lu['navires']})")
    await page.locator("#continueToFleet2").click(timeout=8000)
    try:
        await page.locator("#fleet2").wait_for(state="visible", timeout=8000)
    except Exception:
        raise EnvoiRefuse("la page de destination ne s'est pas ouverte")
    await _taper(page, "#position", str(POSITION))
    try:
        await page.wait_for_function(
            "() => window.fleetDispatcher && window.fleetDispatcher.targetPlanet && window.fleetDispatcher.targetPlanet.position === %d" % POSITION,
            timeout=10000,
        )
    except Exception:
        raise EnvoiRefuse(f"la position {POSITION} n'a pas été prise en compte")
    lu = await construction._evaluer(page, _SCRIPT_ENVOI)
    cible, depart = lu["cible"], lu["depart"]
    if not cible or not depart or (cible["galaxy"], cible["system"]) != (depart["galaxy"], depart["system"]) or cible["position"] != POSITION:
        raise EnvoiRefuse(f"destination inattendue ({cible}) pour un départ de {depart}")
    # OBSERVÉ (29/11/2026) : juste après la saisie de la position, le jeu n'a pas encore vérifié la destination ; la mission
    # ne devient possible (classe « on ») qu'un instant plus tard. On attend donc qu'il l'indique.
    try:
        await page.wait_for_function(
            "() => { const b = document.getElementById('button%d'); return !!b && /\\bon\\b/.test(b.className); }" % MISSION,
            timeout=10000,
        )
    except Exception:
        raise EnvoiRefuse("la mission Expédition n'est pas proposée par le jeu pour cette destination")
    await page.locator(f"#missionButton{MISSION}").click(timeout=8000)
    try:
        await page.wait_for_function("() => window.fleetDispatcher && window.fleetDispatcher.mission === %d" % MISSION, timeout=8000)
    except Exception:
        raise EnvoiRefuse("la mission Expédition n'a pas été retenue")
    lu = await construction._evaluer(page, _SCRIPT_ENVOI)
    if not lu["envoi_possible"]:
        raise EnvoiRefuse("le bouton « Envoyer la flotte » n'est pas actif")


async def envoyer(page, flotte: dict) -> None:
    """Prépare puis envoie UNE flotte. Après le clic, le jeu recharge la page : on attend la fin du chargement."""
    await preparer_envoi(page, flotte)
    await humain.pause()
    await page.locator("#sendFleet").click(timeout=8000)
    await page.wait_for_timeout(4000)
    try:
        await page.wait_for_load_state("load", timeout=20000)
    except Exception:
        pass


def _memoriser(etat: dict | None) -> None:
    c = lire_compteurs(etat)
    if c:
        etat_slots.update(expeditions=(c[0], c[1]), flottes=(c[2], c[3]), lu_le=time.strftime("%d/%m %H:%M"))


async def passage(contexte, hote: str) -> int:
    """Un passage : remplit les slots d'expédition libres. Renvoie le nombre de flottes envoyées."""
    r = reglage()
    if not (r["flotte"] and r["planetes"]) or suspension["raison"]:
        return 0
    noms = {p["cp"]: p["nom"] for p in construction.catalogue()["planetes"]}
    envoyees = 0
    page = await contexte.new_page()
    try:
        # Échauffement comme pour les constructions : première page du jeu SANS planète choisie.
        await page.goto(adresse_flotte(hote), wait_until="load", timeout=45000)
        construction.verifier_jeu(page, hote)
        for cp in r["planetes"]:
            nom = noms.get(cp, cp)
            avant = None  # compteur d'expéditions lu avant le dernier envoi
            limite = r["max_par_planete"].get(cp)  # None : pas de limite pour cette planète
            depuis_cette_planete = 0
            while True:
                if limite is not None and depuis_cette_planete >= limite:
                    _noter_si_change(f"{cp}", f"{nom} : maximum de {limite} expédition(s) par passage atteint.")
                    break
                await humain.pause(1.0, 2.5)
                await page.goto(adresse_flotte(hote, cp), wait_until="load", timeout=45000)
                construction.verifier_jeu(page, hote)
                etat = await lire_etat(page)
                _memoriser(etat)
                compteurs = lire_compteurs(etat)
                if avant is not None and (compteurs is None or compteurs[0] <= avant):
                    suspendre(f"après un envoi depuis {nom}, le nombre d'expéditions n'a pas augmenté : à vérifier dans le jeu (page Mouvements de flotte).")
                    return envoyees
                nombre, raison = combien(etat, r["flotte"])
                if nombre <= 0:
                    _noter_si_change(f"{cp}", f"{nom} : rien envoyé — {raison}.")
                    if compteurs and (compteurs[0] >= compteurs[1] or compteurs[2] >= compteurs[3]):
                        return envoyees  # plus aucun slot : inutile de regarder les autres planètes
                    break
                _derniere_decision.pop(f"{cp}", None)
                try:
                    await envoyer(page, r["flotte"])
                except EnvoiRefuse as refus:
                    _noter_si_change(f"refus-{cp}", f"{nom} : rien envoyé — {refus}.")
                    break
                except construction.SessionPerdue:
                    raise
                except Exception as erreur:  # le clic a peut-être eu lieu : on ne réessaie pas sans avoir relu les compteurs
                    motif = (str(erreur).splitlines() or [""])[0][:100]
                    suspendre(f"erreur pendant l'envoi depuis {nom} ({type(erreur).__name__} : {motif}).")
                    return envoyees
                envoyees += 1
                depuis_cette_planete += 1
                avant = compteurs[0]
                noter(f"{nom} : expédition envoyée en position {POSITION} ({_resume_flotte(r['flotte'])}).")
    finally:
        await page.close()
    return envoyees
