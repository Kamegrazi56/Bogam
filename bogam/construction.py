"""Constructions automatiques par planète (bâtiments de Ressources, Installations et Formes de vie).

Ce qui a été OBSERVÉ sur le vrai jeu (univers Galileo, 28/11/2026, pages lues sans rien construire) :
- la liste des planètes est `#planetList` ; chaque planète est un `.smallplanet#planet-<cp>` avec un lien
  `a.planetlink` (adresse `…&cp=<cp>`), `.planet-name`, `.planet-koords`, et un lien `a.moonlink` pour sa lune ;
- les pages `component=supplies` (Ressources), `component=facilities` (Installations) et
  `component=lfbuildings` (Formes de vie), avec `&cp=<cp>` pour choisir la planète, listent leurs bâtiments
  dans `li.technology[data-technology=<id>]` (nom : attribut `aria-label`, niveau : `.level .stockAmount`) ;
- `data-status="on"` : on peut construire, un bouton `button.upgrade` est présent ; `data-status="disabled"` :
  pas de bouton, l'infobulle dit « Pas assez de ressources! » ;
- la file de construction est un bloc : `#productionboxbuildingcomponent` (partagé par Ressources et
  Installations) et `#productionboxlfbuildingcomponent` (Formes de vie, file à part) ; quand la file est
  libre, le bloc contient un élément `.idle` (« Aucun bâtiment en construction »).
- les identifiants des bâtiments de formes de vie (13101…) dépendent de la forme de vie de la planète :
  on les lit donc dans la page, on ne les écrit pas en dur.

Pas observé (rien n'a été construit pendant l'étude) : l'aspect d'une file occupée, et le message exact du jeu
après le clic. Une file dont on ne trouve pas le bloc, ou sans `.idle`, est donc traitée comme OCCUPÉE.

Règle de construction (validée avec l'utilisateur) : pour chaque planète dont les objectifs sont réglés, quand
la file est libre, Bogam améliore le premier bâtiment (dans l'ordre de la liste des réglages) dont le niveau est
sous l'objectif ET que le jeu autorise tout de suite (ressources suffisantes). Une seule construction par file
et par passage. Les lunes ne sont pas gérées. Rien n'est construit tant que l'interrupteur général est éteint.
"""
import json
import os
import re
import time
from datetime import datetime, timezone
from urllib.parse import urlsplit

from . import config, humain, reglages
from . import journal as journal_commun

PAGES = (
    ("supplies", "Ressources", "batiments"),
    ("facilities", "Installations", "batiments"),
    ("lfbuildings", "Formes de vie", "vie"),
)
TITRE_PAGE = {p: titre for p, titre, _ in PAGES}
FILE_DE_PAGE = {p: f for p, _, f in PAGES}
BLOC_FILE = {"batiments": "productionboxbuildingcomponent", "vie": "productionboxlfbuildingcomponent"}
# Sur la page Ressources, la liste contient aussi 212 (Satellite solaire) et 217 (Foreuse) : ce sont des
# vaisseaux (un nombre, pas un niveau), jamais des bâtiments. OBSERVÉ sur le vrai jeu.
NON_BATIMENTS = {"212", "217"}
NIVEAU_MAX = 200
FICHIER_OBJECTIFS = "constructions.json"
FICHIER_CATALOGUE = "constructions_catalogue.json"
JOURNAL_MAX = 30

# --- Lecture de la page (exécutée dans le navigateur) -----------------------------------

_SCRIPT_PLANETES = """
() => [...document.querySelectorAll('#planetList .smallplanet')].map(e => {
  const lien = e.querySelector('a.planetlink');
  const m = lien && /[?&]cp=(\\d+)/.exec(lien.getAttribute('href') || '');
  const t = s => (s ? s.textContent : '').replace(/\\s+/g, ' ').trim();
  const l = e.querySelector('a.moonlink');
  const ml = l && /[?&]cp=(\\d+)/.exec(l.getAttribute('href') || l.getAttribute('data-link') || '');
  return m ? {cp: m[1], nom: t(e.querySelector('.planet-name')), coord: t(e.querySelector('.planet-koords')), lune: ml ? ml[1] : ''} : null;
}).filter(Boolean)
"""

_SCRIPT_PAGE = """
(blocs) => {
  const t = s => (s || '').replace(/\\s+/g, ' ').trim();
  const batiments = [...document.querySelectorAll('#technologies li.technology[data-technology]')].map(e => {
    const niveau = e.querySelector('.level .stockAmount');
    return {
      id: e.getAttribute('data-technology'),
      nom: t(e.getAttribute('aria-label')),
      niveau: niveau ? parseInt(t(niveau.textContent).replace(/\\D/g, ''), 10) : null,
      statut: e.getAttribute('data-status') || '',
      bouton: !!e.querySelector('button.upgrade'),
    };
  });
  const files = {};
  for (const nom in blocs) {
    const bloc = document.getElementById(blocs[nom]);
    files[nom] = bloc ? (bloc.querySelector('.idle') ? 'libre' : 'occupee') : 'inconnue';
  }
  return {batiments, files};
}
"""


class SessionPerdue(Exception):
    """Le jeu a renvoyé vers le lobby : la session de jeu n'est plus valide (OBSERVÉ le 28/11/2026)."""


def verifier_jeu(page, hote: str) -> None:
    """Lève SessionPerdue si la page affichée n'est plus sur le serveur de jeu."""
    if urlsplit(page.url).hostname != hote:
        raise SessionPerdue()


def adresse_page(hote: str, page: str, cp: str = "") -> str:
    """Adresse d'une page du jeu ; sans `cp`, la planète active du joueur."""
    return f"https://{hote}/game/index.php?page=ingame&component={page}" + (f"&cp={cp}" if cp else "")


ESSAIS_LECTURE = 4


async def _evaluer(page, script: str, argument=None):
    """Exécute `script` dans la page. OBSERVÉ (28/11/2026, juste après un lancement) : la page du jeu peut changer
    d'adresse pendant la lecture (« Execution context was destroyed »). On attend alors qu'elle soit chargée et on réessaie."""
    for essai in range(ESSAIS_LECTURE):
        try:
            return await (page.evaluate(script, argument) if argument is not None else page.evaluate(script))
        except Exception as erreur:
            if "context was destroyed" not in str(erreur) or essai == ESSAIS_LECTURE - 1:
                raise
            try:
                await page.wait_for_load_state("load", timeout=20000)
            except Exception:
                pass
            await page.wait_for_timeout(1000)


async def recharger(page) -> None:
    """Recharge la page affichée. OBSERVÉ (29/11/2026) : juste après le clic, le jeu navigue lui-même, et un `reload`
    pendant ce temps échoue (« net::ERR_ABORTED »). On attend la fin du chargement, puis on rouvre l'adresse, avec 3 essais."""
    for essai in range(3):
        try:
            await page.wait_for_load_state("load", timeout=20000)
        except Exception:
            pass
        try:
            await page.goto(page.url, wait_until="load", timeout=45000)
            return
        except Exception:
            if essai == 2:
                raise
            await page.wait_for_timeout(1500)


async def lire_planetes(page) -> list[dict]:
    """Planètes de la page de jeu ouverte : [{cp, nom, coord, lune}] (`lune` : identifiant de sa lune, vide s'il n'y en a pas)."""
    return await _evaluer(page, _SCRIPT_PLANETES)


async def lire_page(page) -> dict:
    """{"batiments": [{id, nom, niveau, statut, bouton}], "files": {"batiments": "libre|occupee|inconnue", "vie": …}}."""
    lu = await _evaluer(page, _SCRIPT_PAGE, BLOC_FILE)
    lu["batiments"] = [b for b in lu["batiments"] if b["id"] not in NON_BATIMENTS]
    return lu


# --- Réglages : objectifs et catalogue --------------------------------------------------


def _lire(nom: str) -> dict:
    try:
        donnees = json.loads((reglages.dossier() / nom).read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError):
        return {}
    return donnees if isinstance(donnees, dict) else {}


def _ecrire(nom: str, donnees: dict) -> None:
    chemin = reglages.dossier() / nom
    temporaire = chemin.with_name(chemin.name + ".tmp")
    temporaire.write_text(json.dumps(donnees, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    os.chmod(temporaire, 0o600)
    os.replace(temporaire, chemin)


def catalogue() -> dict:
    """Ce que Bogam a lu dans le jeu : {"lu_le": …, "planetes": [{cp, nom, coord, batiments: [{id, nom, page, niveau}]}]}."""
    c = _lire(FICHIER_CATALOGUE)
    planetes = c.get("planetes")
    return {"lu_le": c.get("lu_le", ""), "planetes": planetes if isinstance(planetes, list) else []}


def enregistrer_catalogue(planetes: list[dict]) -> None:
    _ecrire(FICHIER_CATALOGUE, {"lu_le": datetime.now(timezone.utc).isoformat(timespec="seconds"), "planetes": planetes})


def _niveau_valide(valeur) -> int | None:
    if isinstance(valeur, bool) or not isinstance(valeur, int) or not 1 <= valeur <= NIVEAU_MAX:
        return None
    return valeur


def matrice(cat: dict, objs: dict, saisies: dict | None = None) -> dict:
    """Tableau « bâtiments en lignes, planètes en colonnes » pour la page des réglages.

    Renvoie {"planetes": [...], "groupes": [{"titre", "page", "lignes": [{"id", "nom", "cellules": [cellule ou None]}]}]}.
    Une cellule : {"cp", "id", "niveau", "objectif" (nombre ou ""), "cle" (nom du champ)}.
    Une planète qui n'a pas le bâtiment (les formes de vie diffèrent d'une planète à l'autre) : cellule None.
    `saisies` : ce que l'utilisateur vient de taper (gardé à l'écran si refusé), prioritaire sur les objectifs enregistrés.
    """
    saisies = saisies or {}
    planetes = cat.get("planetes", [])
    groupes = []
    for page, titre, _ in PAGES:
        ordre: list[str] = []
        noms: dict[str, str] = {}
        niveaux: dict[tuple[str, str], int] = {}
        for p in planetes:
            for b in p.get("batiments", []):
                if b.get("page") != page:
                    continue
                if b["id"] not in noms:
                    ordre.append(b["id"])
                    noms[b["id"]] = b["nom"]
                niveaux[(p["cp"], b["id"])] = b["niveau"]
        lignes = []
        for bid in ordre:
            cellules = []
            for p in planetes:
                if (p["cp"], bid) not in niveaux:
                    cellules.append(None)
                    continue
                cle = f"niveau-{p['cp']}-{bid}"
                objectif = saisies.get(cle, objs.get(p["cp"], {}).get(bid, ""))
                cellules.append({"cp": p["cp"], "id": bid, "niveau": niveaux[(p["cp"], bid)], "objectif": objectif, "cle": cle})
            lignes.append({"id": bid, "nom": noms[bid], "cellules": cellules})
        if lignes:
            groupes.append({"titre": titre, "page": page, "lignes": lignes})
    return {"planetes": planetes, "groupes": groupes}


def objectifs() -> dict:
    """{"actif": bool, "planetes": {cp: {id_batiment: niveau}}} — les valeurs invalides sont ignorées."""
    f = _lire(FICHIER_OBJECTIFS)
    sortie = {}
    for cp, objs in (f.get("planetes") if isinstance(f.get("planetes"), dict) else {}).items():
        if isinstance(objs, dict):
            propres = {str(i): n for i, v in objs.items() if (n := _niveau_valide(v))}
            if propres:
                sortie[str(cp)] = propres
    return {"actif": f.get("actif") is True, "planetes": sortie}


def enregistrer_objectifs(actif: bool, saisie: dict) -> None:
    """`saisie` : {"niveau-<cp>-<id>": "texte"}. Case vide : pas d'objectif. Refuse tout (rien d'écrit) si une valeur est mauvaise.

    Tous les objectifs sont remplacés par ceux de la saisie (la page affiche toutes les planètes).
    Seuls les bâtiments du catalogue (lus dans le jeu) sont acceptés : un objectif ne peut pas viser autre chose.
    """
    connus = {(p["cp"], b["id"]): b for p in catalogue()["planetes"] for b in p.get("batiments", [])}
    nouveaux: dict[str, dict[str, int]] = {}
    erreurs = []
    for cle, texte in saisie.items():
        m = re.fullmatch(r"niveau-(\d+)-(\d+)", cle)
        texte = str(texte).strip()
        if not m or not texte:
            continue
        cp, bid = m.groups()
        if (cp, bid) not in connus:
            continue
        if not re.fullmatch(r"\d{1,3}", texte) or not 1 <= int(texte) <= NIVEAU_MAX:
            erreurs.append(f"{connus[(cp, bid)]['nom']} : le niveau doit être un nombre de 1 à {NIVEAU_MAX}.")
            continue
        nouveaux.setdefault(cp, {})[bid] = int(texte)
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    _ecrire(FICHIER_OBJECTIFS, {"actif": bool(actif), "planetes": nouveaux})


def enregistrer_actif(actif: bool) -> None:
    """Allume ou éteint l'interrupteur seul : les objectifs enregistrés ne changent pas."""
    f = _lire(FICHIER_OBJECTIFS)
    f["actif"] = bool(actif)
    f.setdefault("planetes", {})
    _ecrire(FICHIER_OBJECTIFS, f)


def planetes_a_gerer() -> dict:
    """Objectifs à suivre maintenant : {} si l'interrupteur est éteint."""
    o = objectifs()
    return o["planetes"] if o["actif"] else {}


# --- Décision (sans navigateur : facile à tester) ---------------------------------------


def choisir(batiments: list[dict], objectifs_planete: dict, ordre: list[str], files: dict, kind_de_page: str) -> tuple[dict | None, str]:
    """Quel bâtiment améliorer sur CETTE page ? Renvoie (bâtiment ou None, explication).

    `batiments` : lus sur la page ; `ordre` : ordre des identifiants (celui des réglages) ;
    `files` : état des files lu sur la page ; `kind_de_page` : "batiments" ou "vie".
    """
    etat = files.get(kind_de_page, "inconnue")
    if etat == "occupee":
        return None, "une construction est déjà en cours"
    if etat != "libre":
        return None, "l'état de la file de construction n'a pas pu être lu : rien n'est fait"
    par_id = {b["id"]: b for b in batiments}
    restants = 0
    for bid in ordre:
        objectif = objectifs_planete.get(bid)
        b = par_id.get(bid)
        if not objectif or b is None or b.get("niveau") is None or b["niveau"] >= objectif:
            continue
        restants += 1
        if b.get("statut") == "on" and b.get("bouton"):
            return b, f"{b['nom']} : niveau {b['niveau']} → {b['niveau'] + 1} (objectif {objectif})"
    if restants:
        return None, "objectifs non atteints, mais pas assez de ressources (ou construction impossible) pour l'instant"
    return None, "objectifs atteints"


def a_financer(batiments: list[dict], objectifs_planete: dict, ordre: list[str], files: dict, kind_de_page: str) -> tuple[dict | None, str]:
    """Banque flotte, dépense (GRAZI-94) : quel bâtiment de CETTE page manque seulement de ressources ? Renvoie (bâtiment ou None, explication).

    Même règle que `choisir` : la file doit être libre et le bâtiment sous son objectif. Si un bâtiment peut être lancé tout de suite, la
    fonctionnalité Constructions le fera seule : rien à financer. Sinon, le premier bâtiment (dans l'ordre des réglages) que le jeu refuse
    (`data-status` différent de « on ») est celui à financer."""
    etat = files.get(kind_de_page, "inconnue")
    if etat == "occupee":
        return None, "une construction est déjà en cours"
    if etat != "libre":
        return None, "l'état de la file de construction n'a pas pu être lu"
    par_id = {b["id"]: b for b in batiments}
    premier = None
    for bid in ordre:
        objectif = objectifs_planete.get(bid)
        b = par_id.get(bid)
        if not objectif or b is None or b.get("niveau") is None or b["niveau"] >= objectif:
            continue
        if b.get("statut") == "on" and b.get("bouton"):
            return None, f"{b['nom']} peut être lancé tout de suite : la fonctionnalité Constructions s'en charge"
        premier = premier or b
    if premier is None:
        return None, "objectifs atteints"
    return premier, f"{premier['nom']} : niveau {premier['niveau']} → {premier['niveau'] + 1} (objectif {objectifs_planete[premier['id']]})"


# --- Journal (en mémoire : ce que Bogam a fait récemment) -------------------------------

journal: list[str] = []
_derniere_decision: dict[tuple[str, str], str] = {}  # (planète, page) -> dernière raison notée, pour ne pas répéter la même ligne
etat_lecture = {"texte": "", "en_cours": False}


def noter(texte: str, source: str = "Constructions") -> None:
    journal.insert(0, time.strftime("%d/%m %H:%M") + " — " + texte)
    del journal[JOURNAL_MAX:]
    journal_commun.ajouter(source, texte)


# --- Actions dans le jeu ----------------------------------------------------------------


async def lire_tout(contexte, hote: str) -> int:
    """Lit toutes les planètes et leurs bâtiments (3 pages par planète) et met le catalogue à jour. Renvoie le nombre de planètes."""
    page = await contexte.new_page()
    try:
        await page.goto(adresse_page(hote, "supplies"), wait_until="load", timeout=45000)
        verifier_jeu(page, hote)
        planetes = await lire_planetes(page)
        sortie = []
        for i, p in enumerate(planetes, 1):
            etat_lecture["texte"] = f"Lecture de la planète {i}/{len(planetes)} : {p['nom']}…"
            batiments = []
            for nom_page, _, _ in PAGES:
                await humain.pause(1.0, 2.5)
                await page.goto(adresse_page(hote, nom_page, p["cp"]), wait_until="load", timeout=45000)
                verifier_jeu(page, hote)
                lu = await lire_page(page)
                batiments += [
                    {"id": b["id"], "nom": b["nom"], "page": nom_page, "niveau": b["niveau"]}
                    for b in lu["batiments"] if b["niveau"] is not None
                ]
            sortie.append({**p, "batiments": batiments})
        if sortie:
            enregistrer_catalogue(sortie)
        return len(sortie)
    finally:
        await page.close()


async def passage(contexte, hote: str, seulement: set[str] | None = None) -> int:
    """Un passage : pour chaque planète à gérer, construit ce qui doit l'être. Renvoie le nombre de constructions lancées.
    `seulement` : identifiants (cp) des seules planètes à regarder (banque flotte, dépense) ; None = toutes."""
    a_gerer = {cp: o for cp, o in planetes_a_gerer().items() if seulement is None or cp in seulement}
    if not a_gerer:
        return 0
    cat = {p["cp"]: p for p in catalogue()["planetes"]}
    lancees = 0
    page = await contexte.new_page()
    try:
        # Échauffement comme la lecture complète (qui, elle, a toujours réussi) : première page du jeu SANS planète choisie.
        # OBSERVÉ : aller directement sur une planète dans un navigateur neuf faisait naviguer la page pendant la lecture.
        await page.goto(adresse_page(hote, "supplies"), wait_until="load", timeout=45000)
        verifier_jeu(page, hote)
        for cp, objs in a_gerer.items():
            planete = cat.get(cp)
            if planete is None:
                continue
            ordre = [b["id"] for b in planete.get("batiments", [])]
            pages_utiles = [
                nom for nom, _, _ in PAGES
                if any(b["page"] == nom and objs.get(b["id"]) for b in planete.get("batiments", []))
            ]
            for nom_page in pages_utiles:
                await humain.pause(1.0, 2.5)
                await page.goto(adresse_page(hote, nom_page, cp), wait_until="load", timeout=45000)
                verifier_jeu(page, hote)
                lu = await lire_page(page)
                choix, raison = choisir(lu["batiments"], objs, ordre, lu["files"], FILE_DE_PAGE[nom_page])
                if choix is None:
                    if _derniere_decision.get((cp, nom_page)) != raison:  # une ligne seulement quand la situation change
                        _derniere_decision[(cp, nom_page)] = raison
                        noter(f"{planete['nom']} ({TITRE_PAGE[nom_page]}) : rien à construire — {raison}.")
                    continue
                _derniere_decision.pop((cp, nom_page), None)
                bouton = page.locator(f"li.technology[data-technology='{choix['id']}'] button.upgrade")
                if await bouton.count() != 1:
                    noter(f"{planete['nom']} : bouton introuvable pour {choix['nom']}, rien fait.")
                    continue
                await humain.pause()
                await bouton.click(timeout=8000)
                await page.wait_for_timeout(3000)
                # On recharge la page pour lire l'état réel. OBSERVÉ (28/11/2026) : une amélioration de bas niveau dure
                # environ 1 seconde ; la file est alors déjà libre et le niveau a monté (Centrale solaire 2 → 3), MAIS le
                # jeu n'actualise parfois le niveau qu'à la requête suivante : on relit donc une seconde fois avant de conclure.
                occupee, apres, motif = False, None, ""
                try:
                    for controle in range(2):
                        await recharger(page)
                        verif = await lire_page(page)
                        apres = next((b["niveau"] for b in verif["batiments"] if b["id"] == choix["id"]), None)
                        occupee = verif["files"].get(FILE_DE_PAGE[nom_page]) == "occupee"
                        if occupee or (apres is not None and apres > choix["niveau"]):
                            break
                        if controle == 0:
                            await page.wait_for_timeout(3000)
                except SessionPerdue:
                    raise
                except Exception as erreur:  # la vérification ne doit jamais interrompre le passage (le clic est fait)
                    motif = (str(erreur).splitlines() or [""])[0][:100]
                if occupee or (apres is not None and apres > choix["niveau"]):
                    lancees += 1
                    suite = "en cours" if occupee else f"terminée, niveau {apres}"
                    noter(f"{planete['nom']} ({TITRE_PAGE[nom_page]}) : construction lancée ({suite}) — {raison}.")
                elif motif:
                    noter(f"{planete['nom']} : clic sur {choix['nom']} fait, mais la vérification a échoué ({motif}) : à vérifier dans le jeu.")
                else:
                    noter(f"{planete['nom']} : clic sur {choix['nom']} fait, mais ni construction en cours ni niveau en hausse : à vérifier dans le jeu.")
    finally:
        await page.close()
    return lancees
