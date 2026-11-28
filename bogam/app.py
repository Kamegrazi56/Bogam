"""Interface web de Bogam : saisie des identifiants et bouton de connexion."""
import asyncio
from pathlib import Path

from fastapi import FastAPI, Form, Request, WebSocket, WebSocketDisconnect
from fastapi.responses import PlainTextResponse, RedirectResponse
from fastapi.templating import Jinja2Templates

from . import config, lobby, reglages
from .ecran import decoder, ecran

app = FastAPI(title="Bogam")
modeles = Jinja2Templates(directory=str(Path(__file__).parent / "templates"))

# État affiché dans la page (en mémoire, pour cette première version).
statut = {"etat": "inconnu", "message": "Pas encore de tentative de connexion."}
verrou = asyncio.Lock()  # une seule connexion à la fois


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
        {"onglet": "ecran", "actif": ecran.actif, "erreur": ecran.erreur, "rapport_vide": ecran.rapport.vide},
    )


@app.get("/ecran/rapport")
def rapport_technique():
    """Texte à copier dans la tâche : voir `bogam/rapport.py` pour ce qu'il contient (et ne contient pas)."""
    return PlainTextResponse(ecran.rapport.texte(), headers={"Cache-Control": "no-store"})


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


# --- Onglet « Réglages » : fichiers JSON modifiables ---------------------------------


def _page_reglages(request: Request, saisies: dict | None = None, erreurs: dict | None = None,
                   message: str = "", code: int = 200):
    """`saisies` : ce que l'utilisateur vient de taper (gardé à l'écran si refusé)."""
    sections = [
        {**sec, "valeurs": (saisies or {}).get(sec["id"]) or reglages.valeurs(sec["id"])}
        for sec in reglages.SECTIONS
    ]
    return modeles.TemplateResponse(
        request,
        "reglages.html",
        {"onglet": "reglages", "sections": sections, "erreurs": erreurs or {}, "message": message},
        status_code=code,
    )


@app.get("/reglages")
def page_reglages(request: Request, ok: str = ""):
    texte = {"enregistre": "Réglages enregistrés.", "defaut": "Valeurs par défaut remises."}.get(ok, "")
    return _page_reglages(request, message=texte)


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
        return _page_reglages(request, saisies={section_id: saisie}, erreurs={section_id: e.messages}, code=400)
    return RedirectResponse("/reglages?ok=enregistre", status_code=303)


@app.post("/reglages/{section_id}/defaut")
def reglages_par_defaut(request: Request, section_id: str):
    try:
        reglages.restaurer_defaut(section_id)
    except reglages.ErreurReglages:
        return _page_reglages(request, erreurs={"": ["Section de réglages inconnue."]}, code=404)
    return RedirectResponse("/reglages?ok=defaut", status_code=303)
