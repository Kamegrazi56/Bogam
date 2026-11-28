"""Rapport technique : ce que le navigateur de l'onglet « Écran » a contacté, sans rien de secret.

Sert à connaître la structure réelle du jeu (adresses, en-têtes de sécurité, cookies,
WebSocket) avant de construire un affichage par proxy. Ce qui est gardé :
- les adresses réduites à `hôte + chemin` (les paramètres sont réduits à leurs NOMS, les
  parties du chemin qui ressemblent à un jeton ou à un identifiant long sont masquées) ;
- quelques en-têtes de sécurité (cadre, CSP, CORS, politiques cross-origin) ;
- pour les cookies : le NOM et les attributs (Domain, Path, Secure, HttpOnly, SameSite).
Ce qui n'est JAMAIS gardé : valeur d'un cookie, valeur d'un paramètre, corps des requêtes
ou des réponses, en-têtes d'authentification, contenu des pages.
"""
import re
import time
from collections import Counter, defaultdict
from urllib.parse import urlsplit

MAX_CLES = 300
EN_TETES_SECURITE = (
    "x-frame-options",
    "content-security-policy",
    "access-control-allow-origin",
    "access-control-allow-credentials",
    "cross-origin-opener-policy",
    "cross-origin-embedder-policy",
    "cross-origin-resource-policy",
    "referrer-policy",
)
_ATTRIBUTS_COOKIE = {"domain", "path", "secure", "httponly", "samesite"}
_LONG = re.compile(r"^[A-Za-z0-9_\-+=%.]{24,}$")
_NONCE = re.compile(r"'nonce-[^']*'|'sha(?:256|384|512)-[^']*'")


def nettoyer_chemin(chemin: str) -> str:
    morceaux = []
    for morceau in chemin.split("/"):
        if morceau and (_LONG.match(morceau) or re.fullmatch(r"[0-9a-fA-F-]{16,}", morceau)):
            morceau = ":id"
        morceaux.append(morceau)
    return "/".join(morceaux)


def nettoyer_adresse(adresse: str) -> str:
    """`https://hôte/chemin` ; paramètres réduits à leurs noms ; rien d'autre."""
    try:
        p = urlsplit(adresse)
    except ValueError:
        return "(adresse illisible)"
    if p.scheme in ("data", "blob", "about", "javascript"):
        return f"({p.scheme}:)"
    noms = sorted({m.split("=", 1)[0] for m in p.query.split("&") if m})
    texte = f"{p.scheme}://{p.hostname or ''}{':' + str(p.port) if p.port else ''}{nettoyer_chemin(p.path)}"
    return texte + (f"?{'&'.join(noms)}" if noms else "")


def _motif(adresse_propre: str) -> str:
    """Regroupe les adresses qui ne diffèrent que par des nombres."""
    return re.sub(r"/\d+(?=/|$|\?)", "/{n}", adresse_propre)


def cookie_sans_valeur(ligne: str) -> str:
    """`nom ; Domain=… ; Secure` : le nom et les attributs, jamais la valeur."""
    morceaux = [m.strip() for m in ligne.split(";")]
    nom = morceaux[0].split("=", 1)[0].strip()
    attributs = []
    for m in morceaux[1:]:
        cle, _, valeur = m.partition("=")
        if cle.strip().lower() in _ATTRIBUTS_COOKIE:
            attributs.append(f"{cle.strip()}={valeur.strip()}" if valeur else cle.strip())
    return " ; ".join([nom, *attributs])


def _csp(valeur: str) -> str:
    return _NONCE.sub("'(nonce/hash masqué)'", valeur)[:600]


def _liste(lignes: list, si_vide: str) -> list:
    return lignes or [si_vide]


class Enregistreur:
    def __init__(self) -> None:
        self.effacer()

    def effacer(self) -> None:
        self.debut = time.time()
        self._requetes: Counter = Counter()  # (méthode, type, motif) -> nombre
        self._statuts: defaultdict = defaultdict(set)
        self._hotes: Counter = Counter()
        self._en_tetes: dict = {}  # (hôte, en-tête) -> valeurs vues
        self._cookies: dict = {}  # ligne sans valeur -> hôte
        self._redirections: set = set()
        self._websockets: Counter = Counter()
        self._navigations: list = []

    @property
    def vide(self) -> bool:
        return not (self._requetes or self._websockets or self._navigations)

    def noter_reponse(self, methode: str, type_ressource: str, adresse: str, statut: int, en_tetes: dict) -> None:
        propre = nettoyer_adresse(adresse)
        hote = urlsplit(adresse).hostname or "?"
        cle = (methode, type_ressource, _motif(propre))
        if cle in self._requetes or len(self._requetes) < MAX_CLES:
            self._requetes[cle] += 1
            self._statuts[cle].add(statut)
        self._hotes[hote] += 1
        entetes = {k.lower(): v for k, v in en_tetes.items()}
        for nom in EN_TETES_SECURITE:
            if nom in entetes and len(self._en_tetes) < MAX_CLES:
                valeur = _csp(entetes[nom]) if nom == "content-security-policy" else entetes[nom][:200]
                self._en_tetes.setdefault((hote, nom), set()).add(valeur)
        for ligne in entetes.get("set-cookie", "").split("\n"):
            if ligne.strip() and len(self._cookies) < MAX_CLES:
                self._cookies.setdefault(cookie_sans_valeur(ligne), hote)
        if 300 <= statut < 400 and "location" in entetes and len(self._redirections) < MAX_CLES:
            self._redirections.add(f"{statut} {propre} -> {nettoyer_adresse(entetes['location'])}")

    def noter_websocket(self, adresse: str) -> None:
        if len(self._websockets) < MAX_CLES or nettoyer_adresse(adresse) in self._websockets:
            self._websockets[nettoyer_adresse(adresse)] += 1

    def noter_navigation(self, adresse: str) -> None:
        propre = nettoyer_adresse(adresse)
        if propre not in self._navigations and len(self._navigations) < MAX_CLES:
            self._navigations.append(propre)

    def texte(self) -> str:
        duree = int(time.time() - self.debut)
        lignes = [
            "# Rapport technique Bogam",
            f"Durée d'enregistrement : {duree} s. Aucun cookie (valeur), mot de passe, paramètre ou contenu de page n'est inclus.",
            "",
            "## Pages visitées (hôte + chemin)",
            *_liste([f"- {a}" for a in self._navigations], "- (aucune)"),
            "",
            "## Hôtes contactés",
            *_liste([f"- {h} : {n} réponses" for h, n in self._hotes.most_common()], "- (aucun)"),
            "",
            "## Requêtes (méthode, type, adresse, codes)",
        ]
        for (methode, type_ressource, motif), n in sorted(self._requetes.items(), key=lambda x: (-x[1], x[0])):
            codes = ",".join(str(c) for c in sorted(self._statuts[(methode, type_ressource, motif)]))
            lignes.append(f"- {methode} {type_ressource} {motif} ×{n} [{codes}]")
        lignes += ["", "## En-têtes de sécurité vus"]
        lignes += [f"- {h} | {nom}: {' || '.join(sorted(v))}" for (h, nom), v in sorted(self._en_tetes.items())] or ["- (aucun)"]
        lignes += ["", "## Cookies posés par les serveurs (nom et attributs seulement)"]
        lignes += [f"- {c} (depuis {h})" for c, h in sorted(self._cookies.items())] or ["- (aucun)"]
        lignes += ["", "## Redirections"] + (sorted(f"- {r}" for r in self._redirections) or ["- (aucune)"])
        lignes += ["", "## WebSocket"] + ([f"- {a} ×{n}" for a, n in self._websockets.most_common()] or ["- (aucun)"])
        return "\n".join(lignes) + "\n"
