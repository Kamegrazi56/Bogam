"""Découverte des formes de vie : Bogam envoie des vaisseaux d'exploration depuis les planètes choisies, dans la vue Galaxie.

Ce qui a été OBSERVÉ sur le vrai jeu (univers Galileo, 29/11/2026, avec l'accord de l'utilisateur : un vaisseau envoyé à la
main en position 1 du système 2:179, depuis la planète active « Colonie » 2:179:15) :
- la page `component=galaxy` (avec `&cp=<cp>` pour choisir la planète de départ) s'ouvre sur le système de cette planète
  (`window.galaxy`, `window.system`). Chacune des 15 lignes `#galaxyContent .galaxyRow#galaxyRow<position>` a, dans sa
  cellule d'action, soit un lien `a.planetDiscover.position<position>` (on peut envoyer), soit une pastille
  `.planetDiscoverUnavailable` dont le `title` donne la raison (par ex. « Un vaisseau d'exploration est déjà en route pour
  cette planète. ») ;
- le lien envoie `POST …component=fleetdispatch&action=sendDiscoveryFleet` (galaxy, system, position, token) ; la réponse
  JSON contient `response.success`, `response.shipsSent` et `response.discovery.canSendDiscovery` (true, sinon la raison) ;
  la page ne se recharge pas : le lien de la position devient une pastille « déjà en route ». Le compteur « Découvertes »
  de l'en-tête de la galaxie monte de 1 ;
- la mission apparaît dans `component=movement` sous le nom « Rechercher des formes de vie » (`data-mission-type="18"`),
  avec pour départ la planète active et pour destination la position visée ; le vaisseau revient seul ;
- chaque envoi occupe un slot de flotte (`slots` passe de 9 à 10 dans la réponse) ;
- les positions des planètes du joueur ont aussi un lien : Bogam ne les utilise pas (le nom du joueur de la ligne est le sien) ;
- `window.showDiscoveryWarning` vaut false ici ; s'il valait true, le jeu demanderait une confirmation : Bogam ne fait alors rien.

Règle : l'utilisateur choisit les planètes de départ et, pour chacune, le nombre maximum de vaisseaux envoyés par passage
(case vide : 1). À chaque passage, pour chaque planète choisie, Bogam ouvre la vue Galaxie, vérifie qu'elle montre bien le
système de la planète, puis clique sur le lien de découverte des positions libres, dans l'ordre (1 à 15), sans dépasser le
maximum. Après chaque clic il vérifie que le jeu a bien pris l'envoi ; sinon il s'arrête pour cette planète. Les lunes ne
sont pas gérées.
"""
import re
import time

from . import construction, humain, reglages
from . import journal as journal_commun

FICHIER = "decouverte_vie.json"
MAX_PAR_PLANETE = 15  # un système a 15 positions
PAR_DEFAUT = 1
JOURNAL_MAX = 30

_SCRIPT_SYSTEME = """
() => {
  const t = s => (s || '').replace(/\\s+/g, ' ').trim();
  const meta = document.querySelector('meta[name=ogame-player-name]');
  const lignes = [...document.querySelectorAll('#galaxyContent .galaxyRow[id^=galaxyRow]')].map(r => {
    const indispo = r.querySelector('.planetDiscoverUnavailable');
    const joueur = r.querySelector('.cellPlayerName');
    return {
      position: parseInt(r.id.replace('galaxyRow', ''), 10),
      lien: r.querySelectorAll('a.planetDiscover').length === 1,
      raison: indispo ? t(indispo.getAttribute('data-tooltip-title') || indispo.getAttribute('title')) : '',
      joueur: t(joueur ? joueur.textContent : ''),
    };
  });
  return {
    galaxie: window.galaxy, systeme: window.system, moi: meta ? t(meta.content) : '',
    avertissement: window.showDiscoveryWarning === true, lignes,
  };
}
"""

# --- Réglages ---------------------------------------------------------------------------------


def reglage() -> dict:
    """{"planetes": [cp, ...], "max_par_planete": {cp: nombre}} — les valeurs invalides du fichier sont ignorées.
    Une planète absente de `max_par_planete` n'envoie que PAR_DEFAUT vaisseau par passage."""
    f = reglages._lire_fichier(FICHIER)
    brutes = f.get("planetes") if isinstance(f.get("planetes"), list) else []
    planetes = list(dict.fromkeys(str(cp) for cp in brutes if isinstance(cp, (str, int)) and str(cp).isdigit()))
    brut_max = f.get("max_par_planete") if isinstance(f.get("max_par_planete"), dict) else {}
    maxima = {
        cp: n for cp in planetes
        if isinstance(n := brut_max.get(cp), int) and not isinstance(n, bool) and 1 <= n <= MAX_PAR_PLANETE
    }
    return {"planetes": planetes, "max_par_planete": maxima}


def enregistrer(saisie: dict, planetes: list[str]) -> None:
    """`saisie` : {"max-<cp>": "texte"} (case vide : 1 vaisseau) ; `planetes` : cp cochés.

    Refuse tout (rien d'écrit) si une valeur est mauvaise. Seules les planètes lues dans le jeu (catalogue des
    constructions) sont acceptées."""
    connues = {p["cp"]: p["nom"] for p in construction.catalogue()["planetes"]}
    choisies = list(dict.fromkeys(str(cp) for cp in planetes))
    erreurs = []
    if any(cp not in connues for cp in choisies):
        erreurs.append("Planète de départ inconnue : lisez d'abord vos planètes (page Constructions).")
    maxima = {}
    for cp in choisies:
        texte = str(saisie.get(f"max-{cp}", "")).strip()
        if not texte:
            continue
        if not texte.isascii() or not texte.isdigit() or not 1 <= int(texte) <= MAX_PAR_PLANETE:
            erreurs.append(f"{connues.get(cp, cp)} : nombre maximum de vaisseaux par passage, un entier de 1 à {MAX_PAR_PLANETE}, ou la case vide.")
            continue
        maxima[cp] = int(texte)
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    donnees = reglages._lire_fichier(FICHIER)
    ordre = [cp for cp in connues if cp in choisies]  # ordre de la liste des planètes
    donnees.update(planetes=ordre, max_par_planete={cp: maxima[cp] for cp in ordre if cp in maxima})
    reglages._ecrire_fichier(FICHIER, donnees)
    _derniere_decision.clear()


def planetes_connues() -> list[dict]:
    """Planètes lues dans le jeu : [{cp, nom, coord}]."""
    return [{k: p.get(k, "") for k in ("cp", "nom", "coord")} for p in construction.catalogue()["planetes"]]


def valeurs_formulaire(saisie: dict | None = None, planetes: list[str] | None = None) -> dict:
    """Ce que le formulaire affiche : la saisie refusée (si elle existe) sinon les valeurs enregistrées."""
    r = reglage()
    return {
        "planetes": planetes if planetes is not None else r["planetes"],
        "max": {p["cp"]: (saisie or {}).get(f"max-{p['cp']}", str(r["max_par_planete"].get(p["cp"], ""))) for p in planetes_connues()},
    }


def a_lancer() -> bool:
    """Y a-t-il de quoi envoyer ? Il faut au moins une planète de départ."""
    return bool(reglage()["planetes"])


# --- Journal (en mémoire : ce que Bogam a fait récemment) ---------------------------------------

journal: list[str] = []
_derniere_decision: dict[str, str] = {}  # planète -> dernière raison notée, pour ne pas répéter la même ligne


def noter(texte: str) -> None:
    journal.insert(0, time.strftime("%d/%m %H:%M") + " — " + texte)
    del journal[JOURNAL_MAX:]
    journal_commun.ajouter("Découverte formes de vie", texte)


def _noter_si_change(cle: str, texte: str) -> None:
    if _derniere_decision.get(cle) != texte:  # une ligne seulement quand la situation change
        _derniere_decision[cle] = texte
        noter(texte)


# --- Décision (sans navigateur : facile à tester) -----------------------------------------------


def _est_a_moi(ligne: dict, moi: str) -> bool:
    nom = (ligne.get("joueur") or "").strip()
    return bool(moi) and (nom == moi or nom.startswith(moi + " "))


def choisir(lu: dict | None, coord: str, limite: int) -> tuple[list[int], str]:
    """Quelles positions viser dans ce système ? Renvoie (positions dans l'ordre, explication si la liste est vide)."""
    if not isinstance(lu, dict) or not isinstance(lu.get("lignes"), list) or not lu["lignes"]:
        return [], "la vue Galaxie n'a pas pu être lue : rien n'est fait"
    m = re.search(r"(\d+):(\d+):\d+", coord or "")
    if not m or (lu.get("galaxie"), lu.get("systeme")) != (int(m.group(1)), int(m.group(2))):
        return [], f"la vue Galaxie ne montre pas le système de la planète ({lu.get('galaxie')}:{lu.get('systeme')} au lieu de {coord}) : rien n'est fait"
    if lu.get("avertissement"):
        return [], "le jeu demande une confirmation avant chaque envoi : rien n'est fait"
    libres = sorted(l["position"] for l in lu["lignes"]
                    if l.get("lien") and not _est_a_moi(l, lu.get("moi", "")) and isinstance(l.get("position"), int))
    if not libres:
        raisons = [l["raison"] for l in lu["lignes"] if l.get("raison")]
        if not raisons:  # ni lien ni pastille : la page n'est pas (ou pas entièrement) chargée, ou la découverte n'est pas proposée
            return [], "le jeu ne propose aucune découverte sur cette page (chargement incomplet ou recherche non débloquée) : rien n'est fait"
        return [], f"aucune position disponible ({raisons[0].strip()})"
    return libres[:limite], ""


# --- Actions dans le jeu ------------------------------------------------------------------------


async def lire_systeme(page) -> dict:
    return await construction._evaluer(page, _SCRIPT_SYSTEME)


async def envoyer_une(page, position: int) -> bool:
    """Clique sur le lien de découverte de la position. Renvoie True si le jeu a pris l'envoi (le lien est remplacé par
    la pastille « déjà en route »)."""
    lien = page.locator(f"#galaxyContent a.planetDiscover.position{position}")
    if await lien.count() != 1:
        return False
    await lien.click(timeout=8000)
    try:
        await page.locator(f"#galaxyRow{position} .planetDiscoverUnavailable").wait_for(state="attached", timeout=10000)
    except Exception:
        return False
    return True


async def passage(contexte, hote: str) -> int:
    """Un passage : envoie des vaisseaux d'exploration depuis chaque planète réglée. Renvoie le nombre envoyé."""
    r = reglage()
    if not r["planetes"]:
        return 0
    cat = {p["cp"]: p for p in construction.catalogue()["planetes"]}
    envoyes = 0
    page = await contexte.new_page()
    try:
        # Échauffement comme pour les constructions : première page du jeu SANS planète choisie.
        await page.goto(construction.adresse_page(hote, "galaxy"), wait_until="load", timeout=45000)
        construction.verifier_jeu(page, hote)
        for cp in r["planetes"]:
            planete = cat.get(cp)
            if planete is None:
                continue
            nom, coord = planete["nom"], planete.get("coord", "")
            limite = r["max_par_planete"].get(cp, PAR_DEFAUT)
            await humain.pause(1.0, 2.5)
            await page.goto(construction.adresse_page(hote, "galaxy", cp), wait_until="load", timeout=45000)
            construction.verifier_jeu(page, hote)
            try:
                # OBSERVÉ (29/11/2026, premier essai réel du bot) : au chargement, les 15 lignes existent mais leurs cellules sont
                # vides ; le jeu les remplit un instant après (requête `fetchSolarSystemData`). On attend donc les pastilles
                # de découverte (lien ou « déjà en route »), pas seulement les lignes.
                await page.wait_for_selector("#galaxyContent .cellAction .planetDiscoverIcons", state="attached", timeout=20000)
            except Exception:
                pass  # la lecture suivante dira que la découverte n'est pas proposée ou que la page n'est pas chargée
            lu = await lire_systeme(page)
            positions, raison = choisir(lu, coord, limite)
            if not positions:
                _noter_si_change(cp, f"{nom} : rien envoyé — {raison}.")
                continue
            _derniere_decision.pop(cp, None)
            depuis_cette_planete = 0
            for position in positions:
                await humain.pause()
                if await envoyer_une(page, position):
                    envoyes += 1
                    depuis_cette_planete += 1
                    noter(f"{nom} : vaisseau d'exploration envoyé en [{lu['galaxie']}:{lu['systeme']}:{position}] ({depuis_cette_planete}/{limite}).")
                else:
                    noter(f"{nom} : clic sur la position {position} fait, mais le jeu n'a pas confirmé l'envoi : plus rien n'est envoyé depuis cette planète, à vérifier dans le jeu.")
                    break
    finally:
        await page.close()
    return envoyes
