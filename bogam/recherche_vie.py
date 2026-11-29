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

- la page est découpée en 3 blocs « Niveau 1/2/3 Recherche » (`#technologies ul.icons`, un par niveau) de 6 recherches chacun
  (29/11/2026, planète « G2-98 » : …01 à …06, …07 à …12, …13 à …18). La recherche qui occupe un emplacement CHANGE avec la forme
  de vie de la planète (même emplacement, autre nom et autre identifiant, observé : 13201, 11202, 12203, 14204… sur une même
  planète) : Bogam repère donc chaque recherche par son EMPLACEMENT « niveau-emplacement » (« 2-3 » = niveau 2, 3ᵉ emplacement),
  jamais par son nom ni son identifiant ;
- la page porte l'avertissement « Les recherches de formes de vie sont désactivées quand la taille de la population tombe sous
  le seuil requis » ; accès : lien « Évolution de la forme de vie » du menu de gauche, ou bouton « Forme de vie » puis
  « Évolution de la forme de vie » (même page `component=lfresearch`).

Règle : l'utilisateur règle, pour chaque planète, le niveau voulu de chaque EMPLACEMENT. À chaque passage, pour chaque planète
dont la file est libre, Bogam lance la première recherche (dans l'ordre de la page) sous son objectif que le jeu autorise
tout de suite. Une seule recherche par planète et par passage. Les lunes ne sont pas gérées.
Anciens réglages (par identifiant de recherche) : convertis en emplacements à la lecture, l'emplacement étant les deux derniers
chiffres de l'identifiant (…01 à …18).
"""
import re
import time
from datetime import datetime, timezone

from . import construction, humain, reglages
from . import journal as journal_commun

PAGE = "lfresearch"
BLOC_FILE = "productionboxlfresearchcomponent"
NIVEAU_MAX = construction.NIVEAU_MAX
NIVEAUX_PAGE = 3  # blocs « Niveau 1/2/3 »
EMPLACEMENTS_PAR_NIVEAU = 6
FICHIER_OBJECTIFS = "recherche_vie.json"
FICHIER_CATALOGUE = "recherche_vie_catalogue.json"
JOURNAL_MAX = 30

_SCRIPT_PAGE = """
([bloc, NIVEAUX, PAR_NIVEAU]) => {
  const t = s => (s || '').replace(/\\s+/g, ' ').trim();
  // Emplacement = « niveau-rang » : un bloc `ul.icons` par niveau, 6 recherches par bloc. Si la page n'a pas cette forme, on ne devine pas.
  const blocs = [...document.querySelectorAll('#technologies ul.icons')];
  const forme = blocs.length === NIVEAUX && blocs.every(u => u.querySelectorAll('li.technology[data-technology]').length === PAR_NIVEAU);
  const emplacement = e => {
    if (!forme) return '';
    const bloc = e.closest('ul.icons');
    return (blocs.indexOf(bloc) + 1) + '-' + ([...bloc.querySelectorAll('li.technology[data-technology]')].indexOf(e) + 1);
  };
  const recherches = [...document.querySelectorAll('#technologies li.technology[data-technology]')].map(e => {
    const niveau = e.querySelector('.level .stockAmount');
    return {
      id: e.getAttribute('data-technology'),
      emplacement: emplacement(e),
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


def emplacement_valide(texte) -> bool:
    """« 2-3 » = niveau 2, 3ᵉ emplacement."""
    return isinstance(texte, str) and re.fullmatch(rf"[1-{NIVEAUX_PAGE}]-[1-{EMPLACEMENTS_PAR_NIVEAU}]", texte) is not None


def emplacement_depuis_id(ident) -> str:
    """Ancien repérage : l'emplacement est dans les deux derniers chiffres de l'identifiant (…01 à …18). Vide si ce n'est pas le cas."""
    ident = str(ident)
    if not (ident.isascii() and ident.isdigit() and len(ident) == 5):
        return ""
    rang = int(ident[-2:])
    if not 1 <= rang <= NIVEAUX_PAGE * EMPLACEMENTS_PAR_NIVEAU:
        return ""
    return f"{(rang - 1) // EMPLACEMENTS_PAR_NIVEAU + 1}-{(rang - 1) % EMPLACEMENTS_PAR_NIVEAU + 1}"


def catalogue() -> dict:
    """Ce que Bogam a lu dans le jeu : {"lu_le", "planetes": [{cp, nom, coord, recherches: [{id, emplacement, nom, niveau}]}]}.

    Un catalogue ancien (sans emplacement) est converti ; une recherche dont l'emplacement est inconnu est ignorée."""
    c = construction._lire(FICHIER_CATALOGUE)
    planetes = c.get("planetes")
    sortie = []
    for p in planetes if isinstance(planetes, list) else []:
        if not isinstance(p, dict):
            continue
        recherches = []
        for r in p.get("recherches") or []:
            if not isinstance(r, dict):
                continue
            emplacement = r.get("emplacement") if emplacement_valide(r.get("emplacement")) else emplacement_depuis_id(r.get("id"))
            if emplacement:
                recherches.append({**r, "emplacement": emplacement})
        sortie.append({**p, "recherches": recherches})
    return {"lu_le": c.get("lu_le", ""), "planetes": sortie}


def enregistrer_catalogue(planetes: list[dict]) -> None:
    construction._ecrire(FICHIER_CATALOGUE, {"lu_le": datetime.now(timezone.utc).isoformat(timespec="seconds"), "planetes": planetes})


def objectifs() -> dict:
    """{cp: {emplacement: niveau}} — les valeurs invalides du fichier sont ignorées.

    Un ancien réglage (clé = identifiant de recherche) est converti en emplacement ; si les deux existent, l'emplacement l'emporte."""
    brut = construction._lire(FICHIER_OBJECTIFS).get("planetes")
    sortie = {}
    for cp, objs in (brut if isinstance(brut, dict) else {}).items():
        if not isinstance(objs, dict):
            continue
        propres = {}
        for cle in sorted(objs, key=emplacement_valide):  # anciennes clés d'abord, les emplacements les écrasent
            emplacement = cle if emplacement_valide(cle) else emplacement_depuis_id(cle)
            if emplacement and (n := construction._niveau_valide(objs[cle])):
                propres[emplacement] = n
        if propres:
            sortie[str(cp)] = propres
    return sortie


def a_lancer() -> bool:
    """Y a-t-il de quoi faire ? Il faut au moins un objectif."""
    return bool(objectifs())


def enregistrer_objectifs(saisie: dict) -> None:
    """`saisie` : {"emplacement-<cp>-<niveau>-<rang>": "texte"}. Case vide : pas d'objectif. Refuse tout (rien d'écrit) si une valeur est mauvaise.

    Tous les objectifs sont remplacés par ceux de la saisie (la page affiche toutes les planètes).
    Seuls les emplacements des planètes du catalogue (lues dans le jeu) sont acceptés."""
    connues = {(p["cp"], r["emplacement"]): r for p in catalogue()["planetes"] for r in p.get("recherches", [])}
    nouveaux: dict[str, dict[str, int]] = {}
    erreurs = []
    for cle, texte in saisie.items():
        m = re.fullmatch(r"emplacement-(\d+)-(\d-\d)", cle)
        texte = str(texte).strip()
        if not m or not texte:
            continue
        cp, emplacement = m.groups()
        if (cp, emplacement) not in connues:
            continue
        if not re.fullmatch(r"\d{1,3}", texte) or not 1 <= int(texte) <= NIVEAU_MAX:
            erreurs.append(f"{libelle_emplacement(emplacement)} : le niveau doit être un nombre de 1 à {NIVEAU_MAX}.")
            continue
        nouveaux.setdefault(cp, {})[emplacement] = int(texte)
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    construction._ecrire(FICHIER_OBJECTIFS, {"planetes": nouveaux})


def libelle_emplacement(emplacement: str) -> str:
    niveau, rang = emplacement.split("-")
    return f"Niveau {niveau}, emplacement {rang}"


def matrice(cat: dict, objs: dict, saisies: dict | None = None) -> dict:
    """Tableau « emplacements en lignes, planètes en colonnes » (même forme que `construction.matrice`), un groupe par niveau.

    Les lignes sont les 3 × 6 emplacements, pas les noms des recherches (ils changent avec la forme de vie de la planète) ;
    le nom actuel de la recherche n'est qu'une info au survol de la cellule."""
    saisies = saisies or {}
    planetes = cat.get("planetes", [])
    lu: dict[tuple[str, str], dict] = {(p["cp"], r["emplacement"]): r for p in planetes for r in p.get("recherches", [])}
    groupes = []
    for niveau in range(1, NIVEAUX_PAGE + 1):
        lignes = []
        for rang in range(1, EMPLACEMENTS_PAR_NIVEAU + 1):
            emplacement = f"{niveau}-{rang}"
            cellules = []
            for p in planetes:
                r = lu.get((p["cp"], emplacement))
                if r is None:
                    cellules.append(None)
                    continue
                cle = f"emplacement-{p['cp']}-{emplacement}"
                cellules.append({"cp": p["cp"], "id": emplacement, "niveau": r["niveau"], "titre": r["nom"],
                                 "objectif": saisies.get(cle, objs.get(p["cp"], {}).get(emplacement, "")), "cle": cle})
            if any(cellules):
                lignes.append({"id": emplacement, "nom": f"Emplacement {rang}", "cellules": cellules})
        if lignes:
            groupes.append({"titre": f"Niveau {niveau}", "page": f"{PAGE}-{niveau}", "lignes": lignes})
    return {"planetes": planetes, "groupes": groupes}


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

    `objectifs_planete` : {emplacement: niveau voulu}. Le nom et l'identifiant de la recherche ne comptent pas.

    Le statut « on » seul ne suffit pas (il reste vrai pendant une recherche) : on exige la file de la planète libre."""
    if file == "occupee":
        return None, "une recherche est déjà en cours sur cette planète"
    if file != "libre":
        return None, "l'état de la file de recherche n'a pas pu être lu : rien n'est fait"
    if not any(r.get("emplacement") for r in recherches):
        return None, "la page n'a pas la forme attendue (3 niveaux de 6 emplacements) : rien n'est fait"
    restantes = 0
    for r in recherches:  # dans l'ordre de la page
        objectif = objectifs_planete.get(r.get("emplacement"))
        if not objectif or r.get("niveau") is None or r["niveau"] >= objectif:
            continue
        restantes += 1
        if r.get("statut") == "on" and r.get("bouton"):
            return r, f"{libelle_emplacement(r['emplacement'])} ({r['nom']}) : niveau {r['niveau']} → {r['niveau'] + 1} (objectif {objectif})"
    if restantes:
        return None, "objectifs non atteints, mais pas assez de ressources (ou recherche impossible) pour l'instant"
    return None, "objectifs atteints"


# --- Actions dans le jeu ------------------------------------------------------------------------


async def lire_page(page) -> dict:
    """{"recherches": [{id, emplacement, nom, niveau, statut, bouton}], "file": "libre|occupee|inconnue"}."""
    return await construction._evaluer(page, _SCRIPT_PAGE, [BLOC_FILE, NIVEAUX_PAGE, EMPLACEMENTS_PAR_NIVEAU])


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
                {"id": r["id"], "emplacement": r["emplacement"], "nom": r["nom"], "niveau": r["niveau"]}
                for r in lu["recherches"] if r["niveau"] is not None and emplacement_valide(r.get("emplacement"))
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
                    apres = next((r["niveau"] for r in verif["recherches"] if r.get("emplacement") == choix["emplacement"]), None)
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
