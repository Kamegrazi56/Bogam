"""Lancement automatique d'un serveur depuis le lobby Ogame.

Principe : quand le navigateur de l'onglet « Écran » est sur le lobby ET connecté, Bogam cherche
dans la page le nom de serveur saisi dans les réglages, puis clique sur le bouton « Jouer » du même bloc.

Ce qui a été OBSERVÉ sur le vrai lobby (capture d'écran de la page /fr_FR/hub, connecté) : un bloc
avec un grand bouton vert « Jouer » et, juste dessous, un encart « Dernière partie » dont le texte
est « Galileo – Joueurs : 827 » : le nom est donc suivi d'un tiret et du nombre de joueurs, il n'est
pas écrit seul. Le bouton « Jouer » lance cette dernière partie.
Ce qui n'a PAS été observé : le code HTML exact de ce bloc, ni la page de choix d'un autre compte.
On suppose seulement qu'il y a un seul bouton ou lien « Jouer » (texte exact) dans le même bloc que
le nom. Si le serveur demandé n'est pas affiché, ou autrement, rien n'est cliqué et l'onglet Écran l'indique.
"""
import re

from . import humain

MOTS_BOUTON = "Jouer"
# Plus petit bloc qui contient le nom ET EXACTEMENT UN bouton/lien « Jouer » : si le bloc en contient
# plusieurs, c'est la liste entière (la ligne du serveur n'a pas de « Jouer ») et on ne clique rien,
# pour ne jamais lancer un autre serveur par erreur.
_JOUER = f"(.//button[normalize-space()='{MOTS_BOUTON}'] | .//a[normalize-space()='{MOTS_BOUTON}'])"
_BLOC = f"xpath=ancestor::*[count({_JOUER})=1][1]"


def motif_nom(nom: str) -> re.Pattern:
    """Le nom entier (pas le début d'un autre nom), seul ou suivi d'un séparateur : « Galileo », « Galileo – Joueurs : 827 »."""
    return re.compile(rf"(?<!\w){re.escape(nom)}(?=\s*(?:[–—\-|:(]|$))", re.I)


async def lancer(page, nom: str) -> bool:
    """Clique sur « Jouer » à côté de `nom`. Renvoie True si le clic a été fait."""
    nom = nom.strip()
    if not nom or page.is_closed():
        return False
    try:
        texte = page.get_by_text(motif_nom(nom)).first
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
