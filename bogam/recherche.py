"""Recherches automatiques : Bogam lance les recherches jusqu'au niveau voulu.

Ce qui a été OBSERVÉ sur le vrai jeu (univers Galileo, 29/11/2026, avec l'accord de l'utilisateur : « Technologie à ions »
lancée une fois depuis G2-98 [2:98:15]) :
- la page `component=research` liste les recherches dans `#technologies li.technology[data-technology=<id>]` (nom :
  attribut `aria-label`, niveau : `.level .stockAmount`, `data-status`). Avec `&cp=<cp>` on choisit la planète : ce sont ses
  ressources qui paient la recherche ;
- `data-status="on"` : on peut lancer, un bouton `button.upgrade` est présent ; `off` ou `disabled` : pas de bouton (pas
  assez de ressources, ou condition manquante, selon la planète). Le `li` a AUSSI un bouton `button.buildmulti` (« +5 ») :
  Bogam ne s'en sert jamais ;
- la recherche est COMMUNE à tout le compte : une seule file. Le bloc `#productionboxresearchcomponent` contient un
  élément `.idle` quand elle est libre. Pendant une recherche, le même bloc s'affiche sur toutes les planètes (nom,
  « Niveau 12 », durée, coût) et la recherche en cours a `data-status="active"` ;
- IMPORTANT : pendant une recherche, les autres recherches gardent `data-status="on"` ET leur bouton `button.upgrade`.
  Bogam ne se fie donc JAMAIS au statut seul : il ne clique que si le bloc contient `.idle` ;
- le clic ne recharge pas la page : le bloc se met à jour sur place (plus de `.idle`) ; le niveau ne monte qu'à la fin.

Règle : l'utilisateur règle le niveau voulu pour chaque recherche et les planètes à utiliser. À chaque passage, si la
file est libre, Bogam essaie les planètes dans l'ordre des réglages : sur la première où le jeu autorise une recherche
sous son objectif (dans l'ordre de la liste), il la lance. Une seule recherche par passage (une seule file).
Les lunes ne sont pas gérées.
"""
import time

from . import construction, humain, reglages
from . import journal as journal_commun

FICHIER = "recherche.json"
BLOC_FILE = "productionboxresearchcomponent"
NIVEAU_MAX = 200
JOURNAL_MAX = 30

# OBSERVÉ (29/11/2026) sur la page Recherche : (identifiant, nom affiché par le jeu), dans l'ordre de la page
TECHNOLOGIES = [
    ("113", "Technologie énergétique"), ("120", "Technologie Laser"), ("121", "Technologie à ions"),
    ("114", "Technologie hyperespace"), ("122", "Technologie Plasma"), ("115", "Réacteur à combustion"),
    ("117", "Réacteur à impulsion"), ("118", "Propulsion hyperespace"), ("106", "Technologie Espionnage"),
    ("108", "Technologie Ordinateur"), ("124", "Astrophysique"), ("123", "Réseau de recherche intergalactique"),
    ("199", "Technologie Graviton"), ("109", "Technologie Armes"), ("110", "Technologie Bouclier"),
    ("111", "Technologie Protection des vaisseaux spatiaux"),
]
NOM = dict(TECHNOLOGIES)

_SCRIPT_PAGE = """
(bloc) => {
  const t = s => (s || '').replace(/\\s+/g, ' ').trim();
  const technologies = [...document.querySelectorAll('#technologies li.technology[data-technology]')].map(e => {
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
  return {technologies, file: b ? (b.querySelector('.idle') ? 'libre' : 'occupee') : 'inconnue'};
}
"""

# --- Réglages ---------------------------------------------------------------------------------


def reglage() -> dict:
    """{"objectifs": {id: niveau}, "planetes": [cp, ...]} — les valeurs invalides du fichier sont ignorées."""
    f = reglages._lire_fichier(FICHIER)
    brut = f.get("objectifs") if isinstance(f.get("objectifs"), dict) else {}
    objectifs = {
        i: n for i, _ in TECHNOLOGIES
        if isinstance(n := brut.get(i), int) and not isinstance(n, bool) and 1 <= n <= NIVEAU_MAX
    }
    brutes = f.get("planetes") if isinstance(f.get("planetes"), list) else []
    planetes = [str(cp) for cp in brutes if isinstance(cp, (str, int)) and str(cp).isdigit()]
    return {"objectifs": objectifs, "planetes": list(dict.fromkeys(planetes))}


def enregistrer(saisie: dict, planetes: list[str]) -> None:
    """`saisie` : {"niveau-<id>": "texte"} (case vide : pas d'objectif) ; `planetes` : cp cochés.

    Refuse tout (rien d'écrit) si une valeur est mauvaise. Seules les planètes lues dans le jeu (catalogue des
    constructions) sont acceptées."""
    erreurs, objectifs = [], {}
    for ident, nom in TECHNOLOGIES:
        texte = str(saisie.get(f"niveau-{ident}", "")).strip()
        if not texte:
            continue
        if not texte.isascii() or not texte.isdigit() or not 1 <= int(texte) <= NIVEAU_MAX:
            erreurs.append(f"{nom} : le niveau doit être un nombre entier de 1 à {NIVEAU_MAX}, ou la case vide.")
            continue
        objectifs[ident] = int(texte)
    connues = [p["cp"] for p in construction.catalogue()["planetes"]]
    choisies = list(dict.fromkeys(str(cp) for cp in planetes))
    if [cp for cp in choisies if cp not in connues]:
        erreurs.append("Planète inconnue : lisez d'abord vos planètes (page Constructions).")
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    donnees = reglages._lire_fichier(FICHIER)  # on garde les clés qui ne sont pas dans la page
    donnees.update(objectifs=objectifs, planetes=[cp for cp in connues if cp in choisies])  # ordre de la liste des planètes
    reglages._ecrire_fichier(FICHIER, donnees)


def planetes_connues() -> list[dict]:
    """Planètes lues dans le jeu : [{cp, nom, coord}]."""
    return [{k: p.get(k, "") for k in ("cp", "nom", "coord")} for p in construction.catalogue()["planetes"]]


def valeurs_formulaire(saisie: dict | None = None, planetes: list[str] | None = None) -> dict:
    """Ce que le formulaire affiche : la saisie refusée (si elle existe) sinon les valeurs enregistrées."""
    r = reglage()
    return {
        "niveaux": {i: (saisie or {}).get(f"niveau-{i}", str(r["objectifs"].get(i, ""))) for i, _ in TECHNOLOGIES},
        "planetes": planetes if planetes is not None else r["planetes"],
    }


def a_lancer() -> bool:
    """Y a-t-il de quoi faire ? Il faut au moins un objectif et une planète."""
    r = reglage()
    return bool(r["objectifs"] and r["planetes"])


# --- Suivi en mémoire : niveaux lus et journal ---------------------------------------------------

journal: list[str] = []
etat_niveaux: dict = {"niveaux": {}, "lu_le": ""}  # derniers niveaux lus dans le jeu : {id: niveau}
_derniere_decision: dict[str, str] = {}


def noter(texte: str) -> None:
    journal.insert(0, time.strftime("%d/%m %H:%M") + " — " + texte)
    del journal[JOURNAL_MAX:]
    journal_commun.ajouter("Recherche", texte)


def _noter_si_change(cle: str, texte: str) -> None:
    if _derniere_decision.get(cle) != texte:  # une ligne seulement quand la situation change
        _derniere_decision[cle] = texte
        noter(texte)


def _memoriser(technologies: list[dict]) -> None:
    niveaux = {t["id"]: t["niveau"] for t in technologies if t["id"] in NOM and t.get("niveau") is not None}
    if niveaux:
        etat_niveaux.update(niveaux=niveaux, lu_le=time.strftime("%d/%m %H:%M"))


# --- Décision (sans navigateur : facile à tester) -----------------------------------------------


def choisir(technologies: list[dict], objectifs: dict, file: str) -> tuple[dict | None, str, bool]:
    """Quelle recherche lancer depuis CETTE planète ? Renvoie (recherche ou None, explication, valable_pour_toutes_les_planètes).

    La file est commune à toutes les planètes : si elle est occupée (ou illisible), inutile d'essayer les autres planètes.
    Le statut « on » seul ne suffit pas (il reste vrai pendant une recherche) : on exige la file libre."""
    if file == "occupee":
        return None, "une recherche est déjà en cours", True
    if file != "libre":
        return None, "l'état de la file de recherche n'a pas pu être lu : rien n'est fait", True
    par_id = {t["id"]: t for t in technologies}
    restantes = 0
    for ident, _ in TECHNOLOGIES:
        objectif, t = objectifs.get(ident), par_id.get(ident)
        if not objectif or t is None or t.get("niveau") is None or t["niveau"] >= objectif:
            continue
        restantes += 1
        if t.get("statut") == "on" and t.get("bouton"):
            return t, f"{t['nom']} : niveau {t['niveau']} → {t['niveau'] + 1} (objectif {objectif})", False
    if restantes:
        return None, "objectifs non atteints, mais pas assez de ressources (ou recherche impossible) sur cette planète", False
    return None, "objectifs atteints", True


# --- Actions dans le jeu ------------------------------------------------------------------------


def adresse_recherche(hote: str, cp: str = "") -> str:
    return construction.adresse_page(hote, "research", cp)


async def lire_page(page) -> dict:
    """{"technologies": [{id, nom, niveau, statut, bouton}], "file": "libre|occupee|inconnue"}."""
    return await construction._evaluer(page, _SCRIPT_PAGE, BLOC_FILE)


async def passage(contexte, hote: str) -> int:
    """Un passage : lance au plus une recherche (une seule file). Renvoie le nombre de recherches lancées (0 ou 1)."""
    r = reglage()
    if not (r["objectifs"] and r["planetes"]):
        return 0
    noms = {p["cp"]: p["nom"] for p in construction.catalogue()["planetes"]}
    page = await contexte.new_page()
    try:
        # Échauffement comme pour les constructions : première page du jeu SANS planète choisie.
        await page.goto(adresse_recherche(hote), wait_until="load", timeout=45000)
        construction.verifier_jeu(page, hote)
        for cp in r["planetes"]:
            nom = noms.get(cp, cp)
            await humain.pause(1.0, 2.5)
            await page.goto(adresse_recherche(hote, cp), wait_until="load", timeout=45000)
            construction.verifier_jeu(page, hote)
            lu = await lire_page(page)
            _memoriser(lu["technologies"])
            choix, raison, general = choisir(lu["technologies"], r["objectifs"], lu["file"])
            if choix is None:
                _noter_si_change("decision", f"{nom} : rien à rechercher — {raison}." if not general else f"Rien à rechercher — {raison}.")
                if general:
                    return 0
                continue  # les ressources diffèrent d'une planète à l'autre : on essaie la suivante
            _derniere_decision.pop("decision", None)
            bouton = page.locator(f"li.technology[data-technology='{choix['id']}'] button.upgrade")
            if await bouton.count() != 1:
                noter(f"{nom} : bouton introuvable pour {choix['nom']}, rien fait.")
                continue
            await humain.pause()
            await bouton.click(timeout=8000)
            await page.wait_for_timeout(3000)
            # OBSERVÉ : le clic ne recharge pas la page. On la recharge pour lire l'état réel : file occupée (recherche
            # en cours) ou niveau en hausse (recherche très courte).
            occupee, apres, motif = False, None, ""
            try:
                for controle in range(2):
                    await construction.recharger(page)
                    verif = await lire_page(page)
                    apres = next((t["niveau"] for t in verif["technologies"] if t["id"] == choix["id"]), None)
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
                suite = "en cours" if occupee else f"terminée, niveau {apres}"
                noter(f"{nom} : recherche lancée ({suite}) — {raison}.")
                return 1
            if motif:
                noter(f"{nom} : clic sur {choix['nom']} fait, mais la vérification a échoué ({motif}) : à vérifier dans le jeu.")
            else:
                noter(f"{nom} : clic sur {choix['nom']} fait, mais ni recherche en cours ni niveau en hausse : à vérifier dans le jeu.")
            return 0  # on ne réessaie pas sur une autre planète : le clic a peut-être eu lieu
    finally:
        await page.close()
    return 0
