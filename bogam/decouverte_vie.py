"""Découverte (artefacts) : Bogam parcourt la galaxie système par système et envoie un vaisseau d'exploration par position.

Ce que le joueur a expliqué (29/11/2026) : cette mission fait gagner des ARTEFACTS ; le jeu envoie toujours UN SEUL vaisseau
par position (le nombre de vaisseaux ne se choisit pas) ; une fois une position découverte, le jeu la bloque pendant plusieurs
jours. Le joueur veut : une planète de départ, un parcours de la galaxie un système après l'autre, et un nombre maximum de
slots (envois) par boucle.

Ce qui a été OBSERVÉ sur le vrai jeu (univers Galileo, 29/11/2026, avec l'accord de l'utilisateur : un vaisseau envoyé à la
main en position 1 du système 2:179, puis un envoi du bot en position 2, depuis la planète « Colonie » 2:179:15) :
- la page `component=galaxy&cp=<cp>&galaxy=<g>&system=<s>` s'ouvre sur ce système (`window.galaxy`, `window.system`, plafond
  `window.maxSystems` = 499). Au chargement, les 15 lignes `#galaxyContent .galaxyRow#galaxyRow<position>` existent mais leurs
  cellules sont VIDES : le jeu les remplit environ 0,3 s plus tard (requête `fetchSolarSystemData`). Une fois remplie, la
  cellule d'action contient une pastille `.planetDiscoverIcons` : soit un lien `a.planetDiscover.position<position>` (envoi
  possible), soit `.planetDiscoverUnavailable` dont le `title` donne la raison (par ex. « Un vaisseau d'exploration est déjà en
  route pour cette planète. ») ;
- l'en-tête de la galaxie donne les slots de flotte du compte : `#slotUsed` et `#slotValue` (par ex. 9 / 26) ;
- le lien envoie `POST …component=fleetdispatch&action=sendDiscoveryFleet` (galaxy, system, position, token) ; la page ne se
  recharge pas : le lien devient la pastille « déjà en route ». Chaque envoi occupe un slot de flotte ;
- la mission apparaît dans `component=movement` sous le nom « Rechercher des formes de vie » (`data-mission-type="18"`), avec
  pour départ la planète active ; le vaisseau revient seul, au bout d'environ 20 minutes ; la position est alors de nouveau
  proposée (aucun blocage de plusieurs jours n'a été vu après ces deux envois : il n'a donc PAS encore été observé) ;
- les positions des planètes du joueur ont aussi un lien : Bogam ne les utilise pas (le nom du joueur de la ligne est le sien) ;
- `window.showDiscoveryWarning` vaut false ici ; s'il valait true, le jeu demanderait une confirmation : Bogam ne fait alors rien.

Règle : Bogam ne compte jamais lui-même les jours de blocage ; il ne clique que sur une position où le jeu propose un lien, et
saute les autres. Le parcours commence au système de la planète de départ, dans sa galaxie, et avance de 1 en 1 (après le
dernier système, retour au 1). À chaque système, Bogam envoie un vaisseau sur chaque position proposée, tant que le maximum de
slots réglé pour la boucle n'est pas atteint et qu'il reste un slot de flotte libre dans le compte. La boucle s'arrête aussi après
MAX_SYSTEMES_PAR_PASSAGE systèmes parcourus. Le système où la boucle s'arrête est gardé (`decouverte_vie_curseur.json`) : la boucle
suivante reprend là. Après chaque clic, Bogam vérifie que le jeu a pris l'envoi ; sinon il arrête la boucle. Les lunes ne sont pas
gérées.
"""
import re
import time

from . import construction, humain, reglages
from . import journal as journal_commun

FICHIER = "decouverte_vie.json"
FICHIER_CURSEUR = "decouverte_vie_curseur.json"
MAX_SLOTS = 99  # plafond du réglage « slots maximum par boucle » (le compte en a moins : on lit les slots libres)
SLOTS_PAR_DEFAUT = 1
MAX_SYSTEMES_PAR_PASSAGE = 60  # garde-fou : systèmes parcourus au plus par boucle (le parcours continue à la boucle suivante)
SYSTEMES_PAR_DEFAUT = 499  # lu dans la page (`window.maxSystems`) ; cette valeur sert si la page ne la donne pas
JOURNAL_MAX = 30

_SCRIPT_SYSTEME = """
() => {
  const t = s => (s || '').replace(/\\s+/g, ' ').trim();
  const nombre = id => { const e = document.getElementById(id); const n = e ? parseInt(t(e.textContent), 10) : NaN; return Number.isNaN(n) ? null : n; };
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
    galaxie: parseInt(window.galaxy, 10), systeme: parseInt(window.system, 10), moi: meta ? t(meta.content) : '',
    systemes_max: parseInt(window.maxSystems, 10) || null,
    slots_utilises: nombre('slotUsed'), slots_max: nombre('slotValue'),
    avertissement: window.showDiscoveryWarning === true, lignes,
  };
}
"""

# --- Réglages ---------------------------------------------------------------------------------


def _slots_valides(valeur) -> int | None:
    return valeur if isinstance(valeur, int) and not isinstance(valeur, bool) and 1 <= valeur <= MAX_SLOTS else None


def reglage() -> dict:
    """{"planete": cp ou "", "max_slots": nombre} — les valeurs invalides du fichier sont ignorées.

    Ancien format (jusqu'au 29/11/2026 : plusieurs planètes, un maximum par planète) : on garde la première planète et son maximum."""
    f = reglages._lire_fichier(FICHIER)
    planete = f.get("planete")
    ancien = f.get("planetes") if isinstance(f.get("planetes"), list) else []
    if not isinstance(planete, (str, int)) or isinstance(planete, bool):
        planete = next((cp for cp in ancien if isinstance(cp, (str, int)) and str(cp).isdigit()), "")
    planete = str(planete) if str(planete).isdigit() else ""
    maxima = f.get("max_par_planete") if isinstance(f.get("max_par_planete"), dict) else {}
    max_slots = _slots_valides(f.get("max_slots")) or _slots_valides(maxima.get(planete)) or SLOTS_PAR_DEFAUT
    return {"planete": planete, "max_slots": max_slots}


def enregistrer(saisie: dict) -> None:
    """`saisie` : {"planete": cp ("" : aucune), "max_slots": "texte" (case vide : 1)}.

    Refuse tout (rien d'écrit) si une valeur est mauvaise. Seules les planètes lues dans le jeu (catalogue des
    constructions) sont acceptées. Changer de planète de départ remet le parcours au système de cette planète."""
    connues = {p["cp"]: p["nom"] for p in construction.catalogue()["planetes"]}
    planete = str(saisie.get("planete", "")).strip()
    texte = str(saisie.get("max_slots", "")).strip()
    erreurs = []
    if planete and planete not in connues:
        erreurs.append("Planète de départ inconnue : lisez d'abord vos planètes (page Constructions).")
    if texte and (not texte.isascii() or not texte.isdigit() or not 1 <= int(texte) <= MAX_SLOTS):
        erreurs.append(f"Slots maximum par boucle : un nombre entier de 1 à {MAX_SLOTS}, ou la case vide ({SLOTS_PAR_DEFAUT}).")
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    if planete != reglage()["planete"]:
        construction._ecrire(FICHIER_CURSEUR, {})  # autre planète de départ : le parcours repart de son système
    reglages._ecrire_fichier(FICHIER, {"planete": planete, "max_slots": int(texte) if texte else SLOTS_PAR_DEFAUT})
    _derniere_decision.clear()


def planetes_connues() -> list[dict]:
    """Planètes lues dans le jeu : [{cp, nom, coord}]."""
    return [{k: p.get(k, "") for k in ("cp", "nom", "coord")} for p in construction.catalogue()["planetes"]]


def valeurs_formulaire(saisie: dict | None = None) -> dict:
    """Ce que le formulaire affiche : la saisie refusée (si elle existe) sinon les valeurs enregistrées."""
    r = reglage()
    return {
        "planete": (saisie or {}).get("planete", r["planete"]),
        "max_slots": (saisie or {}).get("max_slots", str(r["max_slots"])),
    }


def a_lancer() -> bool:
    """Y a-t-il de quoi envoyer ? Il faut une planète de départ."""
    return bool(reglage()["planete"])


# --- Parcours : où la boucle précédente s'est arrêtée --------------------------------------------


def _coord(coord: str) -> tuple[int, int] | None:
    m = re.search(r"(\d+):(\d+):\d+", coord or "")
    return (int(m.group(1)), int(m.group(2))) if m else None


def curseur(cp: str, galaxie: int, depart: int) -> int:
    """Système où reprendre le parcours pour cette planète : celui noté à la fin de la boucle précédente, sinon son système."""
    c = construction._lire(FICHIER_CURSEUR)
    if c.get("cp") == cp and c.get("galaxie") == galaxie and isinstance(c.get("systeme"), int) and c["systeme"] >= 1:
        return c["systeme"]
    return depart


def noter_curseur(cp: str, galaxie: int, systeme: int) -> None:
    construction._ecrire(FICHIER_CURSEUR, {"cp": cp, "galaxie": galaxie, "systeme": systeme})


def suivant(systeme: int, systemes_max: int) -> int:
    """Système suivant ; après le dernier, retour au premier."""
    return systeme + 1 if systeme < systemes_max else 1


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


def slots_libres(lu: dict | None) -> int | None:
    """Slots de flotte libres du compte, ou None si l'en-tête n'a pas pu être lu."""
    if not isinstance(lu, dict):
        return None
    utilises, maxi = lu.get("slots_utilises"), lu.get("slots_max")
    if not all(isinstance(v, int) and not isinstance(v, bool) for v in (utilises, maxi)):
        return None
    return max(0, maxi - utilises)


def lire_positions(lu: dict | None, galaxie: int, systeme: int) -> tuple[list[int] | None, str]:
    """Positions où le jeu propose un envoi dans ce système, dans l'ordre. Renvoie (positions, explication).

    `positions` vaut None quand la page ne permet pas de décider (illisible, mauvais système, confirmation demandée) : la boucle
    s'arrête sans avancer. Une liste vide veut dire « rien à envoyer ici » : la boucle passe au système suivant."""
    if not isinstance(lu, dict) or not isinstance(lu.get("lignes"), list) or not lu["lignes"]:
        return None, "la vue Galaxie n'a pas pu être lue : rien n'est fait"
    if (lu.get("galaxie"), lu.get("systeme")) != (galaxie, systeme):
        return None, f"la vue Galaxie montre {lu.get('galaxie')}:{lu.get('systeme')} au lieu de {galaxie}:{systeme} : rien n'est fait"
    if lu.get("avertissement"):
        return None, "le jeu demande une confirmation avant chaque envoi : rien n'est fait"
    libres = sorted(l["position"] for l in lu["lignes"]
                    if l.get("lien") and not _est_a_moi(l, lu.get("moi", "")) and isinstance(l.get("position"), int))
    if not libres and not any(l.get("raison") or l.get("lien") for l in lu["lignes"]):
        # ni lien ni pastille : la page n'est pas (ou pas entièrement) chargée, ou la découverte n'est pas proposée
        return None, "le jeu ne propose aucune découverte sur cette page (chargement incomplet ou recherche non débloquée) : rien n'est fait"
    return libres, ""


# --- Actions dans le jeu ------------------------------------------------------------------------


def adresse_systeme(hote: str, cp: str, galaxie: int, systeme: int) -> str:
    return construction.adresse_page(hote, "galaxy", cp) + f"&galaxy={galaxie}&system={systeme}"


async def lire_systeme(page) -> dict:
    return await construction._evaluer(page, _SCRIPT_SYSTEME)


async def ouvrir_systeme(page, hote: str, cp: str, galaxie: int, systeme: int) -> dict:
    """Ouvre la vue Galaxie sur ce système, attend que le jeu ait rempli les 15 lignes, puis la lit."""
    await page.goto(adresse_systeme(hote, cp, galaxie, systeme), wait_until="load", timeout=45000)
    construction.verifier_jeu(page, hote)
    try:
        # OBSERVÉ (29/11/2026, premier essai réel du bot) : au chargement, les lignes existent mais leurs cellules sont vides ;
        # on attend donc les pastilles de découverte (lien ou « déjà en route »), pas seulement les lignes.
        await page.wait_for_selector("#galaxyContent .cellAction .planetDiscoverIcons", state="attached", timeout=20000)
    except Exception:
        pass  # la lecture suivante dira que la découverte n'est pas proposée ou que la page n'est pas chargée
    return await lire_systeme(page)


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
    """Une boucle : parcourt les systèmes à partir de l'endroit où la précédente s'est arrêtée et envoie un vaisseau par
    position proposée, sans dépasser le maximum de slots réglé. Renvoie le nombre d'envois."""
    r = reglage()
    planete = next((p for p in construction.catalogue()["planetes"] if p["cp"] == r["planete"]), None)
    if planete is None:
        return 0
    cp, nom = planete["cp"], planete["nom"]
    depart = _coord(planete.get("coord", ""))
    if depart is None:
        _noter_si_change(cp, f"{nom} : coordonnées de la planète inconnues, rien n'est fait (relisez vos planètes).")
        return 0
    galaxie, premier = depart
    systeme = curseur(cp, galaxie, premier)
    debut = systeme
    envoyes = visites = 0
    systemes_max = SYSTEMES_PAR_DEFAUT
    arret = ""
    page = await contexte.new_page()
    try:
        # Échauffement comme pour les constructions : première page du jeu SANS planète choisie.
        await page.goto(construction.adresse_page(hote, "galaxy"), wait_until="load", timeout=45000)
        construction.verifier_jeu(page, hote)
        while visites < MAX_SYSTEMES_PAR_PASSAGE and envoyes < r["max_slots"]:
            await humain.pause(1.0, 2.5)
            lu = await ouvrir_systeme(page, hote, cp, galaxie, systeme)
            visites += 1
            if isinstance(lu, dict) and isinstance(lu.get("systemes_max"), int) and lu["systemes_max"] > 0:
                systemes_max = lu["systemes_max"]
            positions, raison = lire_positions(lu, galaxie, systeme)
            if positions is None:
                arret = raison
                break
            libres = slots_libres(lu)
            if libres is None:
                arret = "les slots de flotte n'ont pas pu être lus : rien n'est fait"
                break
            a_envoyer = positions[:max(0, min(r["max_slots"] - envoyes, libres))]
            if positions and not a_envoyer:
                arret = f"tous les slots de flotte du compte sont pris ({lu['slots_utilises']}/{lu['slots_max']})"
                break
            for position in a_envoyer:
                await humain.pause()
                if not await envoyer_une(page, position):
                    arret = (f"clic sur la position {galaxie}:{systeme}:{position} fait, mais le jeu n'a pas confirmé l'envoi : "
                             "boucle arrêtée, à vérifier dans le jeu")
                    break
                envoyes += 1
                noter(f"{nom} : vaisseau d'exploration envoyé en [{galaxie}:{systeme}:{position}] ({envoyes}/{r['max_slots']}).")
            if arret:
                break
            if len(a_envoyer) < len(positions):
                break  # il reste des positions proposées ici (maximum ou slots atteints) : on reprendra dans ce système
            systeme = suivant(systeme, systemes_max)
        if arret:
            _noter_si_change(cp, f"{nom} : boucle arrêtée au système {galaxie}:{systeme} — {arret}.")
        else:
            _derniere_decision.pop(cp, None)
        noter(f"{nom} : parcours de {galaxie}:{debut} à {galaxie}:{systeme} ({visites} système(s) lu(s)), {envoyes} envoi(s) ; "
              f"reprise au système {galaxie}:{systeme}.")
    finally:
        noter_curseur(cp, galaxie, systeme)
        await page.close()
    return envoyes
