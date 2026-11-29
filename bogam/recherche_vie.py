"""Recherches des formes de vie : Bogam les lance planète par planète, jusqu'au niveau voulu.

Ce qui a été OBSERVÉ sur le vrai jeu (univers Galileo, 29/11/2026, avec l'accord de l'utilisateur : « Révision complète
(croiseur) » niveau 0 → 1 lancée une fois sur la planète « Colonie ») :
- la page `component=lfresearch&cp=<cp>` liste les recherches de la forme de vie de CETTE planète dans
  `#technologies li.technology[data-technology=<id>]` (18 par planète, en 3 niveaux de 6 ; nom : attribut `aria-label`,
  niveau : `.level .stockAmount`, `data-status`). Les identifiants dépendent de la forme de vie (11xxx, 12xxx, 13xxx,
  14xxx) : on les lit donc dans la page, on ne les écrit pas en dur. Le niveau est propre à chaque planète ;
- `data-status="on"` : on peut lancer, un bouton `button.upgrade` est présent ; `disabled` : pas de bouton (pas assez de
  ressources, ou condition manquante). Le `li` a AUSSI un bouton `button.buildmulti` (« +5 ») : Bogam ne s'en sert jamais ;
- la file est PAR PLANÈTE (contrairement à la recherche de technologies) : le bloc `#productionboxlfresearchcomponent`
  contient un élément `.idle` quand la planète n'a aucune recherche en cours. Pendant que « Colonie » cherchait, G2-98 et
  G3-93 restaient libres, et G2-440 avait sa propre recherche en cours depuis avant ;
- IMPORTANT : pendant une recherche sur une planète, les autres recherches de cette planète gardent `data-status="on"` ET leur
  bouton `button.upgrade`. Bogam ne se fie donc JAMAIS au statut seul : il ne clique que si le bloc contient `.idle`.
  La recherche en cours a `data-status="active"` et le bloc affiche son nom, « Niveau N » et la durée ;
- le clic envoie `POST …component=buildlistactions&action=scheduleEntry` (technologyId, amount=1, mode=1) et ne recharge pas la
  page : le bloc se met à jour sur place ; le niveau ne monte qu'à la fin de la recherche.

Règle : l'utilisateur règle, pour chaque planète, le niveau voulu de chaque recherche. À chaque passage, pour chaque planète
dont la file est libre, Bogam lance la première recherche (dans l'ordre de la page) sous son objectif que le jeu autorise
tout de suite. Une seule recherche par planète et par passage. Les lunes ne sont pas gérées.
"""
import re
import time
from datetime import datetime, timezone

from . import construction, humain, reglages
from . import journal as journal_commun

PAGE = "lfresearch"
BLOC_FILE = "productionboxlfresearchcomponent"
NIVEAU_MAX = construction.NIVEAU_MAX
FICHIER_OBJECTIFS = "recherche_vie.json"
FICHIER_CATALOGUE = "recherche_vie_catalogue.json"
JOURNAL_MAX = 30

_SCRIPT_PAGE = """
(bloc) => {
  const t = s => (s || '').replace(/\\s+/g, ' ').trim();
  const recherches = [...document.querySelectorAll('#technologies li.technology[data-technology]')].map(e => {
    const niveau = e.querySelector('.level .stockAmount');
    return {
      id: e.getAttribute('data-technology'),
      nom: t(e.getAttribute('aria-label')),
      niveau: niveau ? parseInt(t(niveau.textContent).replace(/\\D/g, ''), 10) : null,
      statut: e.getAttribute('data-status') || '',
      bouton: e.querySelectorAll('button.upgrade').length === 1,
    };
  });
  const b = document.getElementById(bloc);
  return {recherches, file: b ? (b.querySelector('.idle') ? 'libre' : 'occupee') : 'inconnue'};
}
"""

# --- Réglages : objectifs et catalogue ----------------------------------------------------------


def catalogue() -> dict:
    """Ce que Bogam a lu dans le jeu : {"lu_le", "planetes": [{cp, nom, coord, recherches: [{id, nom, niveau}]}]}."""
    c = construction._lire(FICHIER_CATALOGUE)
    planetes = c.get("planetes")
    return {"lu_le": c.get("lu_le", ""), "planetes": planetes if isinstance(planetes, list) else []}


def enregistrer_catalogue(planetes: list[dict]) -> None:
    construction._ecrire(FICHIER_CATALOGUE, {"lu_le": datetime.now(timezone.utc).isoformat(timespec="seconds"), "planetes": planetes})


def objectifs() -> dict:
    """{cp: {id_recherche: niveau}} — les valeurs invalides du fichier sont ignorées."""
    brut = construction._lire(FICHIER_OBJECTIFS).get("planetes")
    sortie = {}
    for cp, objs in (brut if isinstance(brut, dict) else {}).items():
        if isinstance(objs, dict):
            propres = {str(i): n for i, v in objs.items() if (n := construction._niveau_valide(v))}
            if propres:
                sortie[str(cp)] = propres
    return sortie


def a_lancer() -> bool:
    """Y a-t-il de quoi faire ? Il faut au moins un objectif."""
    return bool(objectifs())


def enregistrer_objectifs(saisie: dict) -> None:
    """`saisie` : {"niveau-<cp>-<id>": "texte"}. Case vide : pas d'objectif. Refuse tout (rien d'écrit) si une valeur est mauvaise.

    Tous les objectifs sont remplacés par ceux de la saisie (la page affiche toutes les planètes).
    Seules les recherches du catalogue (lues dans le jeu) sont acceptées."""
    connues = {(p["cp"], r["id"]): r for p in catalogue()["planetes"] for r in p.get("recherches", [])}
    nouveaux: dict[str, dict[str, int]] = {}
    erreurs = []
    for cle, texte in saisie.items():
        m = re.fullmatch(r"niveau-(\d+)-(\d+)", cle)
        texte = str(texte).strip()
        if not m or not texte:
            continue
        cp, ident = m.groups()
        if (cp, ident) not in connues:
            continue
        if not re.fullmatch(r"\d{1,3}", texte) or not 1 <= int(texte) <= NIVEAU_MAX:
            erreurs.append(f"{connues[(cp, ident)]['nom']} : le niveau doit être un nombre de 1 à {NIVEAU_MAX}.")
            continue
        nouveaux.setdefault(cp, {})[ident] = int(texte)
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    construction._ecrire(FICHIER_OBJECTIFS, {"planetes": nouveaux})


def matrice(cat: dict, objs: dict, saisies: dict | None = None) -> dict:
    """Tableau « recherches en lignes, planètes en colonnes » (même forme que `construction.matrice`).

    Une planète qui n'a pas la recherche (les formes de vie diffèrent d'une planète à l'autre) : cellule None."""
    saisies = saisies or {}
    planetes = cat.get("planetes", [])
    ordre: list[str] = []
    noms: dict[str, str] = {}
    niveaux: dict[tuple[str, str], int] = {}
    for p in planetes:
        for r in p.get("recherches", []):
            if r["id"] not in noms:
                ordre.append(r["id"])
                noms[r["id"]] = r["nom"]
            niveaux[(p["cp"], r["id"])] = r["niveau"]
    lignes = []
    for ident in sorted(ordre, key=lambda i: (i[-2:], i)):  # même rang dans la page (…01 à …18), puis par forme de vie
        cellules = []
        for p in planetes:
            if (p["cp"], ident) not in niveaux:
                cellules.append(None)
                continue
            cle = f"niveau-{p['cp']}-{ident}"
            cellules.append({"cp": p["cp"], "id": ident, "niveau": niveaux[(p["cp"], ident)],
                             "objectif": saisies.get(cle, objs.get(p["cp"], {}).get(ident, "")), "cle": cle})
        lignes.append({"id": ident, "nom": noms[ident], "cellules": cellules})
    return {"planetes": planetes, "groupes": [{"titre": "Recherches des formes de vie", "page": PAGE, "lignes": lignes}] if lignes else []}


# --- Journal (en mémoire : ce que Bogam a fait récemment) ---------------------------------------

journal: list[str] = []
_derniere_decision: dict[str, str] = {}  # planète -> dernière raison notée, pour ne pas répéter la même ligne
etat_lecture = {"texte": "", "en_cours": False}


def noter(texte: str) -> None:
    journal.insert(0, time.strftime("%d/%m %H:%M") + " — " + texte)
    del journal[JOURNAL_MAX:]
    journal_commun.ajouter("Recherches formes de vie", texte)


# --- Décision (sans navigateur : facile à tester) -----------------------------------------------


def choisir(recherches: list[dict], objectifs_planete: dict, file: str) -> tuple[dict | None, str]:
    """Quelle recherche lancer sur CETTE planète ? Renvoie (recherche ou None, explication).

    Le statut « on » seul ne suffit pas (il reste vrai pendant une recherche) : on exige la file de la planète libre."""
    if file == "occupee":
        return None, "une recherche est déjà en cours sur cette planète"
    if file != "libre":
        return None, "l'état de la file de recherche n'a pas pu être lu : rien n'est fait"
    restantes = 0
    for r in recherches:  # dans l'ordre de la page
        objectif = objectifs_planete.get(r["id"])
        if not objectif or r.get("niveau") is None or r["niveau"] >= objectif:
            continue
        restantes += 1
        if r.get("statut") == "on" and r.get("bouton"):
            return r, f"{r['nom']} : niveau {r['niveau']} → {r['niveau'] + 1} (objectif {objectif})"
    if restantes:
        return None, "objectifs non atteints, mais pas assez de ressources (ou recherche impossible) pour l'instant"
    return None, "objectifs atteints"


# --- Actions dans le jeu ------------------------------------------------------------------------


async def lire_page(page) -> dict:
    """{"recherches": [{id, nom, niveau, statut, bouton}], "file": "libre|occupee|inconnue"}."""
    return await construction._evaluer(page, _SCRIPT_PAGE, BLOC_FILE)


async def lire_tout(contexte, hote: str) -> int:
    """Lit les recherches de formes de vie de toutes les planètes et met le catalogue à jour. Renvoie le nombre de planètes."""
    page = await contexte.new_page()
    try:
        await page.goto(construction.adresse_page(hote, PAGE), wait_until="load", timeout=45000)
        construction.verifier_jeu(page, hote)
        planetes = await construction.lire_planetes(page)
        sortie = []
        for i, p in enumerate(planetes, 1):
            etat_lecture["texte"] = f"Lecture de la planète {i}/{len(planetes)} : {p['nom']}…"
            await humain.pause(1.0, 2.5)
            await page.goto(construction.adresse_page(hote, PAGE, p["cp"]), wait_until="load", timeout=45000)
            construction.verifier_jeu(page, hote)
            lu = await lire_page(page)
            sortie.append({**p, "recherches": [
                {"id": r["id"], "nom": r["nom"], "niveau": r["niveau"]} for r in lu["recherches"] if r["niveau"] is not None
            ]})
        if sortie:
            enregistrer_catalogue(sortie)
        return len(sortie)
    finally:
        await page.close()


async def passage(contexte, hote: str) -> int:
    """Un passage : sur chaque planète réglée dont la file est libre, lance au plus une recherche. Renvoie le nombre lancé."""
    a_gerer = objectifs()
    if not a_gerer:
        return 0
    cat = {p["cp"]: p for p in catalogue()["planetes"]}
    lancees = 0
    page = await contexte.new_page()
    try:
        # Échauffement comme pour les constructions : première page du jeu SANS planète choisie.
        await page.goto(construction.adresse_page(hote, PAGE), wait_until="load", timeout=45000)
        construction.verifier_jeu(page, hote)
        for cp, objs in a_gerer.items():
            planete = cat.get(cp)
            if planete is None:
                continue
            nom = planete["nom"]
            await humain.pause(1.0, 2.5)
            await page.goto(construction.adresse_page(hote, PAGE, cp), wait_until="load", timeout=45000)
            construction.verifier_jeu(page, hote)
            lu = await lire_page(page)
            choix, raison = choisir(lu["recherches"], objs, lu["file"])
            if choix is None:
                if _derniere_decision.get(cp) != raison:  # une ligne seulement quand la situation change
                    _derniere_decision[cp] = raison
                    noter(f"{nom} : rien à rechercher — {raison}.")
                continue
            _derniere_decision.pop(cp, None)
            bouton = page.locator(f"li.technology[data-technology='{choix['id']}'] button.upgrade")
            if await bouton.count() != 1:
                noter(f"{nom} : bouton introuvable pour {choix['nom']}, rien fait.")
                continue
            await humain.pause()
            await bouton.click(timeout=8000)
            await page.wait_for_timeout(3000)
            # OBSERVÉ : le clic ne recharge pas la page. On la recharge pour lire l'état réel : file occupée (recherche
            # en cours) ou niveau en hausse (recherche très courte) ; on relit une seconde fois avant de conclure.
            occupee, apres, motif = False, None, ""
            try:
                for controle in range(2):
                    await construction.recharger(page)
                    verif = await lire_page(page)
                    apres = next((r["niveau"] for r in verif["recherches"] if r["id"] == choix["id"]), None)
                    occupee = verif["file"] == "occupee"
                    if occupee or (apres is not None and apres > choix["niveau"]):
                        break
                    if controle == 0:
                        await page.wait_for_timeout(3000)
            except construction.SessionPerdue:
                raise
            except Exception as erreur:  # la vérification ne doit jamais interrompre le passage (le clic est fait)
                motif = (str(erreur).splitlines() or [""])[0][:100]
            if occupee or (apres is not None and apres > choix["niveau"]):
                lancees += 1
                suite = "en cours" if occupee else f"terminée, niveau {apres}"
                noter(f"{nom} : recherche lancée ({suite}) — {raison}.")
            elif motif:
                noter(f"{nom} : clic sur {choix['nom']} fait, mais la vérification a échoué ({motif}) : à vérifier dans le jeu.")
            else:
                noter(f"{nom} : clic sur {choix['nom']} fait, mais ni recherche en cours ni niveau en hausse : à vérifier dans le jeu.")
    finally:
        await page.close()
    return lancees
