"""Mot de passe de l'interface web.

- Le mot de passe est choisi à la première visite (page « Accès »), puis demandé à chaque
  nouvelle connexion. Il est enregistré haché (scrypt, avec un sel) dans `acces.json`
  (`/data`, droits 0600). Il n'est jamais écrit en clair.
- Une fois connecté, le navigateur garde un cookie signé (HttpOnly, 7 jours). Changer le
  mot de passe change la clé de signature : toutes les connexions en cours sont coupées.
- Après 5 mots de passe faux de suite depuis une même adresse, on attend 1 minute.
- Mot de passe oublié : supprimer `acces.json` dans `/data` (une nouvelle saisie sera demandée).
"""
import hashlib
import hmac
import json
import os
import secrets
import time

from . import config

NOM_COOKIE = "bogam_acces"
DUREE_SESSION = 7 * 24 * 3600
LONGUEUR_MINI = 8
ESSAIS_MAX = 5
ATTENTE = 60  # secondes

_echecs: dict[str, list[float]] = {}


class ErreurAcces(ValueError):
    pass


def _fichier():
    return config.dossier_donnees() / "acces.json"


def _lire() -> dict | None:
    try:
        donnees = json.loads(_fichier().read_text(encoding="utf-8"))
        bytes.fromhex(donnees["sel"]), bytes.fromhex(donnees["hash"]), bytes.fromhex(donnees["cle"])
        return donnees
    except (OSError, ValueError, KeyError, TypeError):
        return None


def _hacher(mot_de_passe: str, sel: bytes) -> bytes:
    return hashlib.scrypt(mot_de_passe.encode("utf-8"), salt=sel, n=2**14, r=8, p=1, dklen=32)


def configure() -> bool:
    return _lire() is not None


def definir(mot_de_passe: str, confirmation: str) -> None:
    if len(mot_de_passe) < LONGUEUR_MINI:
        raise ErreurAcces(f"Le mot de passe doit faire au moins {LONGUEUR_MINI} caractères.")
    if mot_de_passe != confirmation:
        raise ErreurAcces("Les deux mots de passe ne sont pas identiques.")
    sel = secrets.token_bytes(16)
    donnees = {"sel": sel.hex(), "hash": _hacher(mot_de_passe, sel).hex(), "cle": secrets.token_hex(32)}
    chemin = _fichier()
    temporaire = chemin.with_name(chemin.name + ".tmp")
    temporaire.write_text(json.dumps(donnees), encoding="utf-8")
    os.chmod(temporaire, 0o600)
    os.replace(temporaire, chemin)


def verifier(mot_de_passe: str) -> bool:
    donnees = _lire()
    if donnees is None:
        return False
    attendu = bytes.fromhex(donnees["hash"])
    return hmac.compare_digest(_hacher(mot_de_passe, bytes.fromhex(donnees["sel"])), attendu)


# --- limitation des essais ----------------------------------------------------------------


def attente_restante(client: str) -> int:
    maintenant = time.time()
    recents = [t for t in _echecs.get(client, []) if maintenant - t < ATTENTE]
    _echecs[client] = recents
    if len(recents) >= ESSAIS_MAX:
        return int(ATTENTE - (maintenant - recents[0])) + 1
    return 0


def noter_echec(client: str) -> None:
    _echecs.setdefault(client, []).append(time.time())


def oublier_echecs(client: str) -> None:
    _echecs.pop(client, None)


# --- cookie de session --------------------------------------------------------------------


def _signature(cle: str, corps: str) -> str:
    return hmac.new(bytes.fromhex(cle), corps.encode(), hashlib.sha256).hexdigest()


def creer_session() -> str:
    donnees = _lire()
    if donnees is None:
        raise ErreurAcces("Aucun mot de passe défini.")
    corps = f"{int(time.time()) + DUREE_SESSION}.{secrets.token_hex(8)}"
    return f"{corps}.{_signature(donnees['cle'], corps)}"


def session_valide(jeton: str | None) -> bool:
    donnees = _lire()
    if donnees is None or not jeton:
        return False
    corps, _, signature = jeton.rpartition(".")
    if not hmac.compare_digest(_signature(donnees["cle"], corps), signature):
        return False
    try:
        return int(corps.split(".")[0]) > time.time()
    except ValueError:
        return False
