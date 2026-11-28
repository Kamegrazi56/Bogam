"""Lancement automatique d'un serveur depuis le lobby Ogame.

Principe : quand le navigateur de l'onglet « Écran » est sur le lobby ET connecté, Bogam cherche
dans la page le texte du nom de serveur saisi dans les réglages, puis clique sur le bouton
« Jouer » de la même ligne.

Ce qui n'a PAS pu être observé sur le vrai site (pas de compte à disposition) : la structure
exacte de la liste des comptes après connexion. On ne suppose donc que deux choses : le nom du
serveur est écrit en toutes lettres dans la page, et un bouton ou lien « Jouer » se trouve dans le
même bloc que ce nom (et un seul « Jouer » dans ce bloc). Si ce n'est pas le cas, rien n'est cliqué et l'onglet Écran l'indique.
"""
import re

from . import humain

MOTS_BOUTON = "Jouer"
# Plus petit bloc qui contient le nom ET EXACTEMENT UN bouton/lien « Jouer » : si le bloc en contient
# plusieurs, c'est la liste entière (la ligne du serveur n'a pas de « Jouer ») et on ne clique rien,
# pour ne jamais lancer un autre serveur par erreur.
_JOUER = f"(.//button[normalize-space()='{MOTS_BOUTON}'] | .//a[normalize-space()='{MOTS_BOUTON}'])"
_BLOC = f"xpath=ancestor::*[count({_JOUER})=1][1]"


async def lancer(page, nom: str) -> bool:
    """Clique sur « Jouer » à côté de `nom`. Renvoie True si le clic a été fait."""
    nom = nom.strip()
    if not nom or page.is_closed():
        return False
    try:
        texte = page.get_by_text(re.compile(rf"^\s*{re.escape(nom)}\s*$", re.I)).first
        if not await texte.count():
            return False
        bouton = (
            texte.locator(_BLOC)
            .locator("button, a")
            .filter(has_text=re.compile(rf"^\s*{MOTS_BOUTON}\s*$"))
            .first
        )
        if not await bouton.count():
            return False
        await humain.pause()
        await bouton.click(timeout=5000)
        return True
    except Exception:
        return False  # la page a pu changer pendant la recherche : on réessaiera
