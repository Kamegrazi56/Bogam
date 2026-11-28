"""Réglages de Bogam : des champs à remplir dans l'onglet « Réglages ».

Les valeurs sont enregistrées dans de petits fichiers JSON de `<données>/reglages/` :
- `reglages.json` : réglages généraux ;
- `compte_principal.json` : réglages du compte.

Un fichier n'est jamais à modifier à la main : la page écrit les champs, après vérification.
Les clés inconnues d'un fichier sont conservées à l'enregistrement. Les fichiers sont
relus à chaque utilisation : une modification est prise en compte tout de suite.
Les identifiants (`identifiants.json`) et la session (`session.json`) restent à part.
"""
import json
import os
import re
from pathlib import Path

from . import config

FICHIER_GENERAL = "reglages.json"

# Chaque champ : nom (clé dans le fichier), libellé, type de saisie, aide, valeur par défaut.
SECTIONS = [
    {
        "id": "general",
        "fichier": FICHIER_GENERAL,
        "titre": "Général",
        "intro": "Réglages qui valent pour tout Bogam.",
        "champs": [
            {
                "nom": "lobby_url",
                "libelle": "Adresse du lobby Ogame",
                "type": "url",
                "aide": "Page où Bogam se connecte, et que l'onglet Écran ouvre. Doit commencer par https:// ou http://.",
                "defaut": config.LOBBY_URL,
            },
        ],
    },
    {
        "id": "compte",
        "fichier": "compte_principal.json",
        "titre": "Compte principal",
        "intro": "Réglages du compte Ogame. Le nom du compte est seulement enregistré ; le serveur sert au lancement automatique.",
        "champs": [
            {
                "nom": "alias",
                "libelle": "Nom du compte",
                "type": "text",
                "aide": "Nom pour s'y retrouver. 40 caractères au plus. L'e-mail et le mot de passe se règlent dans l'onglet Connexion.",
                "defaut": "Principal",
                "max": 40,
            },
            {
                "nom": "serveur",
                "libelle": "Serveur à lancer",
                "type": "text",
                "aide": "Nom du serveur (univers) tel qu'il est écrit dans la liste de vos comptes du lobby. Quand le navigateur de l'onglet Écran est sur le lobby et connecté, Bogam clique tout seul sur « Jouer » pour ce serveur. Laissez vide pour ne rien lancer. 60 caractères au plus.",
                "defaut": "",
                "max": 60,
                "facultatif": True,
            },
        ],
    },
]


class ErreurReglages(ValueError):
    """Saisie refusée : `messages` est la liste des phrases affichées à l'utilisateur."""

    def __init__(self, messages: list[str]):
        super().__init__(" ".join(messages))
        self.messages = messages


def section(section_id: str) -> dict:
    for s in SECTIONS:
        if s["id"] == section_id:
            return s
    raise ErreurReglages(["Section de réglages inconnue."])


def dossier() -> Path:
    chemin = config.dossier_donnees() / "reglages"
    chemin.mkdir(parents=True, exist_ok=True)
    return chemin


def _lire_fichier(nom: str) -> dict:
    """Contenu du fichier, ou {} s'il est absent ou illisible (on prend alors les valeurs par défaut)."""
    try:
        donnees = json.loads((dossier() / nom).read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError):
        return {}
    return donnees if isinstance(donnees, dict) else {}


def _ecrire_fichier(nom: str, donnees: dict) -> None:
    chemin = dossier() / nom
    temporaire = chemin.with_name(chemin.name + ".tmp")
    temporaire.write_text(json.dumps(donnees, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    os.chmod(temporaire, 0o600)
    os.replace(temporaire, chemin)  # écriture atomique : jamais de fichier à moitié écrit


def valeurs(section_id: str) -> dict:
    """Valeurs actuelles des champs de la section (valeur par défaut si absente ou invalide)."""
    s = section(section_id)
    fichier = _lire_fichier(s["fichier"])
    sortie = {}
    for champ in s["champs"]:
        valeur = fichier.get(champ["nom"])
        sortie[champ["nom"]] = valeur if isinstance(valeur, str) and not _erreur_champ(champ, valeur) else champ["defaut"]
    return sortie


def _erreur_champ(champ: dict, valeur: str) -> str:
    if not valeur:
        return "" if champ.get("facultatif") else f"{champ['libelle']} : ce champ est obligatoire."
    if champ["type"] == "url" and not re.match(r"^https?://\S+$", valeur):
        return f"{champ['libelle']} : l'adresse doit commencer par http:// ou https:// et ne pas contenir d'espace."
    if len(valeur) > champ.get("max", 500):
        return f"{champ['libelle']} : {champ.get('max', 500)} caractères au plus."
    return ""


def enregistrer(section_id: str, saisie: dict) -> None:
    """Vérifie la saisie puis l'enregistre. Rien n'est écrit si un champ est refusé."""
    s = section(section_id)
    nouvelles, erreurs = {}, []
    for champ in s["champs"]:
        valeur = str(saisie.get(champ["nom"], "")).strip()
        erreur = _erreur_champ(champ, valeur)
        if erreur:
            erreurs.append(erreur)
        nouvelles[champ["nom"]] = valeur
    if erreurs:
        raise ErreurReglages(erreurs)
    donnees = _lire_fichier(s["fichier"])  # on garde les clés qui ne sont pas dans la page
    donnees.update(nouvelles)
    _ecrire_fichier(s["fichier"], donnees)


def restaurer_defaut(section_id: str) -> None:
    s = section(section_id)
    donnees = _lire_fichier(s["fichier"])
    donnees.update({c["nom"]: c["defaut"] for c in s["champs"]})
    _ecrire_fichier(s["fichier"], donnees)


def url_lobby() -> str:
    """Adresse du lobby : celle des réglages si elle est valide, sinon la valeur par défaut."""
    valeur = _lire_fichier(FICHIER_GENERAL).get("lobby_url")
    if isinstance(valeur, str) and re.match(r"^https?://\S+$", valeur):
        return valeur
    return config.LOBBY_URL


def serveur() -> str:
    """Nom du serveur à lancer automatiquement (vide : aucun lancement)."""
    valeur = _lire_fichier("compte_principal.json").get("serveur")
    return valeur.strip()[:60] if isinstance(valeur, str) else ""
