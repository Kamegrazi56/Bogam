"""Journal commun : ce que Bogam a fait, toutes fonctionnalités confondues (onglet « Journal »).

Chaque fonctionnalité garde son petit journal en mémoire (affiché dans ses réglages). Ici, tout est réuni
dans une seule liste, la plus récente en premier. Elle est enregistrée dans `journal.json` (dossier de
données) pour survivre à un redémarrage du conteneur. Elle ne garde que les `MAX` dernières lignes.
Une ligne n'est jamais censée contenir un mot de passe ni un cookie : seulement des phrases écrites par Bogam.
"""
import json
import threading
import time

from . import config

FICHIER = "journal.json"
MAX = 500
_verrou = threading.Lock()
_lignes: list[dict] | None = None  # chargé au premier usage (le dossier de données peut changer dans les tests)
_dossier = None


def _chemin():
    return config.dossier_donnees() / FICHIER


def _charger() -> list[dict]:
    global _lignes, _dossier
    dossier = config.dossier_donnees()
    if _lignes is None or _dossier != dossier:
        _dossier = dossier
        try:
            lues = json.loads(_chemin().read_text(encoding="utf-8"))
        except (FileNotFoundError, json.JSONDecodeError, OSError):
            lues = []
        _lignes = [
            {"le": float(l["le"]), "source": str(l["source"]), "texte": str(l["texte"])}
            for l in lues if isinstance(l, dict) and {"le", "source", "texte"} <= l.keys()
        ][:MAX] if isinstance(lues, list) else []
    return _lignes


def ajouter(source: str, texte: str) -> None:
    """Ajoute une ligne en tête du journal. Ne lève jamais d'erreur : le journal ne doit pas gêner le bot."""
    try:
        with _verrou:
            lignes = _charger()
            lignes.insert(0, {"le": time.time(), "source": source, "texte": texte})
            del lignes[MAX:]
            _chemin().write_text(json.dumps(lignes, ensure_ascii=False), encoding="utf-8")
    except Exception:
        pass


def lignes(source: str = "") -> list[dict]:
    """Les lignes du journal (la plus récente d'abord), avec l'heure déjà écrite ; `source` vide = toutes."""
    with _verrou:
        copie = list(_charger())
    return [
        {**l, "heure": time.strftime("%d/%m/%Y %H:%M:%S", time.localtime(l["le"]))}
        for l in copie if not source or l["source"] == source
    ]


def sources() -> list[str]:
    """Les sources présentes dans le journal (pour le filtre de la page), dans l'ordre alphabétique."""
    with _verrou:
        return sorted({l["source"] for l in _charger()})


def effacer() -> None:
    global _lignes
    with _verrou:
        _lignes = []
        try:
            _chemin().write_text("[]", encoding="utf-8")
        except OSError:
            pass
