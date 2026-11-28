"""Onglet « Jeu » : le jeu s'affiche dans le navigateur de l'utilisateur, relayé par Bogam.

Principe (comme TBot/ogamed) : le navigateur de l'onglet « Écran » est connecté au jeu ;
Bogam relaie vers le serveur de l'univers les pages demandées par le navigateur de
l'utilisateur, avec la session de ce navigateur. Le navigateur de l'utilisateur ne reçoit
JAMAIS les cookies du jeu.

Ce qui est relayé : seulement le serveur de l'univers (ex. s288-fr.ogame.gameforge.com) et
seulement les chemins `/game/`, `/assets/`, `/cdn/`, `/headerCache/` (observés dans le
rapport technique). Les images et scripts des CDN (`gfX.geo.gfsrv.net`) sont chargés
directement par le navigateur de l'utilisateur. Le lobby n'est PAS relayé.

Non pris en charge : le temps réel `socket.io` (port 24490), qui reste appelé en direct.
"""
import re

HOTE_JEU = re.compile(r"^s\d+-[a-z]{2,3}\.ogame\.gameforge\.com$")
PREFIXES = ("game", "assets", "cdn", "headerCache")
CHEMIN_SUR = re.compile(r"^/(?:game|assets|cdn|headerCache)/[A-Za-z0-9_\-./%~!$&'()*+,;=:@]*$")
TEXTES = ("text/html", "javascript", "json", "text/css", "xml", "text/plain")
ENTETES_REQUETE = ("accept", "accept-language", "content-type", "x-requested-with")
ENTETES_REPONSE = ("content-type", "cache-control", "content-disposition", "last-modified", "etag", "expires", "location")
TAILLE_MAX_REQUETE = 5 * 1024 * 1024
TAILLE_MAX_REPONSE = 30 * 1024 * 1024


def hote_valide(hote: str | None) -> bool:
    return bool(hote and HOTE_JEU.match(hote))


def chemin_autorise(chemin: str) -> bool:
    """Refuse tout ce qui sort des préfixes observés (`..`, `//`, `\\`, `@`...)."""
    return bool(CHEMIN_SUR.match(chemin)) and ".." not in chemin and "//" not in chemin and "%2e" not in chemin.lower() and "%2f" not in chemin.lower() and "%5c" not in chemin.lower()


def adresse_amont(hote: str, chemin: str, requete: str) -> str:
    return f"https://{hote}{chemin}" + (f"?{requete}" if requete else "")


def entetes_amont(entetes: dict, hote: str) -> dict:
    """En-têtes envoyés au jeu : une liste blanche, et une origine qui est celle du jeu."""
    sortie = {k: v for k, v in ((k.lower(), v) for k, v in entetes.items()) if k in ENTETES_REQUETE}
    sortie["origin"] = f"https://{hote}"
    sortie["referer"] = f"https://{hote}/game/index.php"
    return sortie


def _motif_hote(hote: str) -> re.Pattern:
    # https://hôte, https:\/\/hôte (JSON) ou //hôte ; pas si un port suit (:24490 reste direct)
    return re.compile(r"(https?:)?(\\?/\\?/)" + re.escape(hote) + r"(?!:\d|[A-Za-z0-9.\-])")


def reecrire_texte(texte: str, hote: str, origine: str) -> str:
    """Remplace l'adresse du serveur de jeu par celle de Bogam dans une page ou un script."""
    schema, reste = origine.split("//", 1)

    def remplacement(m: re.Match) -> str:
        # groupe 1 : « https: » (absent si l'adresse commence par //) ; groupe 2 : « // » ou « \/\/ » (JSON)
        return (schema if m.group(1) else "") + m.group(2) + reste

    return _motif_hote(hote).sub(remplacement, texte)


def reecrire_adresse(adresse: str, hote: str, origine: str) -> str:
    """Pour l'en-tête Location : https://hôte/chemin -> http://bogam/chemin."""
    return reecrire_texte(adresse, hote, origine)


def est_texte(type_contenu: str) -> bool:
    return any(t in type_contenu.lower() for t in TEXTES)


def _charset(type_contenu: str) -> str:
    m = re.search(r"charset=([\w\-]+)", type_contenu, re.I)
    return m.group(1) if m else "utf-8"


def preparer_reponse(statut: int, entetes: dict, corps: bytes, hote: str, origine: str) -> tuple[int, dict, bytes]:
    """Réponse envoyée au navigateur : sans cookie, sans interdiction de cadre, adresses réécrites."""
    propres = {k: v for k, v in ((k.lower(), v) for k, v in entetes.items()) if k in ENTETES_REPONSE}
    if "location" in propres:
        propres["location"] = reecrire_adresse(propres["location"], hote, origine)
    type_contenu = propres.get("content-type", "")
    if est_texte(type_contenu):
        codage = _charset(type_contenu)
        try:
            corps = reecrire_texte(corps.decode(codage, errors="replace"), hote, origine).encode(codage, errors="replace")
        except LookupError:
            pass  # codage inconnu : on laisse tel quel
    return statut, propres, corps
