"""Interface web de Bogam : saisie des identifiants et bouton de connexion."""
import asyncio
from pathlib import Path

from fastapi import FastAPI, Form, Request
from fastapi.responses import RedirectResponse
from fastapi.templating import Jinja2Templates

from . import config, lobby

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
