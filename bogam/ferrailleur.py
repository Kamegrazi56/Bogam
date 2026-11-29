"""Ferrailleur (Marchands) : Bogam ferraille les vaisseaux en trop, en gardant le nombre voulu sur chaque planète.

Ce que le joueur a demandé (GRAZI-88) : « Marchand → Ferrailleur : on voit la liste des vaisseaux de la planète, avec un champ de
texte pour écrire le nombre de vaisseaux à ferrailler. Dans les réglages, je veux entrer le nombre de vaisseaux que je souhaite
GARDER sur la planète et le bot ferraille les autres. »

Ce qui a été OBSERVÉ sur le vrai jeu (univers Galileo, 29/11/2026, avec l'accord du joueur : 1 sonde d'espionnage ferraillée à la
main depuis G2-98, rien d'autre) :
- l'adresse est `component=trader&action=scrap` (avec `&cp=<planète>`) ; la vue est `#div_scrap`, construite par le script de la
  page après le chargement. Le menu « Marchands » propose la tuile « Ferrailleur » (`#js_scrap`) ;
- la liste est `#breakerForm` : un onglet « Vaisseaux » (`.scrap_ships`) et un onglet « Installations de défense ». Chaque
  vaisseau est un `#js_anythingSliderShips .item#button<id>` avec `data-quantity` (le nombre présent SUR LA PLANÈTE de la page),
  la classe `on` (il y en a) ou `off` (aucun), et un champ `input#ship_<id>` (`.ship_amount`, `disabled` s'il n'y en a aucun) ;
- quand on quitte le champ (`focusout`), le jeu envoie `POST component=trader&asJson=1` avec `action=scraptrade`, `lastTechId`,
  `trade[<id>]=<nombre>` et le jeton : c'est seulement un CALCUL (réponse `error`, `resources` {metal, crystal, deuterium},
  `techAmount`, `percentage` = 35, `allTechnologies`). Le jeu remet alors la valeur du champ et active le bouton
  `#js_scrapScrapIT` (« Mettre à la ferraille », classe `disabled` en moins) ;
- un clic sur le bouton ouvre `#errorBoxDecision` (« Voulez-vous vraiment envoyer ces vaisseaux/installations de défense à la
  casse ? 1x Sonde d`espionnage », liens `.yes` et `.no`). ATTENTION : le jeu ne branche le « Oui » qu'une fraction de seconde
  après l'ouverture ; un clic immédiat est perdu (rien n'est alors ferraillé). Le « Oui » envoie le même POST avec
  `finishTrade=1` ; la réponse a `error: false`, `success`, `message`, `allTechnologies` (nombres restants, de TOUS les vaisseaux
  de la planète) et `newAjaxToken`. Observé : 1 216 sondes → 1 215, et 350 cristal rendus (35 % du coût) ;
- les quantités changent seules quand des vaisseaux arrivent ou partent : Bogam relit la page à chaque passage.

Règle de Bogam : pour chaque planète réglée, et chaque type de vaisseau pour lequel un nombre à garder est écrit, il ferraille
`présents - à garder` (rien si c'est négatif ou nul). **Case vide = ce type n'est jamais touché.** Bogam n'ajoute aucune
exclusion de lui-même : les vaisseaux qu'on ne veut pas perdre se protègent en laissant leur case vide. Il ne ferraille jamais de
défenses. Il ne touche que la planète choisie (pas les lunes).

Sécurité : un ferraillage ne se rattrape pas. Bogam vérifie la planète de la page, relit les quantités, saisit les nombres puis
vérifie que le jeu les a pris AVANT de valider. Après la validation, il compare ce qui reste avec ce qu'il devait garder : si
le jeu en a pris trop, il se SUSPEND (plus aucun ferraillage) jusqu'à ce que les réglages soient enregistrés de nouveau ou que
Bogam redémarre.
"""
import time

from . import construction, humain, reglages
from . import journal as journal_commun

FICHIER = "ferrailleur.json"
QUANTITE_MAX = 999_999_999
JOURNAL_MAX = 30
TITRE = "Ferrailleur"  # nom de la fonctionnalité, aussi utilisé dans le journal commun
ATTENTE_OUI = 0.8  # secondes : le jeu branche le « Oui » après l'ouverture de la fenêtre (observé)

# OBSERVÉ (29/11/2026) sur la page Ferrailleur : (identifiant du vaisseau, nom affiché par le jeu)
NAVIRES = [
    ("202", "Petit transporteur"), ("203", "Grand transporteur"), ("204", "Chasseur léger"), ("205", "Chasseur lourd"),
    ("206", "Croiseur"), ("207", "Vaisseau de bataille"), ("208", "Vaisseau de colonisation"), ("209", "Recycleur"),
    ("210", "Sonde d'espionnage"), ("211", "Bombardier"), ("212", "Satellite solaire"), ("213", "Destructeur"),
    ("214", "Étoile de la mort"), ("215", "Traqueur"), ("217", "Foreuse"), ("218", "Faucheur"), ("219", "Éclaireur"),
]
NOM_NAVIRE = dict(NAVIRES)

_SCRIPT_ETAT = """
() => {
  const boite = document.getElementById('div_scrap');
  const formulaire = document.getElementById('breakerForm');
  if (!boite || !formulaire) return {present: false};
  const meta = document.querySelector('meta[name=ogame-planet-id]');
  const quantites = {}, saisies = {};
  for (const e of document.querySelectorAll('#js_anythingSliderShips .item[data-technology-id]')) {
    const id = e.getAttribute('data-technology-id');
    const n = parseInt(e.getAttribute('data-quantity'), 10);
    quantites[id] = Number.isNaN(n) ? null : n;
    const champ = document.getElementById('ship_' + id);
    const s = champ ? parseInt(champ.getAttribute('data-quantity'), 10) : 0;
    saisies[id] = Number.isNaN(s) ? 0 : s;
  }
  const bouton = document.getElementById('js_scrapScrapIT');
  return {
    present: true, planete: meta ? meta.content : null, quantites, saisies,
    bouton_actif: !!bouton && !bouton.classList.contains('disabled'),
  };
}
"""

# --- Réglages ---------------------------------------------------------------------------------


def _quantite_valide(valeur) -> int | None:
    return valeur if isinstance(valeur, int) and not isinstance(valeur, bool) and 0 <= valeur <= QUANTITE_MAX else None


def reglage() -> dict:
    """{"garder": {cp: {id_vaisseau: nombre à garder}}} — les valeurs invalides du fichier sont ignorées.
    Un type sans nombre n'est jamais touché ; une planète sans aucun nombre n'est pas visitée."""
    brut = reglages._lire_fichier(FICHIER).get("garder")
    brut = brut if isinstance(brut, dict) else {}
    garder = {}
    for cp, regles in brut.items():
        if not (isinstance(cp, str) and cp.isdigit() and isinstance(regles, dict)):
            continue
        valides = {i: n for i, _ in NAVIRES if (n := _quantite_valide(regles.get(i))) is not None}
        if valides:
            garder[cp] = valides
    return {"garder": garder}


def enregistrer(saisie: dict) -> None:
    """`saisie` : {"garder-<cp>-<id>": "texte"} (case vide : ce type n'est jamais ferraillé sur cette planète).

    Refuse tout (rien d'écrit) si une valeur est mauvaise. Seules les planètes lues dans le jeu (catalogue des
    constructions) sont utilisées. Enregistrer lève aussi la suspension de sécurité."""
    planetes = construction.catalogue()["planetes"]
    erreurs, garder = [], {}
    for p in planetes:
        regles = {}
        for ident, nom in NAVIRES:
            texte = str(saisie.get(f"garder-{p['cp']}-{ident}", "")).strip().replace(" ", "").replace(".", "")
            if not texte:
                continue
            if not texte.isascii() or not texte.isdigit() or int(texte) > QUANTITE_MAX:
                erreurs.append(f"{p['nom']} — {nom} : un nombre entier de 0 à {QUANTITE_MAX:,}".replace(",", " ") + ", ou la case vide.")
                continue
            regles[ident] = int(texte)
        if regles:
            garder[p["cp"]] = regles
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    donnees = reglages._lire_fichier(FICHIER)  # on garde les clés qui ne sont pas dans la page
    donnees["garder"] = garder
    reglages._ecrire_fichier(FICHIER, donnees)
    lever_suspension()
    _derniere_decision.clear()


def planetes_connues() -> list[dict]:
    """Planètes lues dans le jeu : [{cp, nom, coord}]."""
    return [{k: p.get(k, "") for k in ("cp", "nom", "coord")} for p in construction.catalogue()["planetes"]]


def valeurs_formulaire(saisie: dict | None = None) -> dict:
    """Ce que le formulaire affiche : la saisie refusée (si elle existe) sinon les valeurs enregistrées.
    {cp: {id: texte}}."""
    garder = reglage()["garder"]
    return {
        p["cp"]: {i: (saisie or {}).get(f"garder-{p['cp']}-{i}", str(garder.get(p["cp"], {}).get(i, ""))) for i, _ in NAVIRES}
        for p in construction.catalogue()["planetes"]
    }


def a_lancer() -> bool:
    """Y a-t-il de quoi ferrailler ? Il faut au moins un nombre à garder sur une planète connue (et pas de suspension)."""
    connues = {p["cp"] for p in construction.catalogue()["planetes"]}
    return any(cp in connues for cp in reglage()["garder"]) and not suspension["raison"]


# --- Suivi en mémoire : suspension et journal ---------------------------------------------------

journal: list[str] = []
suspension = {"raison": ""}
_derniere_decision: dict[str, str] = {}  # planète -> dernière raison notée, pour ne pas répéter la même ligne


def noter(texte: str) -> None:
    journal.insert(0, time.strftime("%d/%m %H:%M") + " — " + texte)
    del journal[JOURNAL_MAX:]
    journal_commun.ajouter(TITRE, texte)


def suspendre(raison: str) -> None:
    suspension["raison"] = raison
    noter(f"SUSPENDU : {raison} Rien ne sera plus ferraillé tant que les réglages ne sont pas enregistrés de nouveau.")


def lever_suspension() -> None:
    suspension["raison"] = ""


def _noter_si_change(cle: str, texte: str) -> None:
    if _derniere_decision.get(cle) != texte:  # une ligne seulement quand la situation change
        _derniere_decision[cle] = texte
        noter(texte)


# --- Décision (sans navigateur : facile à tester) -----------------------------------------------


def decider(lu: dict | None, cp: str, garder: dict[str, int]) -> tuple[dict[str, int], str]:
    """Renvoie ({id: nombre à ferrailler}, explication). Le dictionnaire est vide s'il n'y a rien à faire (avec la raison)."""
    if not isinstance(lu, dict) or not lu.get("present"):
        return {}, "la page Ferrailleur n'a pas pu être lue : rien n'est fait"
    if str(lu.get("planete")) != str(cp):
        return {}, f"la planète de la page ({lu.get('planete')}) n'est pas celle du réglage ({cp}) : rien n'est fait"
    quantites = lu.get("quantites") if isinstance(lu.get("quantites"), dict) else {}
    plan = {}
    for ident, _ in NAVIRES:
        if ident not in garder:
            continue  # case vide : jamais touché
        presents = quantites.get(ident)
        if not isinstance(presents, int) or isinstance(presents, bool) or presents < 0:
            continue
        if presents > garder[ident]:
            plan[ident] = presents - garder[ident]
    if not plan:
        return {}, "rien à ferrailler : il y a au plus le nombre à garder"
    texte = ", ".join(f"{n} {NOM_NAVIRE[i].lower()}" for i, n in plan.items())
    return plan, f"à ferrailler : {texte}"


def saisie_conforme(lu: dict | None, plan: dict[str, int]) -> bool:
    """Après la saisie : le jeu a pris exactement les nombres du plan (et aucun autre) et a dégrisé le bouton."""
    if not isinstance(lu, dict) or not lu.get("bouton_actif"):
        return False
    saisies = lu.get("saisies") if isinstance(lu.get("saisies"), dict) else {}
    return all(saisies.get(i, 0) == plan.get(i, 0) for i in set(saisies) | set(plan))


def reste_conforme(reponse: dict | None, garder: dict[str, int]) -> list[str]:
    """Types dont il reste MOINS que le nombre à garder après le ferraillage (le jeu en a pris trop) ; vide si tout va bien."""
    restants = (reponse or {}).get("allTechnologies")
    restants = restants if isinstance(restants, dict) else {}
    trop = []
    for ident, minimum in garder.items():
        valeur = restants.get(ident)
        amount = valeur.get("amount") if isinstance(valeur, dict) else None
        if isinstance(amount, (int, float)) and not isinstance(amount, bool) and int(amount) < minimum:
            trop.append(NOM_NAVIRE.get(ident, ident))
    return trop


def message(reponse: dict | None) -> str:
    """Message du jeu, nettoyé (une ligne courte)."""
    texte = str((reponse or {}).get("message") or "") if isinstance(reponse, dict) else ""
    return " ".join(texte.split())[:200]


# --- Actions dans le jeu ------------------------------------------------------------------------


def adresse_ferrailleur(hote: str, cp: str) -> str:
    return construction.adresse_page(hote, "trader", cp) + "&action=scrap"


async def lire_etat(page) -> dict:
    return await construction._evaluer(page, _SCRIPT_ETAT)


async def ouvrir_et_lire(page, hote: str, cp: str) -> dict:
    """Ouvre Marchands → Ferrailleur pour cette planète, attend que la liste soit affichée, puis la lit."""
    await page.goto(adresse_ferrailleur(hote, cp), wait_until="load", timeout=45000)
    construction.verifier_jeu(page, hote)
    try:
        # OBSERVÉ : la vue est construite par le script de la page après le chargement ; on attend la liste des vaisseaux.
        await page.wait_for_selector("#div_scrap #js_anythingSliderShips .item", state="attached", timeout=20000)
    except Exception:
        pass  # la lecture dira que la page n'a pas pu être lue
    return await lire_etat(page)


def _calcul(r) -> bool:
    donnees = r.request.post_data or ""
    return r.request.method == "POST" and "component=trader" in r.url and "action=scraptrade" in donnees and "finishTrade" not in donnees


def _validation(r) -> bool:
    donnees = r.request.post_data or ""
    return r.request.method == "POST" and "component=trader" in r.url and "action=scraptrade" in donnees and "finishTrade=1" in donnees


async def saisir(page, plan: dict[str, int]) -> dict:
    """Écrit chaque nombre dans le champ du vaisseau, puis quitte le champ : le jeu calcule l'offre. Relit la page ensuite."""
    for ident, nombre in plan.items():
        champ = page.locator(f"#ship_{ident}")
        if await champ.count() != 1:
            return {"present": False}
        async with page.expect_response(_calcul, timeout=20000):
            await champ.click(timeout=8000)
            await champ.fill(str(nombre), timeout=8000)
            await champ.blur()
        await page.wait_for_timeout(400)
    return await lire_etat(page)


async def valider(page) -> dict | None:
    """Clique sur « Mettre à la ferraille », attend la fenêtre de confirmation, répond « Oui » et renvoie la réponse du jeu
    (None si le jeu n'a rien répondu d'exploitable). Ne clique jamais sur autre chose."""
    await page.locator("#js_scrapScrapIT").click(timeout=8000)
    await page.wait_for_selector("#errorBoxDecision .yes", state="visible", timeout=8000)
    await page.wait_for_timeout(int(ATTENTE_OUI * 1000))  # OBSERVÉ : un « Oui » cliqué tout de suite est perdu
    async with page.expect_response(_validation, timeout=20000) as info:
        await page.locator("#errorBoxDecision .yes").click(timeout=8000)
    try:
        reponse = await (await info.value).json()
    except Exception:
        return None
    return reponse if isinstance(reponse, dict) else None


async def passage(contexte, hote: str) -> int:
    """Un passage : pour chaque planète réglée, ferraille ce qui dépasse le nombre à garder. Renvoie le nombre de
    vaisseaux ferraillés (tous types confondus)."""
    garder = reglage()["garder"]
    planetes = [p for p in construction.catalogue()["planetes"] if p["cp"] in garder]
    total = 0
    page = await contexte.new_page()
    try:
        # Échauffement comme pour les constructions : première page du jeu SANS planète choisie.
        await page.goto(construction.adresse_page(hote, "trader"), wait_until="load", timeout=45000)
        construction.verifier_jeu(page, hote)
        for planete in planetes:
            if suspension["raison"]:
                break
            cp, nom, regles = planete["cp"], planete["nom"], garder[planete["cp"]]
            await humain.pause(1.0, 2.5)
            lu = await ouvrir_et_lire(page, hote, cp)
            plan, raison = decider(lu, cp, regles)
            if not plan:
                _noter_si_change(cp, f"{nom} : {raison}.")
                continue
            _derniere_decision.pop(cp, None)
            await humain.pause()
            lu = await saisir(page, plan)
            if not saisie_conforme(lu, plan):
                _noter_si_change(cp, f"{nom} : le jeu n'a pas pris les nombres saisis ou « Mettre à la ferraille » reste grisé : rien n'est ferraillé.")
                continue
            await humain.pause()
            reponse = await valider(page)
            if not isinstance(reponse, dict) or reponse.get("error") or reponse.get("success") is False:
                noter(f"{nom} : le jeu n'a pas accepté le ferraillage ({message(reponse) or 'pas de réponse exploitable'}) : à vérifier dans le jeu.")
                continue
            nombre = sum(plan.values())
            total += nombre
            detail = ", ".join(f"{n} {NOM_NAVIRE[i].lower()}" for i, n in plan.items())
            noter(f"{nom} : {nombre} vaisseau(x) ferraillé(s) ({detail}).")
            trop = reste_conforme(reponse, regles)
            if trop:
                suspendre(f"{nom} : il reste moins que le nombre à garder pour {', '.join(trop)}.")
        return total
    finally:
        await page.close()
