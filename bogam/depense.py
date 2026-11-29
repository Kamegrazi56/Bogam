"""Dépense des ressources de la banque pour les constructions (GRAZI-94).

Ce que le joueur a demandé (GRAZI-90) : « si la planète liée à la lune d'arrivée de la banque a une construction à lancer, il faut que le
bot envoie les ressources nécessaires avec X marge en plus, paramétrable sur la planète, pour lancer la construction. La banque attend que
les vaisseaux envoyés sur la planète soient revenus avant de repartir en ghost. » Précisions : ce sont les vaisseaux DE LA BANQUE qui
transportent les ressources de la lune vers la planète, puis reviennent ; l'attaque reste prioritaire (le départ d'urgence de la banque ne
passe jamais par ce module).

Déroulement, une fois la banque à quai sur une lune (le passage de la banque l'enregistre et la RETIENT : voir `retient`) :
1. « regarder » : pour la planète de la lune, si la fonctionnalité Constructions est allumée et a des objectifs pour elle, on lit ses pages de
   bâtiments ; pour chaque file libre, `construction.a_financer` désigne le bâtiment que Constructions voudrait lancer mais que le jeu refuse.
   On lit son coût dans le jeu, on le compare aux ressources de la planète, on ajoute la marge (pour cent de ce qui manque, réglable par
   planète) et on envoie ce montant de la lune vers la planète avec des vaisseaux de la banque (mission Transporter, vitesse maximale).
   Si la lune n'a pas assez de ressources, ou pas assez de capacité de transport, RIEN n'est envoyé (un envoi partiel ne lancerait pas la
   construction et exposerait les ressources pour rien) : le journal le dit et la banque repart.
2. « envoye » : à l'arrivée des ressources, Bogam lance tout de suite un passage de Constructions pour cette planète (si Constructions est
   allumée et dans son planning), au lieu d'attendre son prochain tour.
3. « retour » : la banque attend que les vaisseaux envoyés soient revenus sur la lune (heure de retour estimée, puis relecture de la lune),
   ou l'attente maximale réglée depuis son arrivée à quai ; elle repart alors comme d'habitude.
Pendant tout ce temps le regroupement (GRAZI-93) ne remonte pas les ressources de la planète (`occupe`).

OBSERVÉ sur le vrai jeu (29/11/2026, lecture seule, rien envoyé ni construit) : la liste des bâtiments ne donne pas le coût ; le coût est dans
`component=technologydetails&action=getDetails&ajax=1&technology=<id>` (JSON, `content.technologydetails` = HTML) : un bloc `div.costs` avec
« Nécessaire pour le niveau N : » puis des `li.resource.<metal|crystal|deuterium|…>` dont `data-value` est le coût exact, avec la classe
`insufficient` quand la planète active n'en a pas assez ; `window.shipsData[id].baseCargoCapacity` donne la capacité d'un vaisseau (page Flotte),
`fleetDispatcher.getCargoCapacity()`, `getFreeCargoSpace()` existent ; le type « planète » de `targetPlanet` vaut 1.
PAS OBSERVÉ : la saisie de quantités précises dans les champs `#metal`, `#crystal`, `#deuterium` (désactivés tant qu'aucune mission n'est
possible, et le relais ne permet pas de choisir une mission pour essayer), l'envoi lui-même, l'aspect d'une file occupée. Le chargement lu
dans le jeu doit donc être EXACTEMENT celui voulu avant « Envoyer », sinon l'envoi est refusé (rien ne part).
"""
import json
import math
import random
import re
import time

from . import banque_flotte as bf
from . import construction, humain, planning
from . import regroupement as rg

TYPE_PLANETE = 1  # OBSERVÉ : `type` d'une planète dans la page Flotte (3 pour une lune)
TICK = (25, 45)  # secondes entre deux regards tant que la banque attend (tirées au hasard)
MARGE_TEMPS = 15  # secondes d'attente après une heure d'arrivée prévue avant de relire
SECURITE_CAPACITE = 1.01  # on prévoit 1 % de capacité en plus que le montant à transporter
RESSOURCES_TRANSPORTABLES = ("metal", "crystal", "deuterium")
IGNOREES = ("energy",)

suspension = {"raison": ""}
_quai: dict[str, dict] = {}  # lune où la banque est à quai -> {depuis, etat, reveil, arrivee, retour, avant, planete}
ETATS_OCCUPES = ("regarder", "envoye", "retour")


def suspendre(raison: str) -> None:
    suspension["raison"] = raison
    bf.noter(f"Dépense SUSPENDUE : {raison} Aucun vaisseau ne sera plus envoyé pour la dépense tant que les réglages ne sont pas enregistrés de nouveau "
             "(la banque, elle, continue).")


def lever_suspension() -> None:
    suspension["raison"] = ""


# --- Décisions (sans navigateur : faciles à tester) --------------------------------------------------


def lire_couts(texte: str | None, niveau_suivant: int | None) -> tuple[dict | None, str]:
    """Coût d'un bâtiment d'après la réponse de `technologydetails` : ({metal, crystal, deuterium, insuffisant: [...]}, «  ») ou (None, motif).

    Le niveau annoncé par le jeu (« Nécessaire pour le niveau N ») doit être `niveau_suivant`. Un coût dans une autre ressource que
    métal, cristal, deutérium (énergie exceptée) ne peut pas être transporté : refusé."""
    try:
        html = json.loads(texte or "")["content"]["technologydetails"]
    except (ValueError, KeyError, TypeError):
        return None, "la réponse du jeu pour le coût n'a pas pu être lue"
    bloc = re.search(r'<div class="costs">(.*?)</div>', html if isinstance(html, str) else "", re.S)
    if not bloc:
        return None, "le coût du bâtiment n'est pas affiché par le jeu"
    niveau = re.search(r"<p>[^<]*?(\d+)[^<]*</p>", bloc.group(1))
    if not niveau or niveau_suivant is None or int(niveau.group(1)) != niveau_suivant:
        return None, f"le niveau annoncé par le jeu ({niveau.group(1) if niveau else '?'}) n'est pas le niveau {niveau_suivant} attendu"
    couts = {cle: 0 for cle in RESSOURCES_TRANSPORTABLES}
    insuffisant = []
    for classes, valeur in re.findall(r'<li\s+class="([^"]*)"\s+data-value="(\d+)"', bloc.group(1)):
        jetons = classes.split()
        nom = next((j for j in jetons[jetons.index("resource") + 1:] if j not in ("icon", "insufficient", "tooltip")), "") if "resource" in jetons else ""
        if nom in IGNOREES:
            continue
        if nom not in couts:
            if int(valeur) > 0:
                return None, f"le bâtiment coûte aussi « {nom or '?'} », qui ne se transporte pas"
            continue
        couts[nom] = int(valeur)
        if "insufficient" in jetons:
            insuffisant.append(nom)
    if not any(couts.values()):
        return None, "aucun coût lisible pour ce bâtiment"
    return {**couts, "insuffisant": insuffisant}, ""


def calculer_besoin(couts: list[dict], ressources: dict, marge: int) -> dict[str, int]:
    """Ce qu'il faut envoyer à la planète : pour chaque ressource, (somme des coûts − ce que la planète a) + `marge` pour cent de ce manque.
    Une ressource qui ne manque pas n'est pas envoyée. `couts` : un coût par construction à financer."""
    besoin = {}
    for cle in RESSOURCES_TRANSPORTABLES:
        manque = sum(c.get(cle, 0) for c in couts) - int(ressources.get(cle) or 0)
        if manque > 0:
            besoin[cle] = manque + math.ceil(manque * marge / 100)
    return besoin


def choisir_vaisseaux(lu: dict | None, cp: str, types: list[str], total: int) -> tuple[dict[str, int], str]:
    """Vaisseaux de la banque (types cochés, présents sur la lune `cp`) à envoyer pour porter `total` ressources : ({id: nombre}, «  ») ou ({}, motif).

    On prend d'abord les types qui portent le plus par vaisseau (le moins de vaisseaux possible), avec 1 % de capacité en plus."""
    presents = bf.presents(lu, cp, types)
    capacites = lu.get("capacites") if isinstance(lu, dict) and isinstance(lu.get("capacites"), dict) else {}
    utiles = []
    for ident, nombre in presents.items():
        cap = capacites.get(ident)
        if isinstance(cap, (int, float)) and not isinstance(cap, bool) and cap > 0:
            utiles.append((cap, ident, nombre))
    if not utiles:
        return {}, "aucun vaisseau de la banque présent sur la lune n'a de capacité de transport lisible"
    plan, reste = {}, total * SECURITE_CAPACITE
    for cap, ident, nombre in sorted(utiles, reverse=True):
        if reste <= 0:
            break
        pris = min(nombre, math.ceil(reste / cap))
        plan[ident] = pris
        reste -= pris * cap
    if reste > 0:
        return {}, f"les vaisseaux de la banque présents ne portent pas {bf._nombre(total)} ressources"
    return plan, ""


def lune_suffit(lu: dict | None, besoin: dict[str, int]) -> str:
    """Motif si la lune n'a pas toutes les ressources à envoyer, ou « »."""
    ressources = lu.get("ressources") if isinstance(lu, dict) and isinstance(lu.get("ressources"), dict) else {}
    for cle, libelle, _ in bf.RESSOURCES:
        voulu = besoin.get(cle, 0)
        a = ressources.get(cle)
        if voulu and (not isinstance(a, (int, float)) or isinstance(a, bool) or a < voulu):
            return f"la lune n'a pas assez de {libelle} ({bf._nombre(int(a)) if isinstance(a, (int, float)) and not isinstance(a, bool) else '?'} pour {bf._nombre(voulu)})"
    return ""


# --- Suivi à quai -----------------------------------------------------------------------------------------


def _entree(cp: str) -> dict:
    return _quai.setdefault(cp, {"depuis": time.time(), "etat": "regarder", "reveil": 0.0, "arrivee": 0.0, "retour": 0.0, "avant": {}, "planete": None})


def actif(r: dict) -> bool:
    return r["depense"]["actif"] and not suspension["raison"]


def retient(cp: str, r: dict) -> str:
    """Appelée par le passage de la banque quand elle est à quai sur la lune `cp` : motif de l'attente (texte stable), ou « » si elle peut repartir.

    Premier appel = la banque vient d'arriver. Jamais retenue si la dépense est éteinte ou suspendue, si la planète de la lune est inconnue, si
    Constructions n'a aucun objectif pour cette planète, ou une fois l'attente maximale atteinte."""
    for lune in [c for c in _quai if c not in bf._a_quai]:
        del _quai[lune]  # la banque est repartie de cette lune
    planete = rg.planete_de_lune(cp)
    if not actif(r) or planete is None or planete["cp"] not in construction.planetes_a_gerer():
        return ""
    entree = _entree(cp)
    if entree["etat"] == "fini":
        return ""
    attente = r["depense"]["attente_max"]
    if time.time() - entree["depuis"] >= attente * 60:
        entree["etat"] = "fini"
        bf.noter(f"Dépense : attente maximale atteinte ({attente} min) : la banque repart.")
        return ""
    return f"dépense de ressources pour une construction en cours (attente maximale : {attente} min)"


def occupe(cp: str) -> bool:
    """La dépense est-elle en cours pour la lune `cp` ? (le regroupement ne remonte alors pas les ressources de la planète)"""
    entree = _quai.get(cp)
    return bool(entree) and entree["etat"] in ETATS_OCCUPES and cp in bf._a_quai and not suspension["raison"]


def taches(r: dict, maintenant: float | None = None) -> list[tuple[dict, dict]]:
    """Lunes où la dépense a quelque chose à regarder maintenant : [(lune, entrée)]. Vide si éteinte ou suspendue."""
    maintenant = time.time() if maintenant is None else maintenant
    if not actif(r) or not bf.a_lancer():
        return []
    lunes = {m["cp"]: m for m in bf._lunes_connues()}
    return [(lunes[cp], e) for cp, e in _quai.items() if cp in bf._a_quai and cp in r["lunes"] and cp in lunes and e["etat"] in ETATS_OCCUPES and e["reveil"] <= maintenant]


def a_faire() -> bool:
    return bool(taches(bf.reglage()))


# --- Actions dans le jeu ----------------------------------------------------------------------------------

_SCRIPT_COUT = """
async (id) => {
  const r = await fetch('/game/index.php?page=ingame&component=technologydetails&action=getDetails&ajax=1&technology=' + encodeURIComponent(id),
                        {headers: {'X-Requested-With': 'XMLHttpRequest'}, credentials: 'same-origin'});
  return r.ok ? await r.text() : null;
}
"""


async def _cibles(page, hote: str, planete: dict, objectifs: dict) -> tuple[list[dict], list[str]]:
    """Constructions à financer sur la planète : ([{page, nom, niveau, couts}], raisons de ce qui n'est pas à financer). Lecture seule."""
    cat = next((p for p in construction.catalogue()["planetes"] if str(p.get("cp")) == planete["cp"]), None)
    if cat is None:
        return [], ["la planète n'est pas dans le catalogue de Constructions"]
    ordre = [b["id"] for b in cat.get("batiments", [])]
    pages = [nom for nom, _, _ in construction.PAGES if any(b["page"] == nom and objectifs.get(b["id"]) for b in cat.get("batiments", []))]
    cibles, raisons, files_prises = [], [], set()
    for nom_page in pages:
        file = construction.FILE_DE_PAGE[nom_page]
        if file in files_prises:
            continue  # une seule construction à financer par file
        await humain.pause(1.0, 2.5)
        await page.goto(construction.adresse_page(hote, nom_page, planete["cp"]), wait_until="load", timeout=45000)
        construction.verifier_jeu(page, hote)
        lu = await construction.lire_page(page)
        batiment, raison = construction.a_financer(lu["batiments"], objectifs, ordre, lu["files"], file)
        if batiment is None:
            raisons.append(f"{construction.TITRE_PAGE[nom_page]} : {raison}")
            continue
        texte = await construction._evaluer(page, _SCRIPT_COUT, batiment["id"])
        couts, motif = lire_couts(texte, batiment["niveau"] + 1)
        if couts is None:
            raisons.append(f"{batiment['nom']} : {motif}")
            continue
        files_prises.add(file)
        cibles.append({"page": nom_page, "nom": batiment["nom"], "niveau": batiment["niveau"], "couts": couts})
    return cibles, raisons


async def _regarder(page, hote: str, r: dict, lune: dict, entree: dict, planete: dict, cle: str):
    """Étape 1 : que manque-t-il pour la construction de la planète, et envoi des vaisseaux de la banque. Renvoie (envois, la banque peut repartir)."""
    dep = r["depense"]

    def libre(raison: str):
        entree["etat"] = "fini"
        bf.noter(f"Dépense : {lune['nom']} : la banque peut repartir — {raison}.")
        return 0, True

    def attendre(raison: str):
        entree["reveil"] = time.time() + random.uniform(*TICK)
        bf._noter_si_change(cle, f"Dépense : {lune['nom']} : la banque attend à quai — {raison}.")
        return 0, False

    objectifs = construction.planetes_a_gerer().get(planete["cp"])
    if not objectifs:
        return libre("la fonctionnalité Constructions est éteinte ou n'a aucun objectif pour cette planète")
    cibles, raisons = await _cibles(page, hote, planete, objectifs)
    if not cibles:
        return libre("aucune construction ne manque de ressources (" + " ; ".join(raisons) + ")" if raisons else "aucune construction à financer")
    await humain.pause(1.0, 2.5)
    await page.goto(bf.adresse_flotte(hote, planete["cp"]), wait_until="load", timeout=45000)
    construction.verifier_jeu(page, hote)
    lu_planete = await rg.lire_etat(page)
    ressources = lu_planete.get("ressources") if isinstance(lu_planete, dict) else None
    genre = lu_planete.get("planete") if isinstance(lu_planete, dict) else None
    if (rg.total_ressources(lu_planete) is None or str(lu_planete.get("cp")) != planete["cp"] or not isinstance(genre, dict)
            or genre.get("type") in (None, bf.TYPE_LUNE)):
        return attendre(f"les ressources de {planete['nom']} n'ont pas pu être lues")
    besoin = calculer_besoin([c["couts"] for c in cibles], ressources, bf.marge_de(dep, planete["cp"]))
    noms = ", ".join(f"{c['nom']} (niveau {c['niveau'] + 1})" for c in cibles)
    if not besoin:
        return libre(f"{planete['nom']} a déjà assez de ressources pour {noms} : Constructions le lancera seule")
    await humain.pause(1.0, 2.5)
    await page.goto(bf.adresse_flotte(hote, lune["cp"]), wait_until="load", timeout=45000)
    construction.verifier_jeu(page, hote)
    lu = await rg.lire_etat(page)
    motif = rg.verifier_page(lu, lune["cp"], planete=False)
    if motif:
        return attendre(f"envoi impossible pour l'instant ({motif})")
    motif = lune_suffit(lu, besoin)
    if motif:
        return libre(f"pour {noms} il faut envoyer {bf.resume_chargement(besoin)} mais {motif} : rien n'est envoyé")
    plan, motif = choisir_vaisseaux(lu, lune["cp"], r["vaisseaux"], sum(besoin.values()))
    if not plan:
        return libre(f"pour {noms} il faut envoyer {bf.resume_chargement(besoin)} mais {motif} : rien n'est envoyé")
    coord = bf.coordonnees(planete["coord"])
    if coord is None:
        return libre(f"les coordonnées de {planete['nom']} sont illisibles")
    charger = {cle_r: besoin.get(cle_r, 0) for cle_r, _, _ in bf.RESSOURCES}
    try:
        envoi = await rg._envoi_controle(page, hote, lune, lu, plan, coord, TYPE_PLANETE, lambda durees: rg.PAS_RAPIDE, None, charger, suspendre)
    except (rg.Attente, rg.Abandon, bf.EnvoiRefuse) as refus:
        return attendre(f"envoi refusé ({refus})")
    if envoi is None:
        return 0, False  # état incertain : la dépense est suspendue (la banque n'est plus retenue)
    duree = envoi.get("duree") or 0
    maintenant = time.time()
    entree.update(etat="envoye", arrivee=maintenant + duree, retour=maintenant + 2 * duree, reveil=maintenant + duree + MARGE_TEMPS,
                  avant={i: lu["navires"].get(i, 0) for i in plan}, planete=planete)
    bf._derniere_decision.pop(cle, None)
    bf.noter(f"Dépense : {lune['nom']} → {planete['nom']} {planete['coord']} pour {noms} : {bf.resume_flotte(plan)}, chargement : "
             f"{bf.resume_chargement(envoi['chargement'])} (marge {bf.marge_de(dep, planete['cp'])} %) ; arrivée prévue {rg._heure(entree['arrivee'])}, "
             f"retour vers {rg._heure(entree['retour'])} : la banque attend le retour des vaisseaux.")
    return 1, False


async def _retour(page, hote: str, lune: dict, entree: dict, cle: str):
    """Étape 3 : la banque attend le retour des vaisseaux envoyés. Renvoie (0, la banque peut repartir)."""
    maintenant = time.time()

    def attendre(raison: str):
        entree["reveil"] = time.time() + random.uniform(*TICK)
        bf._noter_si_change(cle, f"Dépense : {lune['nom']} : la banque attend à quai — {raison}.")
        return 0, False

    if maintenant < entree["retour"] + MARGE_TEMPS:
        return attendre(f"les vaisseaux envoyés reviennent vers {rg._heure(entree['retour'])}")
    await page.goto(bf.adresse_flotte(hote, lune["cp"]), wait_until="load", timeout=45000)
    construction.verifier_jeu(page, hote)
    lu = await rg.lire_etat(page)
    navires = lu.get("navires") if isinstance(lu, dict) and isinstance(lu.get("navires"), dict) else None
    if (navires is None or str(lu.get("cp")) != lune["cp"]
            or any(not isinstance(navires.get(i), int) or navires[i] < n for i, n in entree["avant"].items())):
        return attendre("les vaisseaux envoyés ne sont pas encore tous revenus sur la lune")
    entree["etat"] = "fini"
    bf.noter(f"Dépense : {lune['nom']} : les vaisseaux sont revenus, la banque peut repartir.")
    return 0, True


# --- Passage ----------------------------------------------------------------------------------------------


async def passage(contexte, hote: str) -> tuple[int, bool]:
    """Un passage de la dépense. Renvoie (nombre d'envois, une banque peut repartir maintenant).
    Le verrou de la banque n'est pris que pour UNE tâche à la fois (jamais pendant le passage de Constructions) : un départ d'urgence n'attend jamais longtemps."""
    r = bf.reglage()
    liste = taches(r)
    if not liste:
        return 0, False
    envois, liberee = 0, False
    page = await contexte.new_page()
    try:
        await page.goto(bf.adresse_flotte(hote), wait_until="load", timeout=45000)  # échauffement : première page SANS planète choisie
        construction.verifier_jeu(page, hote)
        for lune, entree in liste:
            if suspension["raison"]:
                break
            if entree["etat"] not in ETATS_OCCUPES or lune["cp"] not in bf._a_quai:
                continue
            await humain.pause(1.0, 2.5)
            cle = f"dep-{lune['cp']}"
            planete = rg.planete_de_lune(lune["cp"])
            if planete is None:
                entree["etat"] = "fini"
                liberee = True
                continue
            if time.time() - entree["depuis"] >= r["depense"]["attente_max"] * 60:
                entree["etat"] = "fini"
                bf.noter(f"Dépense : {lune['nom']} : attente maximale atteinte ({r['depense']['attente_max']} min) : la banque repart.")
                liberee = True
                continue
            if entree["etat"] == "envoye":
                # Les ressources sont arrivées : Constructions les emploie tout de suite (hors du verrou de la banque).
                if construction.planetes_a_gerer().get(planete["cp"]) and planning.en_marche():
                    try:
                        lancees = await construction.passage(contexte, hote, {planete["cp"]})
                    except construction.SessionPerdue:
                        raise
                    except Exception as erreur:  # Constructions refera son tour seule
                        lancees = 0
                        bf.noter(f"Dépense : {planete['nom']} : le passage de Constructions a échoué ({type(erreur).__name__}) : il se fera au prochain tour normal.")
                    bf.noter(f"Dépense : {planete['nom']} : ressources arrivées, Constructions a lancé {lancees} construction(s).")
                entree.update(etat="retour", reveil=0.0)
            async with bf.verrou:
                if lune["cp"] not in bf._a_quai or entree["etat"] not in ETATS_OCCUPES:
                    continue
                if entree["etat"] == "regarder":
                    faits, libre = await _regarder(page, hote, r, lune, entree, planete, cle)
                else:
                    faits, libre = await _retour(page, hote, lune, entree, cle)
            envois += faits
            liberee = liberee or libre
    finally:
        await page.close()
    return envois, liberee
