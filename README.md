# <img src="./bogam.png" width="48" height="48" alt=""> Bogam

Le [logo Escadre](./bogam.png) est fourni dans l’image Docker sous `/usr/local/share/bogam/bogam.png` (PNG transparent, 512 × 512 pixels).
Le logo est accessible sans connexion sur `/logo.png` (port interne `1020`), chemin indiqué par le label Docker `grazi.icon`.

Bogam est le service d'automatisation OGame du projet. Il est basé sur
[ogame.mod](https://github.com/ronnie32/ogame.mod) (version `v13-fix.4`, commit
`a32634c220e95bb5c4611244780a87581c490039`), lui-même issu de
[alaingilbert/ogame](https://github.com/alaingilbert/ogame). Licence MIT, voir `LICENSE`.

Cette version reprend `ogame.mod` en l'état. Seuls le nom (Bogam), le `Dockerfile`,
le `docker-compose.yml` et ce README ont été adaptés. Le module Go garde son nom
d'origine (`github.com/alaingilbert/ogame`).

L'ancienne version Python de Bogam est conservée dans le dépôt sous le tag
`avant-remplacement-ogamemod`.

## Déploiement

L'image contient deux programmes : `ogamed` (lancé par défaut, variante standard) et `ogamed-tbot` (variante pour le projet TBot, non utilisée par défaut).

Le service écoute sur le port **1020** (comme l'ancien Bogam).

Variables d'environnement à renseigner dans Portainer (jamais dans le dépôt) :

| Variable | Rôle |
|---|---|
| `OGAMED_UNIVERSE` | nom de l'univers |
| `OGAMED_USERNAME` | e-mail du compte |
| `OGAMED_PASSWORD` | mot de passe |
| `OGAMED_LANGUAGE` | langue (`fr` par défaut) |
| `OGAMED_AUTO_LOGIN` | `false` par défaut ; passer à `true` une fois univers, e-mail et mot de passe saisis |
| `OGAMED_AUTH_USERNAME` / `OGAMED_AUTH_PASSWORD` | protection de l'API (recommandé) |

L'image est publiée sur `ghcr.io/kamegrazi56/bogam` par le workflow GitHub Actions.

La documentation d'origine est dans `README-ogame.mod.md` et `doc/`.

## Alerte de connexion OGame sur Discord

Dans **Compte → Discord**, renseignez le jeton du bot, l’identifiant du salon
et celui du propriétaire. Cochez **Activer Discord** puis cliquez sur
**Enregistrer Discord**. La connexion démarre immédiatement et son état
s’affiche dans le panneau. Le bot annonce son démarrage dans le salon.
La page reste accessible quand OGame est déconnecté.

Bogam recharge les réglages depuis `/data/discord.json` au démarrage.
Ce fichier privé (permissions 0600) contient le jeton en clair. Protégez
l’accès à Bogam, au volume et aux sauvegardes. Le navigateur ne reçoit
jamais le jeton enregistré. Laissez le champ vide pour le conserver ou
saisissez-le à nouveau pour changer de salon ou de propriétaire.
Décochez **Activer Discord** et enregistrez pour désactiver le bot sans
effacer les réglages. Les anciennes variables Discord ne sont plus lues.

Bogam mentionne le propriétaire dans le salon prévu
si la connexion initiale ou une reconnexion à OGame échoue. Les tentatives suivantes
restent silencieuses jusqu'à une connexion réussie. Le suivi repart à zéro au
redémarrage de Bogam. La commande `/etat` permet de vérifier la connexion au jeu.

## Carte graphique du navigateur (onglet Écran)

Le navigateur de l'onglet Écran (Chromium, sans fenêtre) dessine avec une carte graphique plutôt qu'avec le processeur.

- **Ordre d'essai** : NVIDIA, puis Intel en secours, puis le processeur en dernier recours. Le navigateur s'ouvre quoi qu'il arrive.
- **Vérifié, pas supposé** : après chaque essai, Bogam demande au navigateur quelle carte il utilise vraiment. Si ce n'est pas la bonne, la carte est écartée.
- **Page Écran** : une ligne « Dessin du navigateur : … » donne la carte retenue ; le message d'erreur de chaque carte écartée s'affiche dessous.
- **Réglage** `BOGAM_GPU` : `auto` (défaut), `nvidia`, `intel` ou `logiciel` (processeur seul).
- **Côté Docker** : `docker-compose.yml` donne au conteneur la NVIDIA (CDI `nvidia.com/gpu=all`) et l'Intel (`/dev/dri` + groupe `render`, 991 sur ce serveur). Si le fichier CDI de la NVIDIA disparaît de la machine, Docker refuse de démarrer : retirer alors la ligne `nvidia.com/gpu=all`.
- Sans carte visible dans le conteneur (tests, développement) : un seul lancement, au processeur, comme avant.

## Objectifs de défenses

Dans **Réglage → Protection et exploration → Construction des défenses**, indiquez les quantités à maintenir pour chaque type, dans les groupes **Toutes les planètes** et **Toutes les lunes**, puis enregistrez et activez la tâche. Les quantités s’appliquent à chaque astre du groupe. Les objectifs des planètes et ceux des lunes sont indépendants.

Le bot construit seulement le manque, en comptant les défenses présentes et en production. Il reconstruit donc les pertes constatées lors des contrôles suivants. Les réglages sont conservés dans `/data/reglage.json` après redémarrage. La tâche respecte le sommeil et la pause ; elle attend les ressources et les prérequis locaux, sans organiser de transport. Un objectif à 0 désactive la construction du type concerné, sans supprimer les défenses existantes. Les deux boucliers sont chacun limités à un exemplaire par astre. Les missiles sont réservés aux planètes, dans la limite de la place du silo, file comprise.
