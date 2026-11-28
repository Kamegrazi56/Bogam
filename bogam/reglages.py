"""Réglages de Bogam en fichiers JSON, modifiables depuis l'onglet « Réglages ».

Les fichiers sont dans `<données>/reglages/` :
- `reglages.json` : réglages généraux ;
- `compte_principal.json` : réglages du compte (un fichier par compte).

Les fichiers sont relus à chaque utilisation : une modification enregistrée est
prise en compte tout de suite, sans redémarrer.
Les identifiants (`identifiants.json`) et la session (`session.json`) restent à part.
"""
import json
import os
import re
from pathlib import Path

from . import config

FICHIER_GENERAL = "reglages.json"
NOM_VALIDE = re.compile(r"^[a-z0-9_-]+\.json$")

DEFAUTS = {
    FICHIER_GENERAL: {"lobby_url": config.LOBBY_URL},
    "compte_principal.json": {"alias": "Principal"},
}

# Réglages qui ont un effet aujourd'hui (affiché dans la page).
EFFETS = {FICHIER_GENERAL: ["lobby_url"]}


class ErreurReglages(ValueError):
    """Contenu refusé : le message est affiché tel quel à l'utilisateur."""


def dossier() -> Path:
    chemin = config.dossier_donnees() / "reglages"
    chemin.mkdir(parents=True, exist_ok=True)
    return chemin


def _ecrire(chemin: Path, donnees: dict) -> None:
    texte = json.dumps(donnees, ensure_ascii=False, indent=2) + "\n"
    temporaire = chemin.with_name(chemin.name + ".tmp")
    temporaire.write_text(texte, encoding="utf-8")
    os.chmod(temporaire, 0o600)
    os.replace(temporaire, chemin)  # écriture atomique : jamais de fichier à moitié écrit


def noms() -> list[str]:
    """Liste des fichiers modifiables (les fichiers par défaut sont créés au besoin)."""
    base = dossier()
    for nom, defaut in DEFAUTS.items():
        if not (base / nom).exists():
            _ecrire(base / nom, defaut)
    return sorted(p.name for p in base.glob("*.json") if NOM_VALIDE.match(p.name))


def _chemin(nom: str) -> Path:
    if not NOM_VALIDE.match(nom or "") or nom not in noms():
        raise ErreurReglages("Fichier de réglages inconnu.")
    return dossier() / nom


def lire_texte(nom: str) -> str:
    return _chemin(nom).read_text(encoding="utf-8")


def valider(nom: str, texte: str) -> dict:
    try:
        donnees = json.loads(texte)
    except json.JSONDecodeError as e:
        raise ErreurReglages(f"JSON invalide : {e.msg} (ligne {e.lineno}, colonne {e.colno}).") from None
    if not isinstance(donnees, dict):
        raise ErreurReglages("Le contenu doit être un objet JSON, entre { }.")
    if nom == FICHIER_GENERAL and "lobby_url" in donnees:
        url = donnees["lobby_url"]
        if not isinstance(url, str) or not re.match(r"^https?://\S+$", url):
            raise ErreurReglages("lobby_url doit être une adresse commençant par http:// ou https://.")
    return donnees


def enregistrer(nom: str, texte: str) -> None:
    chemin = _chemin(nom)
    _ecrire(chemin, valider(nom, texte))


def restaurer_defaut(nom: str) -> None:
    if nom not in DEFAUTS:
        raise ErreurReglages("Pas de valeur par défaut pour ce fichier.")
    _ecrire(_chemin(nom), DEFAUTS[nom])


def url_lobby() -> str:
    """Adresse du lobby : celle du fichier général, sinon la valeur par défaut."""
    try:  # lecture directe : ne crée aucun fichier
        donnees = valider(FICHIER_GENERAL, (dossier() / FICHIER_GENERAL).read_text(encoding="utf-8"))
    except (ErreurReglages, OSError):
        return config.LOBBY_URL
    return donnees.get("lobby_url") or config.LOBBY_URL
