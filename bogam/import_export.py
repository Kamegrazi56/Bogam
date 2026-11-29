"""Import / export (Marchands) : Bogam paie l'offre du jour avec une ressource choisie, puis récupère l'objet.

Ce que le joueur a demandé (GRAZI-87) : « Marchands → Import/export → Attribuer une ressource → Payer → Récupérer. Dans
l'interface je définis une planète et la ressource à utiliser et le bot récupère automatiquement. »

Ce qui a été OBSERVÉ sur le vrai jeu (univers Galileo, 29/11/2026, lecture seule : RIEN n'a été acheté ni cliqué) :
- l'adresse de la page est `component=trader&action=importexport` (avec `&cp=<planète>` pour choisir la planète) ; le menu
  « Marchands » ouvre `component=trader`, dont la tuile « Import / export » (`#js_importexport`) charge cette même vue ;
- la vue est `#div_importexport` : « Offre du jour » (`.left_box`, prix dans `.js_import_price`, ex. « 51.261 », total
  attribué dans `.js_sum_price`) et « Échanger » (`.right_box`) ;
- le paiement : onglets Planète / Lune / Honneur (`a.source.planet|moon|honor`), la planète source (`li.selected` dans
  `ul.planet.active`, attribut `data-planetid`) et un tableau Métal / Cristal / Deutérium avec une valeur par unité
  (`window.multiplier` : métal 1, cristal 1,5, deutérium 3). Chaque ressource a une case de saisie (`.js_metal`,
  `.js_crystal`, `.js_deuterium`), un maximum utile (`.max_planet_metal`... : la planète en a 236 millions de métal, mais la page
  affiche 51.261 = le prix : le maximum est plafonné à ce qu'il faut pour payer ; un chiffre plus bas veut donc dire « pas assez »)
  et un bouton « >> » (`.js_slider<Métal|
  Crystal|Deuterium>Max`, « Enchérir autant que nécessaire/possible ») ;
- le bouton « Payer » (`.right_box .pay`) est grisé (`disabled`) tant que le total attribué n'atteint pas le prix. Le code du jeu
  (`traderObj.submitImportExport`) envoie alors `POST component=trader&asJson=1` avec `action=importExportTrade` ;
- ensuite, le jeu montre `.bargain_overlay` avec deux liens : « Prendre l'objet » (`.import_bargain.take`, envoie
  `action=importExportTakeItem`) et « Échanger » (`.import_bargain.change`), qui COÛTE 500 d'antimatière (`importChangeCost`).

Ce qui N'A PAS été observé (le joueur a demandé de ne rien acheter ; il validera avec le bot) : la réponse réelle du jeu au
paiement et à la récupération, l'aspect de la page quand il n'y a plus d'offre, et ce que montre la page rechargée entre le
paiement et la récupération. Le code ci-dessous suit donc ce que le code du jeu lui-même attend.

Règles de Bogam : il ne clique JAMAIS sur « Échanger » (antimatière). Il ne paie qu'avec la ressource choisie, sur la planète
choisie, et seulement si la planète en a assez pour atteindre le prix. Un seul achat par passage. Si l'objet est déjà payé et
attend d'être récupéré (le jeu montre alors « Prendre l'objet » dès l'ouverture), il le récupère sans repayer.
"""
import math
import re
import time

from . import construction, humain, reglages
from . import journal as journal_commun

FICHIER = "import_export.json"
JOURNAL_MAX = 30
TITRE = "Import / export"  # nom de la fonctionnalité, aussi utilisé dans le journal commun

# ressource -> (libellé, valeur par unité si la page ne la donne pas, nom du bouton « >> » dans la page)
RESSOURCES = {
    "metal": ("Métal", 1.0, "Metal"),
    "crystal": ("Cristal", 1.5, "Crystal"),
    "deuterium": ("Deutérium", 3.0, "Deuterium"),
}

_SCRIPT_ETAT = """
() => {
  const t = s => (s || '').replace(/\\s+/g, ' ').trim();
  const visible = e => !!e && getComputedStyle(e).display !== 'none' && !e.classList.contains('hidden');
  const boite = document.getElementById('div_importexport');
  if (!boite) return {present: false};
  const prix = boite.querySelector('.js_import_price');
  const payer = boite.querySelector('.right_box .pay');
  const choisie = boite.querySelector('ul.planet.active li.selected');
  const onglet = boite.querySelector('a.source.selected');
  const total = boite.querySelector('.js_sum_price');
  const maxi = {};
  for (const r of ['metal', 'crystal', 'deuterium']) {
    const e = boite.querySelector('.max_planet_' + r);
    maxi[r] = e ? t(e.textContent) : null;
  }
  const mult = (typeof multiplier === 'object' && multiplier) ? multiplier : {};
  const surcouche = boite.querySelector('.bargain_overlay');
  const prendre = boite.querySelector('.import_bargain.take');
  const texte = boite.querySelector('.got_item_text');
  return {
    present: true,
    prix: prix ? t(prix.textContent) : null,
    total: total ? t(total.textContent) : null,
    payer: !!payer, payer_actif: !!payer && !payer.classList.contains('disabled'),
    planete: choisie ? choisie.getAttribute('data-planetid') : null,
    source: onglet ? (['planet', 'moon', 'honor'].find(c => onglet.classList.contains(c)) || null) : null,
    maxi, multiplicateurs: {metal: mult.metal, crystal: mult.crystal, deuterium: mult.deuterium},
    a_prendre: visible(surcouche) && !!prendre && visible(prendre) && !prendre.classList.contains('disabled'),
    objet_paye: visible(texte) ? t(texte.textContent) : '',
  };
}
"""

# --- Réglages ---------------------------------------------------------------------------------


def reglage() -> dict:
    """{"planete": cp ou "", "ressource": "metal" | "crystal" | "deuterium" ou ""} — les valeurs invalides du fichier sont ignorées."""
    f = reglages._lire_fichier(FICHIER)
    planete, ressource = f.get("planete"), f.get("ressource")
    planete = str(planete) if isinstance(planete, (str, int)) and not isinstance(planete, bool) and str(planete).isdigit() else ""
    return {"planete": planete, "ressource": ressource if ressource in RESSOURCES else ""}


def enregistrer(saisie: dict) -> None:
    """`saisie` : {"planete": cp ("" : aucune), "ressource": "metal" | "crystal" | "deuterium" ("" : aucune)}.

    Refuse tout (rien d'écrit) si une valeur est mauvaise. Seules les planètes lues dans le jeu (catalogue des
    constructions) sont acceptées."""
    connues = {p["cp"] for p in construction.catalogue()["planetes"]}
    planete = str(saisie.get("planete", "")).strip()
    ressource = str(saisie.get("ressource", "")).strip()
    erreurs = []
    if planete and planete not in connues:
        erreurs.append("Planète inconnue : lisez d'abord vos planètes (page Constructions).")
    if ressource and ressource not in RESSOURCES:
        erreurs.append("Ressource inconnue : choisissez Métal, Cristal ou Deutérium.")
    if erreurs:
        raise reglages.ErreurReglages(erreurs)
    reglages._ecrire_fichier(FICHIER, {"planete": planete, "ressource": ressource})
    _derniere_decision.clear()


def planetes_connues() -> list[dict]:
    """Planètes lues dans le jeu : [{cp, nom, coord}]."""
    return [{k: p.get(k, "") for k in ("cp", "nom", "coord")} for p in construction.catalogue()["planetes"]]


def ressources() -> list[tuple[str, str]]:
    """[(identifiant, libellé)] pour la liste déroulante."""
    return [(ident, v[0]) for ident, v in RESSOURCES.items()]


def valeurs_formulaire(saisie: dict | None = None) -> dict:
    """Ce que le formulaire affiche : la saisie refusée (si elle existe) sinon les valeurs enregistrées."""
    r = reglage()
    return {"planete": (saisie or {}).get("planete", r["planete"]), "ressource": (saisie or {}).get("ressource", r["ressource"])}


def a_lancer() -> bool:
    """Y a-t-il de quoi payer ? Il faut une planète ET une ressource."""
    r = reglage()
    return bool(r["planete"] and r["ressource"])


# --- Journal (en mémoire : ce que Bogam a fait récemment) ---------------------------------------

journal: list[str] = []
_derniere_decision: dict[str, str] = {}  # planète -> dernière raison notée, pour ne pas répéter la même ligne


def noter(texte: str) -> None:
    journal.insert(0, time.strftime("%d/%m %H:%M") + " — " + texte)
    del journal[JOURNAL_MAX:]
    journal_commun.ajouter(TITRE, texte)


def _noter_si_change(cle: str, texte: str) -> None:
    if _derniere_decision.get(cle) != texte:  # une ligne seulement quand la situation change
        _derniere_decision[cle] = texte
        noter(texte)


# --- Décision (sans navigateur : facile à tester) -----------------------------------------------


def nombre(texte) -> int | None:
    """« 51.261 » ou « 1 234 » -> 51261 / 1234 (séparateurs de milliers retirés) ; None si ce n'est pas un nombre entier."""
    chiffres = re.sub(r"[\s.,  ]", "", str(texte or ""))
    return int(chiffres) if chiffres.isascii() and chiffres.isdigit() else None


def valeur_unitaire(lu: dict, ressource: str) -> float:
    """Valeur d'une unité de la ressource, lue dans la page (`multiplier`) ou, à défaut, celle observée."""
    brut = (lu.get("multiplicateurs") or {}).get(ressource)
    return float(brut) if isinstance(brut, (int, float)) and not isinstance(brut, bool) and brut > 0 else RESSOURCES[ressource][1]


def quantite_necessaire(prix: int, valeur: float) -> int:
    """Nombre d'unités de la ressource qu'il faut pour atteindre le prix."""
    return math.ceil(prix / valeur)


def decider(lu: dict | None, cp: str, ressource: str) -> tuple[str, str]:
    """Renvoie (action, explication). Actions : "prendre" (objet déjà payé), "payer", ou "rien" (avec la raison)."""
    if not isinstance(lu, dict) or not lu.get("present"):
        return "rien", "la page Import / export n'a pas pu être lue : rien n'est fait"
    if lu.get("a_prendre"):
        return "prendre", "un objet déjà payé attend d'être récupéré"
    if str(lu.get("planete")) != str(cp):
        return "rien", f"la planète choisie dans la page ({lu.get('planete')}) n'est pas celle du réglage ({cp}) : rien n'est fait"
    if lu.get("source") != "planet":
        return "rien", "le paiement n'est pas réglé sur « Planète » : rien n'est fait"
    prix = nombre(lu.get("prix"))
    if prix is None or prix <= 0 or not lu.get("payer"):
        return "rien", "aucune offre à payer pour le moment"
    libelle = RESSOURCES[ressource][0]
    necessaire = quantite_necessaire(prix, valeur_unitaire(lu, ressource))
    disponible = nombre((lu.get("maxi") or {}).get(ressource))
    if disponible is None:
        return "rien", f"la quantité de {libelle.lower()} disponible n'a pas pu être lue : rien n'est fait"
    if disponible < necessaire:
        return "rien", (f"pas assez de {libelle.lower()} sur la planète pour payer l'offre "
                        f"({disponible} disponibles, {necessaire} nécessaires)")
    return "payer", f"l'offre coûte {prix} (soit {necessaire} {libelle.lower()})"


def paiement_pret(lu: dict | None) -> bool:
    """Après l'attribution de la ressource : le total atteint le prix et le jeu a dégrisé « Payer »."""
    if not isinstance(lu, dict) or not lu.get("payer_actif"):
        return False
    prix, total = nombre(lu.get("prix")), nombre(lu.get("total"))
    return prix is not None and prix > 0 and total == prix


def _sans_balises(texte) -> str:
    return re.sub(r"\s+", " ", re.sub(r"<[^>]*>", " ", str(texte or ""))).strip()


def nom_objet(reponse: dict | None) -> str:
    """Nom de l'objet, tiré de la réponse du jeu (texte nettoyé) ; vide si le jeu n'en donne pas."""
    item = (reponse or {}).get("item")
    if not isinstance(item, dict):
        return ""
    return _sans_balises(item.get("title") or item.get("itemText") or "")[:120]


def message(reponse: dict | None) -> str:
    """Message du jeu (succès ou première erreur), nettoyé."""
    if not isinstance(reponse, dict):
        return ""
    if reponse.get("success"):
        return _sans_balises(reponse.get("message"))[:200]
    erreurs = reponse.get("errors")
    premiere = erreurs[0] if isinstance(erreurs, list) and erreurs and isinstance(erreurs[0], dict) else {}
    return _sans_balises(premiere.get("message") or reponse.get("message"))[:200]


# --- Actions dans le jeu ------------------------------------------------------------------------


def adresse_import_export(hote: str, cp: str) -> str:
    return construction.adresse_page(hote, "trader", cp) + "&action=importexport"


async def lire_etat(page) -> dict:
    return await construction._evaluer(page, _SCRIPT_ETAT)


async def ouvrir_et_lire(page, hote: str, cp: str) -> dict:
    """Ouvre Marchands → Import / export pour cette planète, attend que la vue soit affichée, puis la lit."""
    await page.goto(adresse_import_export(hote, cp), wait_until="load", timeout=45000)
    construction.verifier_jeu(page, hote)
    try:
        # OBSERVÉ : la vue est construite par le script de la page après le chargement ; on attend le tableau des ressources.
        await page.wait_for_selector("#div_importexport .table_ressources", state="attached", timeout=20000)
    except Exception:
        pass  # la lecture dira que la page n'a pas pu être lue
    return await lire_etat(page)


async def attribuer(page, ressource: str) -> dict:
    """Clique sur le bouton « >> » de la ressource (« Enchérir autant que nécessaire/possible »), puis relit la page."""
    bouton = page.locator(f"#div_importexport .js_slider{RESSOURCES[ressource][2]}Max")
    if await bouton.count() != 1:
        return {"present": False}
    await bouton.click(timeout=8000)
    await page.wait_for_timeout(500)
    return await lire_etat(page)


def _requete(action: str):
    return lambda r: r.request.method == "POST" and "component=trader" in r.url and f"action={action}" in (r.request.post_data or "")


async def _envoyer(page, selecteur: str, action: str) -> dict | None:
    """Clique sur le lien et renvoie la réponse JSON du jeu à cette action (None si le jeu n'a rien répondu d'exploitable)."""
    async with page.expect_response(_requete(action), timeout=20000) as info:
        await page.locator(selecteur).click(timeout=8000)
    try:
        reponse = await (await info.value).json()
    except Exception:
        return None
    return reponse if isinstance(reponse, dict) else None


async def payer(page) -> dict | None:
    """Clique sur « Payer » (jamais sur autre chose) et renvoie la réponse du jeu."""
    return await _envoyer(page, "#div_importexport .right_box .pay", "importExportTrade")


async def prendre(page) -> dict | None:
    """Clique sur « Prendre l'objet » (jamais sur « Échanger », qui coûte de l'antimatière) et renvoie la réponse du jeu."""
    return await _envoyer(page, "#div_importexport .import_bargain.take", "importExportTakeItem")


async def passage(contexte, hote: str) -> int:
    """Un passage : si une offre est à payer, attribue la ressource, paie, puis récupère l'objet. Renvoie le nombre d'objets
    récupérés (0 ou 1)."""
    r = reglage()
    planete = next((p for p in construction.catalogue()["planetes"] if p["cp"] == r["planete"]), None)
    if planete is None or r["ressource"] not in RESSOURCES:
        return 0
    cp, nom, ressource = planete["cp"], planete["nom"], r["ressource"]
    libelle = RESSOURCES[ressource][0].lower()
    page = await contexte.new_page()
    try:
        # Échauffement comme pour les constructions : première page du jeu SANS planète choisie.
        await page.goto(construction.adresse_page(hote, "trader"), wait_until="load", timeout=45000)
        construction.verifier_jeu(page, hote)
        await humain.pause(1.0, 2.5)
        lu = await ouvrir_et_lire(page, hote, cp)
        action, raison = decider(lu, cp, ressource)
        if action == "rien":
            _noter_si_change(cp, f"{nom} : {raison}.")
            return 0
        _derniere_decision.pop(cp, None)
        if action == "payer":
            await humain.pause()
            lu = await attribuer(page, ressource)
            if not paiement_pret(lu):
                _noter_si_change(cp, f"{nom} : après l'attribution du {libelle}, le total n'atteint pas le prix ou « Payer » reste grisé : rien n'est payé.")
                return 0
            await humain.pause()
            reponse = await payer(page)
            if not (reponse or {}).get("success"):
                _noter_si_change(cp, f"{nom} : le jeu n'a pas accepté le paiement ({message(reponse) or 'pas de réponse exploitable'}) : à vérifier dans le jeu.")
                return 0
            noter(f"{nom} : offre payée avec du {libelle} ({message(reponse) or 'paiement accepté'}).")
            await humain.pause(1.0, 2.5)
        else:
            noter(f"{nom} : {raison}.")
        reponse = await prendre(page)
        if not (reponse or {}).get("success"):
            noter(f"{nom} : objet payé mais pas récupéré ({message(reponse) or 'pas de réponse exploitable'}) : à vérifier dans le jeu "
                  "(le prochain passage essaiera de le récupérer si le jeu le propose encore).")
            return 0
        objet = nom_objet(reponse)
        noter(f"{nom} : objet récupéré{' : ' + objet if objet else ''}.")
        return 1
    finally:
        await page.close()
