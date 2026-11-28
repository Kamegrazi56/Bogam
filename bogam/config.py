"""Réglages de Bogam, enregistrés dans le dossier de données (/data dans Docker)."""
import json
import os
from pathlib import Path

LOBBY_URL = "https://lobby.ogame.gameforge.com/fr_FR/"


def dossier_donnees() -> Path:
    dossier = Path(os.environ.get("BOGAM_DATA_DIR", "./data")).resolve()
    dossier.mkdir(parents=True, exist_ok=True)
    return dossier


def _fichier_identifiants() -> Path:
    return dossier_donnees() / "identifiants.json"


def fichier_session() -> Path:
    return dossier_donnees() / "session.json"


def charger_identifiants() -> dict:
    """Renvoie {"email": ..., "mot_de_passe": ...} ou des champs vides."""
    try:
        donnees = json.loads(_fichier_identifiants().read_text(encoding="utf-8"))
    except (FileNotFoundError, json.JSONDecodeError):
        donnees = {}
    return {
        "email": donnees.get("email", ""),
        "mot_de_passe": donnees.get("mot_de_passe", ""),
    }


def enregistrer_identifiants(email: str, mot_de_passe: str) -> None:
    chemin = _fichier_identifiants()
    chemin.write_text(
        json.dumps({"email": email, "mot_de_passe": mot_de_passe}, ensure_ascii=False),
        encoding="utf-8",
    )
    os.chmod(chemin, 0o600)  # lisible uniquement par le propriétaire


def effacer_identifiants() -> None:
    for chemin in (_fichier_identifiants(), fichier_session()):
        chemin.unlink(missing_ok=True)
