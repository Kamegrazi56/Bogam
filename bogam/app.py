"""Interface web de Bogam : saisie des identifiants et bouton de connexion."""
import asyncio
import contextlib
import re
from pathlib import Path

from fastapi import FastAPI, Form, Request, WebSocket, WebSocketDisconnect
from fastapi.responses import PlainTextResponse, RedirectResponse, Response
from fastapi.templating import Jinja2Templates

from . import banque_flotte, config, construction, decouverte_vie, depense, expeditions, ferrailleur, fonctionnalites, import_export, jeu, lobby, planning, recherche, recherche_vie, regroupement, reglages
from . import journal as journal_commun
from .ecran import decoder, ecran

@contextlib.asynccontextmanager
async def _cycle_de_vie(_app: FastAPI):
    # Redémarrage du conteneur : si on était connecté et qu'un serveur est réglé, on le relance
    # en arrière-plan (l'interface reste disponible pendant l'ouverture du navigateur).
    async def reprise():
        with contextlib.suppress(Exception):  # un échec ne doit jamais empêcher Bogam de démarrer
            await ecran.demarrer_apres_redemarrage()

    tache = asyncio.create_task(reprise())
    try:
        yield
    finally:
        tache.cancel()


app = FastAPI(title="Bogam", lifespan=_cycle_de_vie)
modeles = Jinja2Templates(directory=str(Path(__file__).parent / "templates"))
modeles.env.globals["bot"] = planning.statut  # le bouton On/Off du bandeau, sur toutes les pages

# État affiché dans la page (en mémoire, pour cette première version).
statut = {"etat": "inconnu", "message": "Pas encore de tentative de connexion."}
verrou = asyncio.Lock()  # une seule connexion à la fois


def _retour(retour: str) -> str:
    """Page où revenir après le bouton On/Off : un chemin de ce site seulement (jamais une adresse extérieure)."""
    return retour if re.fullmatch(r"/[A-Za-z0-9/_\-?=&.]*", retour) and not retour.startswith("//") else "/"


@app.post("/bot")
def bouton_bot(etat: str = Form(""), retour: str = Form("/")):
    """Bouton On/Off du bandeau : `etat` = « on » ou « off »."""
    planning.regler_allume(etat == "on")
    journal_commun.ajouter("Bot", "Bot allumé (bouton du bandeau)." if etat == "on" else "Bot éteint (bouton du bandeau).")
    return RedirectResponse(_retour(retour), status_code=303)


@app.get("/")
def accueil(request: Request):
    identifiants = config.charger_identifiants()
    return modeles.TemplateResponse(
        request,
        "index.html",
        {
            "email": identifiants["email"],
            "mot_de_passe_enregistre": bool(identifiants["mot_de_passe"]),
            "statut": statut,
            "en_cours": verrou.locked(),
            "onglet": "connexion",
        },
    )


@app.post("/identifiants")
def enregistrer(email: str = Form(...), mot_de_passe: str = Form("")):
    ancien = config.charger_identifiants()
    # Mot de passe laissé vide : on garde l'ancien (il n'est jamais renvoyé à la page).
    config.enregistrer_identifiants(email.strip(), mot_de_passe or ancien["mot_de_passe"])
    return RedirectResponse("/", status_code=303)


@app.post("/identifiants/effacer")
def effacer():
    config.effacer_identifiants()
    statut.update(etat="inconnu", message="Identifiants et session effacés.")
    return RedirectResponse("/", status_code=303)


@app.post("/connexion")
async def connexion():
    identifiants = config.charger_identifiants()
    if not identifiants["email"] or not identifiants["mot_de_passe"]:
        statut.update(etat="erreur", message="Enregistrez d'abord l'e-mail et le mot de passe.")
        return RedirectResponse("/", status_code=303)
    if verrou.locked():
        return RedirectResponse("/", status_code=303)
    async with verrou:
        statut.update(etat="en_cours", message="Connexion en cours…")
        resultat = await lobby.se_connecter(identifiants["email"], identifiants["mot_de_passe"])
        statut.update(etat=resultat.etat, message=resultat.message)
    return RedirectResponse("/", status_code=303)


# --- Onglet « Écran » : voir le navigateur et le piloter à la main -------------------


@app.get("/ecran")
def page_ecran(request: Request):
    return modeles.TemplateResponse(
        request,
        "ecran.html",
        {"onglet": "ecran", "actif": ecran.actif, "erreur": ecran.erreur, "lancement": ecran.lancement_etat, "rapport_vide": ecran.rapport.vide},
    )


@app.get("/ecran/rapport")
async def rapport_technique():
    """Texte à copier dans la tâche : voir `bogam/rapport.py` pour ce qu'il contient (et ne contient pas)."""
    texte = ecran.rapport.texte()
    if ecran.actif:
        with contextlib.suppress(Exception):  # le diagnostic ne doit jamais empêcher d'obtenir le rapport
            texte += await ecran.structure_lobby()
    return PlainTextResponse(texte, headers={"Cache-Control": "no-store"})


@app.post("/ecran/rapport/effacer")
def rapport_effacer():
    ecran.rapport.effacer()
    return RedirectResponse("/ecran", status_code=303)


@app.post("/ecran/demarrer")
async def ecran_demarrer():
    await ecran.demarrer()
    return RedirectResponse("/ecran", status_code=303)


@app.post("/ecran/arreter")
async def ecran_arreter():
    await ecran.arreter()
    return RedirectResponse("/ecran", status_code=303)


async def _envoyer_images(websocket: WebSocket, file: asyncio.Queue) -> None:
    while True:
        image = await file.get()
        if image is None:  # le navigateur a été fermé
            await websocket.close()
            return
        await websocket.send_bytes(image)


@app.websocket("/ecran/flux")
async def ecran_flux(websocket: WebSocket):
    await websocket.accept()
    if not ecran.actif:
        await websocket.close(code=1008)
        return
    file = await ecran.abonner()
    envoi = asyncio.create_task(_envoyer_images(websocket, file))
    try:
        while True:
            message = decoder(await websocket.receive_text())
            await ecran.evenement(message)
    except WebSocketDisconnect:
        pass
    finally:
        envoi.cancel()
        ecran.desabonner(file)


# --- Onglet « Journal » : ce que le bot a fait ---------------------------------------


JOURNAL_PAR_PAGE = 50
_MOTS_ECHEC = ("échec", "echec", "erreur", "error", "impossible", "refus", "timeout", "illisible", "interrompu")
_MOTS_ALERTE = ("perdue", "perdu", "attaque", "suspendu", "suspendue", "attention", "captcha", "urgence")


def _niveau_ligne(texte: str) -> tuple[str, str]:
    """(classe, libellé) d'une ligne du journal : les échecs et alertes se reconnaissent par un texte et une couleur."""
    bas = texte.lower()
    if any(m in bas for m in _MOTS_ECHEC):
        return "echec", "Échec"
    if any(m in bas for m in _MOTS_ALERTE):
        return "alerte", "Alerte"
    return "", ""


def _couleur_source(source: str) -> int:
    """Numéro de couleur (0 à 5) d'une fonctionnalité : toujours le même pour un même nom."""
    return sum(ord(c) for c in source) % 6


@app.get("/journal")
def page_journal(request: Request, source: str = "", page: int = 1):
    sources = journal_commun.sources()
    source = source if source in sources else ""  # une source inconnue = tout afficher
    toutes = journal_commun.lignes(source)
    pages = max(1, -(-len(toutes) // JOURNAL_PAR_PAGE))
    page = min(max(page, 1), pages)
    lignes = []
    for l in toutes[(page - 1) * JOURNAL_PAR_PAGE:page * JOURNAL_PAR_PAGE]:
        classe, libelle = _niveau_ligne(l["texte"])
        lignes.append({**l, "niveau": classe, "libelle": libelle, "couleur": _couleur_source(l["source"])})
    return modeles.TemplateResponse(
        request, "journal.html",
        {"onglet": "journal", "lignes": lignes, "sources": sources, "source": source, "maximum": journal_commun.MAX,
         "page": page, "pages": pages, "total": len(toutes), "par_page": JOURNAL_PAR_PAGE},
    )


# --- Onglet « Réglages » : fichiers JSON modifiables ---------------------------------


SECTIONS_FONCTIONS = {f["id"]: f for f in fonctionnalites.FONCTIONNALITES}  # chaque fonctionnalité a sa page de réglages
SECTION_PLANNING = {"id": "planning", "titre": "Planning"}  # page à part : une carte par jour, pas un simple champ


def _page_reglages(request: Request, saisies: dict | None = None, erreurs: dict | None = None,
                   message: str = "", code: int = 200, actif: str = ""):
    """`saisies` : ce que l'utilisateur vient de taper (gardé à l'écran si refusé).
    `actif` : section affichée à droite (la première si elle est vide ou inconnue)."""
    menu = [*reglages.SECTIONS, *fonctionnalites.FONCTIONNALITES, SECTION_PLANNING]
    ids = [sec["id"] for sec in menu]
    actif = actif if actif in ids else ids[0]
    contexte = {"onglet": "reglages", "menu": menu, "actif": actif, "erreurs": erreurs or {}, "message": message}
    if actif in SECTIONS_FONCTIONS:
        f = SECTIONS_FONCTIONS[actif]
        contexte.update(  # la carte (interrupteur + délais) : ce qui vient d'être tapé est gardé si c'était refusé
            sec=f, fonction=f, valeurs=(saisies or {}).get("carte") or fonctionnalites.valeurs_formulaire(actif),
            etat_fonction=fonctionnalites.etat(actif), suivi=fonctionnalites.texte_suivi(actif),
            lancement_etat=ecran.lancement_etat, serveur=reglages.serveur(),
        )
    if actif == "constructions":
        cat, obj = construction.catalogue(), construction.objectifs()
        saisie = (saisies or {}).get("constructions") or {}
        contexte.update(
            cat=cat, obj=obj, matrice=construction.matrice(cat, obj["planetes"], saisie),
            journal=construction.journal, lecture=construction.etat_lecture, jeu_ouvert=bool(ecran.actif and ecran.hote_jeu),
        )
    elif actif == "expeditions":
        saisie = (saisies or {}).get("expeditions")
        contexte.update(  # ce qui vient d'être tapé est gardé si c'était refusé
            navires=expeditions.NAVIRES, position=expeditions.POSITION, planetes_connues=expeditions.planetes_connues(),
            exp=expeditions.valeurs_formulaire(saisie["navires"] if saisie else None, saisie["planetes"] if saisie else None),
            slots=expeditions.etat_slots, suspension=expeditions.suspension["raison"], journal_exp=expeditions.journal,
        )
    elif actif == "recherche":
        saisie = (saisies or {}).get("recherche")
        contexte.update(  # ce qui vient d'être tapé est gardé si c'était refusé
            technologies=recherche.TECHNOLOGIES, planetes_connues=recherche.planetes_connues(), niveau_max=recherche.NIVEAU_MAX,
            rech=recherche.valeurs_formulaire(saisie["niveaux"] if saisie else None, saisie["planetes"] if saisie else None),
            niveaux_lus=recherche.etat_niveaux, journal_rech=recherche.journal,
        )
    elif actif == "recherche_vie":
        cat, obj = recherche_vie.catalogue(), recherche_vie.objectifs()
        contexte.update(
            cat=cat, matrice=recherche_vie.matrice(cat, obj, (saisies or {}).get("recherche_vie") or {}),
            journal=recherche_vie.journal, lecture=recherche_vie.etat_lecture, jeu_ouvert=bool(ecran.actif and ecran.hote_jeu),
        )
    elif actif == "decouverte_vie":
        saisie = (saisies or {}).get("decouverte_vie")
        contexte.update(  # ce qui vient d'être tapé est gardé si c'était refusé
            planetes_connues=decouverte_vie.planetes_connues(), max_slots=decouverte_vie.MAX_SLOTS,
            slots_par_defaut=decouverte_vie.SLOTS_PAR_DEFAUT, systemes_par_boucle=decouverte_vie.MAX_SYSTEMES_PAR_PASSAGE,
            dv=decouverte_vie.valeurs_formulaire(saisie), journal_dv=decouverte_vie.journal,
        )
    elif actif == "import_export":
        saisie = (saisies or {}).get("import_export")
        contexte.update(  # ce qui vient d'être tapé est gardé si c'était refusé
            planetes_connues=import_export.planetes_connues(), ressources_ie=import_export.ressources(),
            ie=import_export.valeurs_formulaire(saisie), journal_ie=import_export.journal,
        )
    elif actif == "ferrailleur":
        saisie = (saisies or {}).get("ferrailleur")
        contexte.update(  # ce qui vient d'être tapé est gardé si c'était refusé
            planetes_connues=ferrailleur.planetes_connues(), navires=ferrailleur.NAVIRES, fe=ferrailleur.valeurs_formulaire(saisie),
            journal_fe=ferrailleur.journal, suspension_fe=ferrailleur.suspension["raison"],
        )
    elif actif == "banque_flotte":
        saisie = (saisies or {}).get("banque_flotte")
        contexte.update(  # ce qui vient d'être tapé est gardé si c'était refusé
            lunes_connues=banque_flotte.lunes_connues(), navires=banque_flotte.NAVIRES, bf=banque_flotte.valeurs_formulaire(saisie),
            journal_bf=banque_flotte.journal, suspension_bf=banque_flotte.suspension["raison"], suspension_reg=regroupement.suspension["raison"],
            suspension_dep=depense.suspension["raison"], planetes_lune=banque_flotte.planetes_avec_lune(), marge_defaut=banque_flotte.MARGE_DEFAUT,
        )
    elif actif == "planning":
        saisie = (saisies or {}).get("planning")
        contexte.update(  # ce qui vient d'être tapé est gardé si c'était refusé
            sec=SECTION_PLANNING, jours=planning.JOURS, statut_bot=planning.statut(),
            suivre=saisie["suivre"] if saisie else planning.planning_suivi(),
            textes=saisie["textes"] if saisie else planning.textes(),
            decalage=saisie["decalage"] if saisie else planning.decalage_champs(),
            fuseau=planning.FUSEAU, heure=planning._maintenant().strftime("%H:%M"), decalage_max=planning.DECALAGE_MAX,
        )
    elif actif not in SECTIONS_FONCTIONS:
        section_active = next(sec for sec in reglages.SECTIONS if sec["id"] == actif)
        contexte["sec"] = {**section_active, "valeurs": (saisies or {}).get(actif) or reglages.valeurs(actif)}
    return modeles.TemplateResponse(request, "reglages.html", contexte, status_code=code)


@app.get("/reglages")
def page_reglages(request: Request, ok: str = "", section: str = ""):
    texte = {
        "enregistre": "Réglages enregistrés.", "defaut": "Valeurs par défaut remises.",
        "lecture": "Lecture des planètes demandée : elle démarre dans quelques secondes (rechargez la page pour suivre).",
        "jeu_ferme": "Le jeu n'est pas ouvert dans le navigateur de l'onglet Écran : rien à lire ni à forcer.",
        "force": "Passage forcé demandé : il démarre dans quelques secondes (si le bot est en marche). Rechargez la page pour suivre.",
    }.get(ok, "")
    return _page_reglages(request, message=texte, actif=section)


@app.post("/reglages/fonctionnalites/{fonction_id}")
async def enregistrer_fonctionnalite(request: Request, fonction_id: str):
    """Enregistre la carte d'une fonctionnalité (interrupteur et délais), depuis la page de cette fonctionnalité."""
    try:
        fonctionnalites.fonctionnalite(fonction_id)
    except reglages.ErreurReglages:
        return _page_reglages(request, erreurs={"": ["Fonctionnalité inconnue."]}, code=404)
    formulaire = await request.form()
    saisie = {k: str(v) for k, v in formulaire.items()}
    try:
        fonctionnalites.enregistrer(fonction_id, saisie)
    except reglages.ErreurReglages as e:
        return _page_reglages(request, saisies={"carte": saisie}, erreurs={"carte": e.messages}, code=400, actif=fonction_id)
    return RedirectResponse(f"/reglages?section={fonction_id}&ok=enregistre", status_code=303)


def _de_quoi_passer(fonction_id: str) -> bool:
    """Y a-t-il de quoi faire pour cette fonctionnalité ? (objectifs, planètes, flotte, serveur réglés)"""
    return {
        "surveillance": lambda: bool(reglages.serveur()),
        "constructions": lambda: bool(construction.planetes_a_gerer()),
        "expeditions": expeditions.a_lancer,
        "recherche": recherche.a_lancer,
        "recherche_vie": recherche_vie.a_lancer,
        "decouverte_vie": decouverte_vie.a_lancer,
        "import_export": import_export.a_lancer,
        "ferrailleur": ferrailleur.a_lancer,
        "banque_flotte": banque_flotte.a_lancer,
    }[fonction_id]()


@app.post("/reglages/fonctionnalites/{fonction_id}/forcer")
async def forcer_fonctionnalite(request: Request, fonction_id: str):
    """« Forcer le passage » : le prochain passage a lieu tout de suite, sans attendre la fin du délai.

    Ne change aucun réglage (ce qui est tapé dans la carte sans « Enregistrer » est ignoré) et respecte l'interrupteur enregistré."""
    try:
        f = fonctionnalites.fonctionnalite(fonction_id)
    except reglages.ErreurReglages:
        return _page_reglages(request, erreurs={"": ["Fonctionnalité inconnue."]}, code=404)
    if not f["avec_delai"]:
        return _page_reglages(request, erreurs={"": ["Cette fonctionnalité n'a pas de délai : rien à forcer."]}, code=400, actif=fonction_id)
    if not fonctionnalites.actif(fonction_id):
        return _page_reglages(request, erreurs={"": [f"« {f['titre']} » est éteinte : allumez-la et enregistrez avant de forcer le passage."]},
                              code=400, actif=fonction_id)
    if not (ecran.actif and ecran.hote_jeu):
        return RedirectResponse(f"/reglages?section={fonction_id}&ok=jeu_ferme", status_code=303)
    if not _de_quoi_passer(fonction_id):
        return _page_reglages(request, erreurs={"": ["Il n'y a rien à faire : réglez d'abord les objectifs de cette fonctionnalité."]},
                              code=400, actif=fonction_id)
    fonctionnalites.forcer(fonction_id)
    journal_commun.ajouter(f["titre"], "Passage forcé demandé (bouton « Forcer le passage »).")
    return RedirectResponse(f"/reglages?section={fonction_id}&ok=force", status_code=303)


@app.post("/reglages/planning")
async def enregistrer_planning(request: Request):
    """Enregistre le planning de la semaine et le décalage aléatoire (le bouton On/Off du bandeau n'est pas touché)."""
    formulaire = await request.form()
    suivre = formulaire.get("suivre") == "1"
    textes = planning.textes_depuis_formulaire(formulaire)
    decalage = (str(formulaire.get("decalage_min", "")), str(formulaire.get("decalage_max", "")))
    try:
        planning.enregistrer(suivre, textes, decalage)
    except reglages.ErreurReglages as e:
        return _page_reglages(request, saisies={"planning": {"suivre": suivre, "textes": textes, "decalage": decalage}},
                              erreurs={"planning": e.messages}, code=400, actif="planning")
    return RedirectResponse("/reglages?section=planning&ok=enregistre", status_code=303)


@app.post("/reglages/expeditions")
async def enregistrer_expeditions(request: Request):
    """Enregistre la flotte à envoyer et les planètes de départ (l'interrupteur et le délai sont dans la carte du haut)."""
    formulaire = await request.form()
    navires = {k: str(v) for k, v in formulaire.items() if k.startswith(("navire-", "max-"))}  # flotte + maximum par planète
    planetes = [str(v) for v in formulaire.getlist("planete")]
    try:
        expeditions.enregistrer(navires, planetes)
    except reglages.ErreurReglages as e:
        return _page_reglages(request, saisies={"expeditions": {"navires": navires, "planetes": planetes}},
                              erreurs={"expeditions": e.messages}, code=400, actif="expeditions")
    return RedirectResponse("/reglages?section=expeditions&ok=enregistre", status_code=303)


@app.post("/reglages/decouverte_vie")
async def enregistrer_decouverte_vie(request: Request):
    """Enregistre la planète de départ et le maximum de slots par boucle (interrupteur et délai : carte du haut)."""
    formulaire = await request.form()
    saisie = {"planete": str(formulaire.get("planete", "")), "max_slots": str(formulaire.get("max_slots", ""))}
    try:
        decouverte_vie.enregistrer(saisie)
    except reglages.ErreurReglages as e:
        return _page_reglages(request, saisies={"decouverte_vie": saisie}, erreurs={"decouverte_vie": e.messages},
                              code=400, actif="decouverte_vie")
    return RedirectResponse("/reglages?section=decouverte_vie&ok=enregistre", status_code=303)


@app.post("/reglages/import_export")
async def enregistrer_import_export(request: Request):
    """Enregistre la planète et la ressource à utiliser (l'interrupteur et le délai sont dans la carte du haut)."""
    formulaire = await request.form()
    saisie = {"planete": str(formulaire.get("planete", "")), "ressource": str(formulaire.get("ressource", ""))}
    try:
        import_export.enregistrer(saisie)
    except reglages.ErreurReglages as e:
        return _page_reglages(request, saisies={"import_export": saisie}, erreurs={"import_export": e.messages},
                              code=400, actif="import_export")
    return RedirectResponse("/reglages?section=import_export&ok=enregistre", status_code=303)


@app.post("/reglages/ferrailleur")
async def enregistrer_ferrailleur(request: Request):
    """Enregistre le nombre de vaisseaux à garder, par planète et par type (l'interrupteur et le délai sont dans la carte du haut)."""
    formulaire = await request.form()
    saisie = {k: str(v) for k, v in formulaire.items() if k.startswith("garder-")}
    try:
        ferrailleur.enregistrer(saisie)
    except reglages.ErreurReglages as e:
        return _page_reglages(request, saisies={"ferrailleur": saisie}, erreurs={"ferrailleur": e.messages},
                              code=400, actif="ferrailleur")
    return RedirectResponse("/reglages?section=ferrailleur&ok=enregistre", status_code=303)


def _pas_vitesse(valeur, defaut: int):
    """« 30 » (pour cent) → 3 ; une valeur qui n'est pas un pas de 10 % est gardée telle quelle (non entière) pour être refusée à l'enregistrement."""
    texte = str(valeur if valeur is not None else defaut * 10).strip()
    return int(texte) // 10 if texte.isascii() and texte.isdigit() and int(texte) % 10 == 0 else -1


def _entier_ou_refus(valeur, defaut: int):
    """« 10 » → 10 ; champ absent → la valeur par défaut ; autre chose → -1 (refusé à l'enregistrement)."""
    if valeur is None:
        return defaut
    texte = str(valeur).strip()
    return int(texte) if texte.isascii() and texte.isdigit() else -1


def _duree_heures(valeur, unite):
    """Durée saisie → heures : « 6 » + « h » → 6, « 3 » + « j » → 72 ; vide → None ; autre chose → -1 (refusé à l'enregistrement)."""
    texte = str(valeur if valeur is not None else "").strip()
    if not texte:
        return None
    if not (texte.isascii() and texte.isdigit()) or str(unite) not in ("h", "j"):
        return -1
    return int(texte) * (24 if unite == "j" else 1)


@app.post("/reglages/banque_flotte")
async def enregistrer_banque_flotte(request: Request):
    """Enregistre les lunes du trajet, les types de vaisseaux de la banque et « même hors planning » (l'interrupteur et le délai sont dans la carte du haut)."""
    formulaire = await request.form()
    saisie = {
        "lunes": [str(v) for v in formulaire.getlist("lune")], "vaisseaux": [str(v) for v in formulaire.getlist("navire")],
        "hors_planning": formulaire.get("hors_planning") == "1",
        "vitesse_min": _pas_vitesse(formulaire.get("vitesse_min"), 1), "vitesse_max": _pas_vitesse(formulaire.get("vitesse_max"), banque_flotte.PAS_VITESSE),
        "duree_min": _duree_heures(formulaire.get("duree_min"), formulaire.get("duree_min_unite", "h")),
        "duree_max": _duree_heures(formulaire.get("duree_max"), formulaire.get("duree_max_unite", "h")),
        "regroupement": {"actif": formulaire.get("regroupement_actif") == "1",
                         **{cle: _entier_ou_refus(formulaire.get(f"regroupement_{cle}"), banque_flotte.REGROUPEMENT_DEFAUT[cle]) for cle in banque_flotte.REGROUPEMENT_MAX}},
        "depense": {"actif": formulaire.get("depense_actif") == "1",
                    "attente_max": _entier_ou_refus(formulaire.get("depense_attente_max"), banque_flotte.DEPENSE_DEFAUT["attente_max"]),
                    "marges": {p["cp"]: _entier_ou_refus(formulaire.get(f"depense_marge_{p['cp']}"), banque_flotte.MARGE_DEFAUT) for p in banque_flotte.planetes_avec_lune()}},
    }
    try:
        banque_flotte.enregistrer(saisie["lunes"], saisie["vaisseaux"], saisie["hors_planning"], saisie["vitesse_min"], saisie["vitesse_max"],
                                  saisie["duree_min"], saisie["duree_max"], saisie["regroupement"], saisie["depense"])
    except reglages.ErreurReglages as e:
        return _page_reglages(request, saisies={"banque_flotte": saisie}, erreurs={"banque_flotte": e.messages},
                              code=400, actif="banque_flotte")
    return RedirectResponse("/reglages?section=banque_flotte&ok=enregistre", status_code=303)


@app.post("/reglages/recherche")
async def enregistrer_recherche(request: Request):
    """Enregistre les niveaux voulus et les planètes à utiliser (l'interrupteur et le délai sont dans la carte du haut)."""
    formulaire = await request.form()
    niveaux = {k: str(v) for k, v in formulaire.items() if k.startswith("niveau-")}
    planetes = [str(v) for v in formulaire.getlist("planete")]
    try:
        recherche.enregistrer(niveaux, planetes)
    except reglages.ErreurReglages as e:
        return _page_reglages(request, saisies={"recherche": {"niveaux": niveaux, "planetes": planetes}},
                              erreurs={"recherche": e.messages}, code=400, actif="recherche")
    return RedirectResponse("/reglages?section=recherche&ok=enregistre", status_code=303)


@app.post("/reglages/recherche_vie/lire")
def lire_les_recherches_vie():
    if ecran.demander_lecture_vie():
        return RedirectResponse("/reglages?section=recherche_vie&ok=lecture", status_code=303)
    return RedirectResponse("/reglages?section=recherche_vie&ok=jeu_ferme", status_code=303)


@app.post("/reglages/recherche_vie")
async def enregistrer_recherche_vie(request: Request):
    """Enregistre les niveaux voulus, planète par planète (l'interrupteur et le délai sont dans la carte du haut)."""
    formulaire = await request.form()
    saisie = {k: str(v) for k, v in formulaire.items() if k.startswith("emplacement-")}
    try:
        recherche_vie.enregistrer_objectifs(saisie)
    except reglages.ErreurReglages as e:
        return _page_reglages(request, saisies={"recherche_vie": saisie}, erreurs={"recherche_vie": e.messages},
                              code=400, actif="recherche_vie")
    return RedirectResponse("/reglages?section=recherche_vie&ok=enregistre", status_code=303)


@app.post("/reglages/constructions/lire")
def lire_les_planetes():
    if ecran.demander_lecture():
        return RedirectResponse("/reglages?section=constructions&ok=lecture", status_code=303)
    return RedirectResponse("/reglages?section=constructions&ok=jeu_ferme", status_code=303)


@app.post("/reglages/constructions")
async def enregistrer_constructions(request: Request):
    formulaire = await request.form()
    saisie = {k: str(v) for k, v in formulaire.items() if k.startswith("niveau-")}
    # L'interrupteur se règle dans la carte en haut de la page : enregistrer le tableau ne le change pas.
    actif = formulaire.get("actif") == "1" if "actif" in formulaire else construction.objectifs()["actif"]
    try:
        construction.enregistrer_objectifs(actif, saisie)
    except reglages.ErreurReglages as e:
        return _page_reglages(request, saisies={"constructions": saisie}, erreurs={"constructions": e.messages},
                              code=400, actif="constructions")
    return RedirectResponse("/reglages?section=constructions&ok=enregistre", status_code=303)


@app.post("/reglages/{section_id}")
async def enregistrer_reglages(request: Request, section_id: str):
    try:
        sec = reglages.section(section_id)
    except reglages.ErreurReglages:
        return _page_reglages(request, erreurs={"": ["Section de réglages inconnue."]}, code=404)
    formulaire = await request.form()
    saisie = {c["nom"]: str(formulaire.get(c["nom"], "")) for c in sec["champs"]}
    try:
        reglages.enregistrer(section_id, saisie)
    except reglages.ErreurReglages as e:
        return _page_reglages(request, saisies={section_id: saisie}, erreurs={section_id: e.messages}, code=400,
                              actif=section_id)
    return RedirectResponse(f"/reglages?section={section_id}&ok=enregistre", status_code=303)


@app.post("/reglages/{section_id}/defaut")
def reglages_par_defaut(request: Request, section_id: str):
    try:
        reglages.restaurer_defaut(section_id)
    except reglages.ErreurReglages:
        return _page_reglages(request, erreurs={"": ["Section de réglages inconnue."]}, code=404)
    return RedirectResponse(f"/reglages?section={section_id}&ok=defaut", status_code=303)


# --- Onglet « Jeu » : le jeu relayé vers le navigateur de l'utilisateur ------------------


@app.get("/jeu")
def page_jeu(request: Request):
    pret = ecran.actif and jeu.hote_valide(ecran.hote_jeu)
    return modeles.TemplateResponse(
        request,
        "jeu.html",
        {"onglet": "jeu", "pret": pret, "navigateur_ouvert": ecran.actif, "hote": ecran.hote_jeu if pret else ""},
    )


_HOTE_SUR = re.compile(r"^[A-Za-z0-9.\-]+(:\d{1,5})?$|^\[[0-9a-fA-F:]+\](:\d{1,5})?$")


async def relayer_jeu(request: Request):
    """Relaie une requête du navigateur vers le serveur de l'univers (voir bogam/jeu.py)."""
    hote = ecran.hote_jeu
    if not (ecran.actif and jeu.hote_valide(hote)):
        return PlainTextResponse(
            "Le jeu n'est pas prêt : ouvrez l'onglet Écran, connectez-vous et entrez dans votre univers.",
            status_code=503,
        )
    # Chemin tel que reçu (non décodé) : un %2f ou %2e%2e déguisé serait refusé, un %20 légitime passe.
    brut = request.scope.get("raw_path")
    chemin = brut.decode("latin-1").split("?", 1)[0] if brut else request.url.path
    if not jeu.chemin_autorise(chemin):
        return PlainTextResponse("Chemin refusé.", status_code=400)
    if int(request.headers.get("content-length") or 0) > jeu.TAILLE_MAX_REQUETE:
        return PlainTextResponse("Requête trop grosse.", status_code=413)
    corps = await request.body()
    try:
        statut, entetes, contenu = await ecran.requete(
            request.method, jeu.adresse_amont(hote, chemin, request.url.query),
            jeu.entetes_amont(dict(request.headers), hote), corps,
        )
    except Exception:
        return PlainTextResponse("Le serveur de jeu n'a pas répondu.", status_code=502)
    if len(contenu) > jeu.TAILLE_MAX_REPONSE:
        return PlainTextResponse("Réponse trop grosse.", status_code=502)
    netloc = request.headers.get("host", "")
    origine = f"{request.url.scheme}://{netloc if _HOTE_SUR.match(netloc) else 'localhost'}"
    statut, entetes, contenu = jeu.preparer_reponse(statut, entetes, contenu, hote, origine)
    return Response(content=contenu, status_code=statut, headers=entetes)


for _prefixe in jeu.PREFIXES:
    app.add_api_route(
        f"/{_prefixe}/{{chemin:path}}", relayer_jeu,
        methods=["GET", "POST", "HEAD", "PUT", "DELETE", "OPTIONS"], include_in_schema=False,
    )
