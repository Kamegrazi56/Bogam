"""Regroupement des ressources vers la banque (GRAZI-93) : les ressources non dépensées des planètes sont montées sur la lune de la banque.

Ce que le joueur a demandé (GRAZI-90) : « envoyer sur la lune d'arrivée de la banque les ressources des planètes non dépensées afin de
les mettre dans la banque et de les cacher ». Deux temps :
1. Pendant que la banque vole (son heure d'arrivée est connue : `banque_flotte.vols_en_cours()`), chaque AUTRE planète qui a plus de X
   millions de ressources envoie ses ressources vers la PLANÈTE de la lune d'arrivée, avec les grands et petits transporteurs qu'elle
   a (mission Transporter). L'heure de départ et la vitesse sont choisies pour que les ressources arrivent au plus près de l'arrivée de
   la banque (la vitesse se règle par pas de 10 % : l'écart n'est donc jamais parfaitement nul). Si l'écart voulu ne peut pas être tenu
   (trop tard même à pleine vitesse), la planète est laissée de côté pour ce vol.
2. Quand la banque est à quai, les transporteurs de la planète de la lune d'arrivée montent les ressources de la planète vers la lune
   (mission Transporter, vitesse maximale), par envois successifs. La banque est RETENUE à quai (voir `retient`, appelée par le passage de
   la banque) jusqu'à ce qu'il reste moins de Y millions sur la planète ET que le dernier envoi soit arrivé sur la lune, ou jusqu'au
   temps maximum à quai. Elle repart alors comme d'habitude et charge tout ce qui est sur la lune.

L'attaque reste prioritaire : le départ d'urgence de la banque (`banque_flotte.surveiller`) ne passe jamais par ce module et ne
l'attend jamais. Les ressources exposées pendant le regroupement (sur la planète, puis à quai) sont un risque accepté par le joueur.

Ce qui est OBSERVÉ (voir le docstring de `banque_flotte`) : la page Flotte d'une lune (et, par la même mise en page, celle d'une planète :
`shipsOnPlanet`, `fleetCount`, `#selectMax…`, `#sendFleet`, `fleetDispatcher.targetPlanet`, `#pbutton` / `#mbutton`), les ressources
`metalOnPlanet` / `crystalOnPlanet` / `deuteriumOnPlanet`, les durées calculées par le jeu (`fleetHelper.calcDuration`), les vaisseaux
202 (petit transporteur) et 203 (grand transporteur).
PAS OBSERVÉ (le jeu n'était pas ouvert le 29/11/2026 pendant le développement, et aucun envoi réel n'a été fait) : la page Flotte d'une
PLANÈTE avec une vraie flotte, le numéro de la mission Transporter (3 : numérotation du jeu, comme le 4 « Stationner » observé), la valeur
du type « planète » de `targetPlanet` (on prend celle de `currentPlanet.type` de la planète d'où l'on part, jamais celle d'une lune), le
message du jeu après l'envoi. Chaque étape est donc VÉRIFIÉE avant de cliquer sur « Envoyer » (mission proposée par le jeu, destination,
type de cible, vaisseaux, vitesse, chargement non vide, heure d'arrivée dans l'écart permis) et l'envoi est refusé au moindre doute.
Si l'état est incertain APRÈS un clic, le regroupement se SUSPEND (jamais la banque elle-même) jusqu'à ce que les réglages soient
enregistrés de nouveau.

Limites connues : les heures d'arrivée de la banque sont gardées en mémoire (oubliées au redémarrage : pas de phase 1 pour le vol en cours
à ce moment-là) ; la phase 1 fait un seul envoi par planète et par vol (limité par la capacité des transporteurs).
"""
import random
import time

from . import banque_flotte as bf
from . import construction, expeditions, humain

MISSION_TRANSPORT = 3  # numérotation du jeu (4 = Stationner observé) ; le bouton `#button3` doit être « on » avant tout clic
TRANSPORTEURS = ("202", "203")  # petit et grand transporteur (OBSERVÉS dans la liste des vaisseaux de la page Flotte)
PAS_RAPIDE = bf.PAS_VITESSE  # phase 2 : toujours à pleine vitesse (le vol planète → lune est très court)
MARGE_DEPART = 60  # secondes : on part quand le départ idéal est à moins d'une minute
MARGE_ARRIVEE = 15  # secondes d'attente après une heure d'arrivée prévue avant de relire (le jeu traite l'arrivée avec un léger retard)
TICK_QUAI = (25, 45)  # secondes entre deux regards sur la planète tant que la banque est à quai (tirée au hasard)
ARRIVEE_A_VERIFIER = (20, 1800)  # on cherche la banque sur sa lune de 20 s à 30 min après son heure d'arrivée prévue
MILLION = 1_000_000

suspension = {"raison": ""}
_suivi: dict[str, dict] = {}  # lune d'arrivée -> {arrivee, planetes: {cp: {etat, reveil}}} : phase 1 du vol en cours
_quai: dict[str, dict] = {}  # lune où la banque est à quai -> {depuis, libre, arrivee_max, retour, reveil, envois}
_attendu: dict[str, float] = {}  # planète d'arrivée -> heure UNIX de la dernière arrivée de ressources envoyées par la phase 1
_verifie: dict[str, float] = {}  # lune -> dernière fois où l'on a cherché la banque arrivée


def suspendre(raison: str) -> None:
    suspension["raison"] = raison
    bf.noter(f"Regroupement SUSPENDU : {raison} Aucun transporteur ne sera plus envoyé tant que les réglages ne sont pas enregistrés de nouveau "
             "(la banque, elle, continue).")


def lever_suspension() -> None:
    suspension["raison"] = ""


# --- Décisions (sans navigateur : faciles à tester) --------------------------------------------------


def planete_de_lune(cp_lune: str) -> dict | None:
    """La planète qui porte la lune `cp_lune` : {cp, nom, coord}, ou None si Bogam ne la connaît pas."""
    for p in construction.catalogue()["planetes"]:
        if isinstance(p, dict) and str(p.get("lune") or "") == str(cp_lune) and str(p.get("cp") or "").isdigit() and bf.coordonnees(p.get("coord", "")):
            return {"cp": str(p["cp"]), "nom": p.get("nom") or f"planète {p['cp']}", "coord": p["coord"]}
    return None


def autres_planetes(cp_destination: str) -> list[dict]:
    """Les planètes connues, sauf celle de destination : [{cp, nom, coord}]."""
    return [{"cp": str(p["cp"]), "nom": p.get("nom") or f"planète {p['cp']}", "coord": p.get("coord", "")}
            for p in construction.catalogue()["planetes"]
            if isinstance(p, dict) and str(p.get("cp") or "").isdigit() and str(p["cp"]) != str(cp_destination)]


def total_ressources(lu: dict | None) -> int | None:
    """Métal + cristal + deutérium présents sur la planète lue ; None si une valeur manque ou est illisible."""
    ressources = lu.get("ressources") if isinstance(lu, dict) else None
    if not isinstance(ressources, dict):
        return None
    valeurs = [ressources.get(cle) for cle, _, _ in bf.RESSOURCES]
    if not all(isinstance(v, (int, float)) and not isinstance(v, bool) and v >= 0 for v in valeurs):
        return None
    return int(sum(valeurs))


def transporteurs(lu: dict | None) -> dict[str, int]:
    """Petits et grands transporteurs présents sur la page Flotte lue : {id: nombre}."""
    navires = lu.get("navires") if isinstance(lu, dict) and isinstance(lu.get("navires"), dict) else {}
    return {i: n for i in TRANSPORTEURS if isinstance(n := navires.get(i), int) and not isinstance(n, bool) and n > 0}


def verifier_page(lu: dict | None, cp: str, planete: bool) -> str:
    """Motif pour lequel la page lue ne convient pas, ou « ». `planete` : on attend une planète (sinon une lune)."""
    if not isinstance(lu, dict) or not isinstance(lu.get("navires"), dict) or not isinstance(lu.get("planete"), dict):
        return "la page Flotte n'a pas pu être lue"
    if str(lu.get("cp")) != str(cp):
        return f"la page lue ({lu.get('cp')}) n'est pas celle demandée ({cp})"
    type_page = lu["planete"].get("type")
    if type_page is None or (type_page == bf.TYPE_LUNE) == planete:
        return "la page lue n'est pas " + ("une planète" if planete else "une lune")
    if lu.get("vacances"):
        return "le compte est en mode vacances"
    flottes, maxi = lu.get("flottes"), lu.get("maxFlottes")
    if not all(isinstance(v, int) and not isinstance(v, bool) for v in (flottes, maxi)):
        return "les slots de flotte n'ont pas pu être lus"
    if flottes >= maxi:
        return f"tous les slots de flotte sont pris ({flottes}/{maxi})"
    return ""


def decider_depart(durees: dict, restant: float, ecart: float, marge: float = MARGE_DEPART) -> tuple[str, int | None, float, str]:
    """Quand partir et à quelle vitesse pour arriver au plus près de l'arrivée de la banque.

    `durees` : {pas (1 à 10): durée de vol en secondes} telle que le jeu la calcule ; `restant` : secondes avant l'arrivée de la banque ;
    `ecart` : retard maximal accepté (secondes). Renvoie (verdict, pas, secondes d'attente, raison) avec verdict « envoyer »,
    « attendre » ou « abandon ». On prend le pas le plus LENT dont la durée tient dans le temps restant (donc on arrive juste avant la
    banque, au plus proche) et on attend l'heure de départ ; si même le pas le plus rapide arrive trop tard, on envoie à pleine vitesse
    seulement si le retard reste dans l'écart permis."""
    valides = {p: d for p, d in durees.items() if isinstance(p, int) and 1 <= p <= bf.PAS_VITESSE and isinstance(d, (int, float))
               and not isinstance(d, bool) and d > 0}
    if not valides:
        return "abandon", None, 0, "le jeu n'a donné aucune durée de vol lisible"
    tiennent = {p: d for p, d in valides.items() if d <= restant}
    if tiennent:
        pas = max(tiennent, key=lambda p: (tiennent[p], -p))
        attente = restant - tiennent[pas]
        return ("attendre", pas, attente, "") if attente > marge else ("envoyer", pas, 0, "")
    pas = min(valides, key=lambda p: (valides[p], -p))
    retard = valides[pas] - restant
    if retard <= ecart:
        return "envoyer", pas, 0, ""
    return "abandon", None, 0, f"même à pleine vitesse, les ressources arriveraient {bf.texte_duree(retard)} après la banque (écart permis : {bf.texte_duree(ecart)})"


def conforme(lu: dict | None, plan: dict[str, int], coord: tuple[int, int, int], type_cible: int, pas: int, arrivee: tuple[int, float] | None = None,
             charger: dict[str, int] | None = None) -> str:
    """Vérification AVANT « Envoyer » : motif du refus, ou « ». `arrivee` : (heure UNIX de la banque, écart permis en secondes) pour la phase 1 ;
    `charger` : chargement EXACT voulu {metal, crystal, deuterium} (dépense, GRAZI-94) ; sans lui, tout ce que le jeu permet de charger."""
    if not isinstance(lu, dict):
        return "l'état de l'envoi n'a pas pu être lu"
    if lu.get("navires") != plan:
        return f"les vaisseaux saisis ne sont pas ceux voulus ({lu.get('navires')})"
    cible = lu.get("cible")
    if not isinstance(cible, dict) or (cible.get("galaxy"), cible.get("system"), cible.get("position")) != coord:
        return f"destination inattendue ({cible})"
    if cible.get("type") != type_cible:
        return f"le type de la destination n'est pas celui voulu ({cible.get('type')})"
    if lu.get("mission") != MISSION_TRANSPORT:
        return "la mission Transporter n'a pas été retenue"
    if lu.get("vitesse") != pas:
        return f"la vitesse voulue ({pas * 10} %) n'a pas été retenue par le jeu"
    chargement = lu.get("chargement") if isinstance(lu.get("chargement"), dict) else {}
    if not any(isinstance(v, (int, float)) and not isinstance(v, bool) and v > 0 for v in chargement.values()):
        return "rien n'a pu être chargé sur les transporteurs"
    if charger is not None:
        for cle, voulu in charger.items():
            charge = chargement.get(cle)
            if not isinstance(charge, (int, float)) or isinstance(charge, bool) or int(charge) != voulu:
                return f"le chargement saisi ({cle} : {charge}) n'est pas celui voulu ({voulu})"
    duree = lu.get("duree")
    if not isinstance(duree, (int, float)) or isinstance(duree, bool) or duree <= 0:
        return "la durée de vol n'a pas pu être lue"
    if arrivee is not None:
        decalage = time.time() + duree - arrivee[0]
        if decalage > arrivee[1]:
            return f"les ressources arriveraient {bf.texte_duree(decalage)} après la banque (écart permis : {bf.texte_duree(arrivee[1])})"
    if not lu.get("envoi_possible"):
        return "le bouton « Envoyer la flotte » n'est pas actif (le jeu refuse cet envoi)"
    return ""


# --- Actions dans le jeu -----------------------------------------------------------------------------

_SCRIPT_ETAT = """
() => {
  const meta = document.querySelector('meta[name=ogame-planet-id]');
  return {
    cp: meta ? meta.content : null,
    planete: window.currentPlanet || null,
    flottes: window.fleetCount, maxFlottes: window.maxFleetCount,
    vacances: window.isOnVacation === true,
    navires: Object.fromEntries((window.shipsOnPlanet || []).map(s => [String(s.id), s.number])),
    ressources: {metal: window.metalOnPlanet, crystal: window.crystalOnPlanet, deuterium: window.deuteriumOnPlanet},
    capacites: Object.fromEntries(Object.entries(window.shipsData || {}).map(([i, v]) => [String(i), v && v.baseCargoCapacity])),
  };
}
"""


class Attente(Exception):
    """Il est trop tôt pour partir : `secondes` d'attente (rien n'est parti)."""

    def __init__(self, secondes: float, pas: int):
        super().__init__(f"départ dans {int(secondes)} s")
        self.secondes, self.pas = secondes, pas


class Abandon(Exception):
    """Cet envoi ne peut pas arriver au bon moment : rien n'est parti et il est inutile de réessayer pour ce vol."""


async def lire_etat(page) -> dict:
    return await construction._evaluer(page, _SCRIPT_ETAT)


async def preparer(page, plan: dict[str, int], coord: tuple[int, int, int], type_cible: int, choisir, arrivee=None, charger=None) -> dict:
    """Étapes 1 et 2 jusqu'au bouton « Envoyer » (non cliqué) : vaisseaux → destination → mission Transporter → vitesse → chargement.
    `charger` : {metal, crystal, deuterium} voulus (saisis dans les champs du jeu) ; sans lui, tout ce que les transporteurs peuvent porter.
    `choisir(durees)` donne le pas de vitesse (1 à 10) d'après les durées du jeu pour cette destination, ou lève Attente / Abandon.
    Lève bf.EnvoiRefuse si une vérification échoue. Renvoie le dernier état lu."""
    for ident, nombre in plan.items():
        selecteur = f"#shipsChosen li.technology[data-technology='{ident}'] input"
        if await page.locator(selecteur).count() != 1:
            raise bf.EnvoiRefuse(f"champ introuvable pour {bf.NOM_NAVIRE.get(ident, ident)}")
        await expeditions._taper(page, selecteur, str(nombre))
    lu = await construction._evaluer(page, bf._SCRIPT_ENVOI)
    if lu["navires"] != plan:
        raise bf.EnvoiRefuse(f"les vaisseaux saisis ne sont pas ceux voulus ({lu['navires']})")
    await page.locator("#continueToFleet2").click(timeout=8000)
    try:
        await page.locator("#fleet2").wait_for(state="visible", timeout=8000)
    except Exception:
        raise bf.EnvoiRefuse("la page de destination ne s'est pas ouverte")
    for champ, valeur in zip(("#galaxy", "#system", "#position"), coord):
        await expeditions._taper(page, champ, str(valeur))
    lu = await construction._evaluer(page, bf._SCRIPT_ENVOI)
    if not lu["cible"] or lu["cible"].get("type") != type_cible:
        await page.locator("#mbutton" if type_cible == bf.TYPE_LUNE else "#pbutton").click(timeout=8000)
    try:
        await page.wait_for_function(
            "(c) => { const t = window.fleetDispatcher && window.fleetDispatcher.targetPlanet;"
            " return !!t && t.galaxy === c[0] && t.system === c[1] && t.position === c[2] && t.type === c[3]; }",
            arg=[*coord, type_cible], timeout=10000,
        )
    except Exception:
        raise bf.EnvoiRefuse(f"la destination {coord[0]}:{coord[1]}:{coord[2]} ({'lune' if type_cible == bf.TYPE_LUNE else 'planète'}) n'a pas été prise en compte")
    try:
        await page.wait_for_function(
            "() => { const b = document.getElementById('button%d'); return !!b && /\\bon\\b/.test(b.className); }" % MISSION_TRANSPORT, timeout=10000)
    except Exception:
        raise bf.EnvoiRefuse("la mission Transporter n'est pas proposée par le jeu pour cette destination")
    await page.locator(f"#missionButton{MISSION_TRANSPORT}").click(timeout=8000)
    try:
        await page.wait_for_function("() => window.fleetDispatcher && window.fleetDispatcher.mission === %d" % MISSION_TRANSPORT, timeout=8000)
    except Exception:
        raise bf.EnvoiRefuse("la mission Transporter n'a pas été retenue")
    durees = await construction._evaluer(page, bf._SCRIPT_DUREES)
    pas = choisir(durees if isinstance(durees, dict) else {})
    selecteur_pas = page.locator(f"#speedPercentage .step[data-step='{pas}']")
    if await selecteur_pas.count() != 1:
        raise bf.EnvoiRefuse("le réglage de vitesse est introuvable")
    await selecteur_pas.click(timeout=8000)
    try:
        await page.wait_for_function("(v) => window.fleetDispatcher && window.fleetDispatcher.speedPercent === v", arg=pas, timeout=8000)
    except Exception:
        raise bf.EnvoiRefuse(f"la vitesse {pas * 10} % n'a pas été retenue")
    for cle, _, nom in bf.RESSOURCES:
        if charger is not None:  # dépense : des quantités précises, saisies dans les champs #metal, #crystal, #deuterium (vérifiées ensuite)
            if charger.get(cle):
                champ = f"#{cle}"
                if await page.locator(champ).count() != 1:
                    raise bf.EnvoiRefuse(f"champ de chargement introuvable ({cle})")
                await expeditions._taper(page, champ, str(charger[cle]))
                await page.wait_for_timeout(300)
            continue
        bouton = page.locator(f"#selectMax{nom}")  # tout ce que les transporteurs peuvent porter
        if await bouton.count() == 1:
            await bouton.click(timeout=8000)
            await page.wait_for_timeout(300)
    lu = await construction._evaluer(page, bf._SCRIPT_ENVOI)
    motif = conforme(lu, plan, coord, type_cible, pas, arrivee, charger)
    if motif:
        raise bf.EnvoiRefuse(motif)
    return lu


async def envoyer(page, plan, coord, type_cible, choisir, arrivee=None, charger=None) -> dict:
    """Prépare puis envoie UNE flotte de transporteurs. Renvoie {chargement, vitesse, duree (s)}."""
    lu = await preparer(page, plan, coord, type_cible, choisir, arrivee, charger)
    await humain.pause()
    await page.locator("#sendFleet").click(timeout=8000)
    await page.wait_for_timeout(4000)
    try:
        await page.wait_for_load_state("load", timeout=20000)
    except Exception:
        pass
    return {"chargement": lu.get("chargement") or {}, "vitesse": lu.get("vitesse"), "duree": lu.get("duree")}


async def _envoi_controle(page, hote: str, source: dict, avant: dict, plan: dict, coord, type_cible: int, choisir, arrivee=None, charger=None,
                          suspendre_fn=None):
    """Envoie, puis relit la planète d'origine : les transporteurs doivent être partis (ou le nombre de flottes avoir augmenté).
    Renvoie l'envoi (dict), ou lève Attente / Abandon / bf.EnvoiRefuse (rien n'est parti) ; renvoie None si l'état est incertain
    (le regroupement, ou la fonction qui appelle avec `suspendre_fn`, est suspendu)."""
    suspendre_envoi = suspendre_fn or suspendre
    try:
        if charger is None:
            envoi = await envoyer(page, plan, coord, type_cible, choisir, arrivee)
        else:
            envoi = await envoyer(page, plan, coord, type_cible, choisir, arrivee, charger)
    except (Attente, Abandon, bf.EnvoiRefuse, construction.SessionPerdue):
        raise
    except Exception as erreur:  # le clic a peut-être eu lieu : on ne réessaie pas sans avoir relu les compteurs
        detail = (str(erreur).splitlines() or [""])[0][:100]
        suspendre_envoi(f"erreur pendant l'envoi depuis {source['nom']} ({type(erreur).__name__} : {detail}).")
        return None
    await humain.pause(1.0, 2.5)
    await page.goto(bf.adresse_flotte(hote, source["cp"]), wait_until="load", timeout=45000)
    construction.verifier_jeu(page, hote)
    apres = await lire_etat(page)
    # Dépense : une partie seulement des vaisseaux part ; ils sont « partis » quand il en reste moins qu'avant l'envoi.
    reference = plan if charger is None else {i: avant["navires"].get(i, n) if isinstance(avant.get("navires"), dict) else n for i, n in plan.items()}
    if not bf.envoi_constate(avant, apres, reference):
        encore = "les transporteurs sont encore sur la planète" if charger is None else "les vaisseaux de la banque sont encore sur la lune"
        suspendre_envoi(f"après l'envoi depuis {source['nom']}, {encore} et le nombre de flottes n'a pas augmenté : "
                  "à vérifier dans le jeu (page Mouvements de flotte).")
        return None
    return envoi


def _heure(instant: float) -> str:
    return time.strftime("%H:%M:%S", time.localtime(instant))


# --- Phase 1 : les autres planètes envoient leurs ressources vers la planète d'arrivée de la banque --------


async def _traiter_planete(page, hote: str, r: dict, dest: dict, source: dict, suivi: dict, etat: dict) -> int:
    """Un regard sur `source` pour le vol en cours. Met à jour `etat` (état et prochain regard). Renvoie 1 si des transporteurs sont partis."""
    reg, nom, maintenant = r["regroupement"], source["nom"], time.time()
    cle = f"reg-{dest['cp']}-{source['cp']}"
    if suivi["arrivee"] - maintenant <= 0:
        etat["etat"] = "abandon"
        return 0
    await page.goto(bf.adresse_flotte(hote, source["cp"]), wait_until="load", timeout=45000)
    construction.verifier_jeu(page, hote)
    lu = await lire_etat(page)
    motif = verifier_page(lu, source["cp"], planete=True)
    if motif:
        etat.update(etat="a_traiter", reveil=maintenant + 600)
        bf._noter_si_change(cle, f"Regroupement : {nom} laissée de côté pour l'instant — {motif} (nouvel essai dans 10 minutes).")
        return 0
    total = total_ressources(lu)
    if total is None:
        etat.update(etat="a_traiter", reveil=maintenant + 600)
        bf._noter_si_change(cle, f"Regroupement : {nom} : les ressources de la planète n'ont pas pu être lues (nouvel essai dans 10 minutes).")
        return 0
    if total < reg["seuil"] * MILLION:
        etat.update(etat="sous_seuil", reveil=maintenant + 3600)
        bf._noter_si_change(cle, f"Regroupement : {nom} a {bf._nombre(total)} ressources, moins que le seuil ({reg['seuil']} millions) : rien à envoyer pour l'instant.")
        return 0
    plan = transporteurs(lu)
    if not plan:
        etat["etat"] = "abandon"
        bf._noter_si_change(cle, f"Regroupement : {nom} a {bf._nombre(total)} ressources mais aucun petit ni grand transporteur : rien n'est envoyé pour ce vol.")
        return 0
    ecart = reg["ecart"] * 60
    coord = bf.coordonnees(dest["coord"])
    type_cible = lu["planete"]["type"]  # le type « planète » du jeu, tel que la planète de départ le porte (jamais celui d'une lune)

    def choisir(durees):
        verdict, pas, attente, raison = decider_depart(durees, suivi["arrivee"] - time.time(), ecart)
        if verdict == "attendre":
            raise Attente(attente, pas)
        if verdict == "abandon":
            raise Abandon(raison)
        return pas

    try:
        envoi = await _envoi_controle(page, hote, source, lu, plan, coord, type_cible, choisir, (suivi["arrivee"], ecart))
    except Attente as a:
        etat.update(etat="attente", reveil=time.time() + max(a.secondes - MARGE_DEPART / 2, 5))
        bf._noter_si_change(cle, f"Regroupement : {nom} → {dest['nom']} : départ prévu vers {_heure(time.time() + a.secondes)} "
                                 f"(à {a.pas * 10} % de vitesse) pour arriver au plus près de la banque ({_heure(suivi['arrivee'])}).")
        return 0
    except Abandon as raison:
        etat["etat"] = "abandon"
        bf._noter_si_change(cle, f"Regroupement : {nom} → {dest['nom']} : rien n'est envoyé pour ce vol — {raison}.")
        return 0
    except bf.EnvoiRefuse as refus:
        etat.update(etat="a_traiter", reveil=time.time() + 600)
        bf._noter_si_change(cle, f"Regroupement : {nom} : rien n'est envoyé — {refus} (nouvel essai dans 10 minutes).")
        return 0
    if envoi is None:
        return 0
    duree = envoi.get("duree") or 0
    arrivee = time.time() + duree
    etat.update(etat="envoye", reveil=float("inf"))
    _attendu[dest["cp"]] = max(_attendu.get(dest["cp"], 0), arrivee)
    bf._derniere_decision.pop(cle, None)
    bf.noter(f"Regroupement : {nom} → {dest['nom']} {dest['coord']} : {bf.resume_flotte(plan)} à {envoi['vitesse'] * 10} % de vitesse, "
             f"chargement : {bf.resume_chargement(envoi['chargement'])} ; arrivée prévue {_heure(arrivee)} (banque : {_heure(suivi['arrivee'])}, "
             f"écart {bf.texte_duree(abs(arrivee - suivi['arrivee']))}).")
    return 1


# --- Phase 2 : la banque est à quai, les transporteurs de la planète montent les ressources sur la lune ------


def _entree_quai(cp: str) -> dict:
    return _quai.setdefault(cp, {"depuis": time.time(), "libre": False, "arrivee_max": 0.0, "retour": 0.0, "reveil": 0.0, "envois": 0})


def retient(cp: str, r: dict) -> str:
    """Appelée par le passage de la banque quand elle est à quai sur la lune `cp` : motif de l'attente (texte stable), ou « » si elle peut repartir.

    Premier appel = la banque vient d'arriver : le regroupement de la lune est enregistré. La banque n'est jamais retenue si le
    regroupement est éteint ou suspendu, si la planète de la lune est inconnue, ou une fois le temps maximum à quai atteint."""
    for lune in [c for c in _quai if c not in bf._a_quai]:
        del _quai[lune]  # la banque est repartie de cette lune
    reg = r["regroupement"]
    if not reg["actif"] or suspension["raison"] or planete_de_lune(cp) is None:
        return ""
    entree = _entree_quai(cp)
    if entree["libre"]:
        return ""
    if time.time() - entree["depuis"] >= reg["quai_max"] * 60:
        entree["libre"] = True
        bf.noter(f"Regroupement : temps maximum à quai atteint ({reg['quai_max']} min) : la banque repart avec ce qui est sur la lune.")
        return ""
    return f"regroupement des ressources en cours (temps maximum à quai : {reg['quai_max']} min)"


async def _traiter_quai(page, hote: str, r: dict, lune: dict, entree: dict) -> tuple[int, bool]:
    """Un regard sur la planète de la lune où la banque est à quai. Renvoie (transporteurs envoyés, la banque peut repartir)."""
    reg, maintenant = r["regroupement"], time.time()
    dest = planete_de_lune(lune["cp"])
    cle = f"reg-quai-{lune['cp']}"

    def libre(raison: str) -> tuple[int, bool]:
        entree["libre"] = True
        bf.noter(f"Regroupement : {lune['nom']} : la banque peut repartir — {raison}.")
        return 0, True

    def attendre(raison: str) -> tuple[int, bool]:
        entree["reveil"] = time.time() + random.uniform(*TICK_QUAI)
        bf._noter_si_change(cle, f"Regroupement : {lune['nom']} : la banque attend à quai — {raison}.")
        return 0, False

    if dest is None:
        return libre("la planète de cette lune est inconnue")
    if maintenant - entree["depuis"] >= reg["quai_max"] * 60:
        return libre(f"temps maximum à quai atteint ({reg['quai_max']} min)")
    from . import depense  # import tardif : ce module dépend de celui-ci
    if depense.occupe(lune["cp"]):  # GRAZI-94 : des ressources viennent d'être envoyées sur la planète pour une construction : ne pas les remonter
        return attendre("la dépense de ressources pour une construction est en cours sur cette planète")
    if maintenant < _attendu.get(dest["cp"], 0) + MARGE_ARRIVEE:
        return attendre(f"des ressources arrivent encore sur {dest['nom']} (vers {_heure(_attendu[dest['cp']])})")
    await page.goto(bf.adresse_flotte(hote, dest["cp"]), wait_until="load", timeout=45000)
    construction.verifier_jeu(page, hote)
    lu = await lire_etat(page)
    total = total_ressources(lu)
    if isinstance(lu, dict) and (str(lu.get("cp")) != dest["cp"] or not isinstance(lu.get("planete"), dict) or lu["planete"].get("type") == bf.TYPE_LUNE):
        total = None
    if total is None:
        return libre(f"les ressources de {dest['nom']} n'ont pas pu être lues : on ne retient pas la banque")
    if total < reg["reste"] * MILLION:
        if maintenant < entree["arrivee_max"] + MARGE_ARRIVEE:
            return attendre(f"le dernier envoi n'est pas encore arrivé sur la lune (vers {_heure(entree['arrivee_max'])})")
        return libre(f"il reste {bf._nombre(total)} ressources sur {dest['nom']}, moins que {reg['reste']} millions")
    plan = transporteurs(lu)
    if not plan:
        if maintenant < entree["retour"] + MARGE_ARRIVEE:
            return attendre(f"les transporteurs de {dest['nom']} sont en route (retour vers {_heure(entree['retour'])})")
        return libre(f"{bf._nombre(total)} ressources restent sur {dest['nom']} mais il n'y a plus aucun transporteur sur la planète")
    motif = verifier_page(lu, dest["cp"], planete=True)
    if motif:
        return attendre(f"envoi impossible pour l'instant ({motif})")
    coord = bf.coordonnees(lune["coord"])
    try:
        envoi = await _envoi_controle(page, hote, dest, lu, plan, coord, bf.TYPE_LUNE, lambda durees: PAS_RAPIDE)
    except (Attente, Abandon, bf.EnvoiRefuse) as refus:
        return attendre(f"envoi refusé ({refus})")
    if envoi is None:
        return 0, False
    duree = envoi.get("duree") or 0
    entree["arrivee_max"] = max(entree["arrivee_max"], time.time() + duree)
    entree["retour"] = max(entree["retour"], time.time() + 2 * duree)
    entree["envois"] += 1
    entree["reveil"] = time.time() + random.uniform(*TICK_QUAI)
    bf._derniere_decision.pop(cle, None)
    bf.noter(f"Regroupement : {dest['nom']} → {lune['nom']} {lune['coord']} (banque à quai) : {bf.resume_flotte(plan)}, chargement : "
             f"{bf.resume_chargement(envoi['chargement'])} ; arrivée prévue {_heure(entree['arrivee_max'])} (envoi n° {entree['envois']}).")
    return 1, False


# --- Passage -------------------------------------------------------------------------------------------


def _lunes(r: dict) -> list[dict]:
    return [m for cp in r["lunes"] for m in bf._lunes_connues() if m["cp"] == cp]


def taches(r: dict, maintenant: float | None = None) -> list[tuple]:
    """Ce qui est à regarder maintenant : ("planete", lune, destination, planète, état de suivi, état de la planète) pour la phase 1,
    ("quai", lune, entrée) pour la phase 2. Vide si le regroupement est éteint ou suspendu."""
    maintenant = time.time() if maintenant is None else maintenant
    if not r["regroupement"]["actif"] or suspension["raison"] or not bf.a_lancer():
        return []
    a_faire = []
    lunes = _lunes(r)
    for lune in lunes:
        cp = lune["cp"]
        vol = bf.vols_en_cours().get(cp)
        dest = planete_de_lune(cp)
        if vol and dest and vol["arrivee"] > maintenant:
            suivi = _suivi.get(cp)
            if suivi is None or suivi["arrivee"] != vol["arrivee"]:
                suivi = _suivi[cp] = {"arrivee": vol["arrivee"], "planetes": {}}
            for source in autres_planetes(dest["cp"]):
                etat = suivi["planetes"].setdefault(source["cp"], {"etat": "a_traiter", "reveil": 0.0})
                if etat["etat"] in ("a_traiter", "attente", "sous_seuil") and etat["reveil"] <= maintenant:
                    a_faire.append(("planete", lune, dest, source, suivi, etat))
        entree = _quai.get(cp)
        if cp in bf._a_quai and entree and not entree["libre"] and entree["reveil"] <= maintenant:
            a_faire.append(("quai", lune, entree))
    return a_faire


def arrivees_a_verifier(r: dict, maintenant: float | None = None) -> list[str]:
    """Lunes où la banque devrait être arrivée (d'après son heure prévue) mais où Bogam ne l'a pas encore vue à quai : il faut la chercher
    sans attendre le prochain passage de la banque, pour pouvoir la retenir à quai (regroupement ou dépense, GRAZI-94)."""
    from . import depense  # import tardif : ce module dépend de celui-ci
    maintenant = time.time() if maintenant is None else maintenant
    if not ((r["regroupement"]["actif"] and not suspension["raison"]) or (r["depense"]["actif"] and not depense.suspension["raison"])):
        return []
    cherchees = []
    for cp, vol in bf.vols_en_cours().items():
        if (cp in r["lunes"] and cp not in bf._a_quai and vol["arrivee"] + ARRIVEE_A_VERIFIER[0] <= maintenant <= vol["arrivee"] + ARRIVEE_A_VERIFIER[1]
                and _verifie.get(cp, 0) + 60 <= maintenant):
            cherchees.append(cp)
    return cherchees


def a_faire() -> bool:
    r = bf.reglage()
    return bool(taches(r)) or bool(arrivees_a_verifier(r))


def noter_verification(cps: list[str]) -> None:
    for cp in cps:
        _verifie[cp] = time.time()


async def passage(contexte, hote: str) -> tuple[int, bool]:
    """Un passage du regroupement. Renvoie (nombre d'envois de transporteurs, une banque peut repartir maintenant).
    Le verrou de la banque n'est pris que pour UNE tâche à la fois : un départ d'urgence n'attend jamais longtemps."""
    r = bf.reglage()
    liste = taches(r)
    if not liste:
        return 0, False
    envois, liberee = 0, False
    page = await contexte.new_page()
    try:
        await page.goto(bf.adresse_flotte(hote), wait_until="load", timeout=45000)  # échauffement : première page SANS planète choisie
        construction.verifier_jeu(page, hote)
        for tache in liste:
            if suspension["raison"]:
                break
            await humain.pause(1.0, 2.5)
            async with bf.verrou:
                if tache[0] == "planete":
                    _, _, dest, source, suivi, etat = tache
                    if suivi["arrivee"] != _suivi.get(tache[1]["cp"], {}).get("arrivee"):
                        continue  # la banque est repartie entre-temps : ce vol n'est plus le bon
                    envois += await _traiter_planete(page, hote, r, dest, source, suivi, etat)
                else:
                    _, lune, entree = tache
                    if lune["cp"] not in bf._a_quai:
                        continue
                    faits, libre = await _traiter_quai(page, hote, r, lune, entree)
                    envois += faits
                    liberee = liberee or libre
    finally:
        await page.close()
    return envois, liberee
