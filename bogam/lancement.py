"""Lancement automatique d'un serveur depuis le lobby Ogame.

Principe : quand le navigateur de l'onglet « Écran » est sur le lobby ET connecté, Bogam cherche
dans la page le nom de serveur saisi dans les réglages, puis clique sur le bouton « Jouer » du même bloc.

Ce qui a été OBSERVÉ sur le vrai lobby (capture d'écran de la page /fr_FR/hub, connecté) : un bloc
avec un grand bouton vert « Jouer » et, juste dessous, un encart « Dernière partie » dont le texte
est « Galileo – Joueurs : 827 » : le nom est donc suivi d'un tiret et du nombre de joueurs, il n'est
pas écrit seul. Le bouton « Jouer » lance cette dernière partie.
Structure OBSERVÉE (rapport de structure du 28/11/2026, lobby connecté) : un bloc `div.decoElementJoinGame`
contient `a > button.button-primary` (texte « Jouer » : un BOUTON À L'INTÉRIEUR d'un lien) et, à côté,
`button.button-default > span.serverDetails` (texte « Galileo – Joueurs : 827 »).
Ce « Jouer » du lobby mène à la page « Vos comptes » (/fr_FR/accounts) : un tableau (ReactTable) dont chaque
ligne `div[role=row]` a une cellule « nom » (« Galileo », seul) et sa propre cellule d'action avec
`button.btn.btn-primary` « Jouer ». C'est ce second « Jouer » qui ouvre le jeu : le lancement se fait donc
en DEUX clics, que `ecran.py` enchaîne tant que le jeu n'est pas ouvert. Si le serveur demandé n'est pas
affiché, ou autrement, rien n'est cliqué et l'onglet Écran l'indique.
"""
import re

from . import humain

MOTS_BOUTON = "Jouer"
MAX_TEXTES = 10  # nombre maximal d'endroits examinés pour un même nom
# Cibles cliquables « Jouer » : un bouton, ou un lien qui ne contient pas déjà un tel bouton (sur le vrai
# lobby le bouton est DANS un lien : sans cette règle on compterait deux « Jouer » là où il n'y en a qu'un).
_CIBLES = (
    f"(.//button[normalize-space()='{MOTS_BOUTON}']"
    f" | .//a[normalize-space()='{MOTS_BOUTON}'][not(.//button[normalize-space()='{MOTS_BOUTON}'])])"
)
# Plus petit bloc qui contient le nom ET EXACTEMENT UNE cible « Jouer » : si le bloc en contient
# plusieurs, c'est la liste entière (la ligne du serveur n'a pas de « Jouer ») et on ne clique rien,
# pour ne jamais lancer un autre serveur par erreur.
_BLOC = f"xpath=ancestor::*[count({_CIBLES})=1][1]"


def motif_nom(nom: str) -> re.Pattern:
    """Le nom entier (pas le début d'un autre nom), seul ou suivi d'un séparateur : « Galileo », « Galileo – Joueurs : 827 »."""
    return re.compile(rf"(?<!\w){re.escape(nom)}(?=\s*(?:[–—\-|:(]|$))", re.I)


async def lancer(page, nom: str) -> bool:
    """Clique sur « Jouer » à côté de `nom`. Renvoie True si le clic a été fait."""
    nom = nom.strip()
    if not nom or page.is_closed():
        return False
    try:
        textes = page.get_by_text(motif_nom(nom))
        # Le nom peut apparaître à plusieurs endroits (ex. liste de vos comptes ET liste des nouveaux univers) :
        # on prend le premier dont le bloc a son propre « Jouer ».
        for i in range(min(await textes.count(), MAX_TEXTES)):
            bouton = textes.nth(i).locator(_BLOC).locator(f"xpath={_CIBLES}").first
            if await bouton.count():
                await humain.pause()
                await bouton.click(timeout=5000)
                return True
        return False
    except Exception:
        return False  # la page a pu changer pendant la recherche : on réessaiera


# Diagnostic : décrit les éléments de la page qui contiennent « Jouer » ou le nom du serveur, pour savoir
# comment le vrai lobby est construit. Ne sort que : balise, rôle, 4 premières classes, les parents (7 niveaux),
# visible ou non, et le texte PROPRE de l'élément (60 caractères) quand il est « Jouer » ou contient le nom.
# Aucun autre texte de la page, aucun attribut de données, aucune valeur de champ.
_SCRIPT_STRUCTURE = """
(nom) => {
  const norm = s => (s || '').replace(/\\s+/g, ' ').trim();
  const bas = nom.toLowerCase();
  const decrire = e => e.tagName.toLowerCase()
    + (e.getAttribute('role') ? '[role=' + e.getAttribute('role') + ']' : '')
    + (typeof e.className === 'string' && e.className.trim() ? '.' + e.className.trim().split(/\\s+/).slice(0, 4).join('.') : '');
  const res = [];
  for (const e of document.querySelectorAll('body *')) {
    const texte = norm(Array.from(e.childNodes).filter(n => n.nodeType === 3).map(n => n.textContent).join(' '));
    const jouer = /^jouer$/i.test(texte);
    const serveur = bas !== '' && texte.toLowerCase().includes(bas);
    if (!jouer && !serveur) continue;
    const chaine = [];
    for (let c = e, i = 0; c && c !== document.body && i < 7; c = c.parentElement, i++) chaine.push(decrire(c));
    const r = e.getBoundingClientRect();
    res.push({genre: jouer ? 'Jouer' : 'nom', texte: texte.slice(0, 60), visible: r.width > 0 && r.height > 0, chaine});
    if (res.length >= 20) break;
  }
  return res;
}
"""


async def structure(page, nom: str) -> list[str]:
    """Lignes de texte décrivant où se trouvent « Jouer » et `nom` dans la page (voir plus haut ce qui est gardé)."""
    from .rapport import nettoyer_adresse

    if page is None or page.is_closed():
        return ["- (navigateur fermé)"]
    lignes = []
    for cadre in page.frames:
        etiquette = "page principale" if cadre == page.main_frame else f"cadre intégré {nettoyer_adresse(cadre.url)}"
        try:
            trouves = await cadre.evaluate(_SCRIPT_STRUCTURE, nom.strip())
        except Exception:
            lignes.append(f"- {etiquette} : illisible")
            continue
        lignes.append(f"- {etiquette} : {len(trouves)} élément(s) trouvé(s)")
        for t in trouves:
            vu = "visible" if t["visible"] else "caché"
            lignes.append(f"  - {t['genre']} « {t['texte']} » ({vu}) : " + " < ".join(t["chaine"]))
    return lignes or ["- (aucun cadre)"]
