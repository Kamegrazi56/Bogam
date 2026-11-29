# Bogam

Automatisation pour le jeu en ligne Ogame, avec une interface web légère.
Le conteneur écoute sur le port **1020** ; les réglages et la session sont
conservés dans `/data` (volume `bogam-data`).

## Déployer avec Portainer (sans build)

1. Portainer → *Stacks* → *Add stack* → *Web editor*.
2. Coller le contenu de [`docker-compose.yml`](docker-compose.yml) :

```yaml
services:
  bogam:
    image: ghcr.io/kamegrazi56/bogam:latest
    ports:
      - "1020:1020"
    volumes:
      - bogam-data:/data
    restart: unless-stopped

volumes:
  bogam-data:
```

3. *Deploy the stack*, puis ouvrir `http://ADRESSE_DU_SERVEUR:1020`.

Pour fixer une version précise, remplacer `latest` par `sha-<commit complet>`
(ex. `ghcr.io/kamegrazi56/bogam:sha-36ddcb1b…`).

## Onglet « Écran »

L'onglet **Écran** (`/ecran`) affiche en direct le navigateur de Bogam et permet de
le piloter à la main : clics, molette, clavier et collage (Ctrl+V).

1. Cliquer sur *Ouvrir le navigateur* : il s'ouvre sur le lobby Ogame (la session
   enregistrée, si elle existe, est utilisée).
2. Cliquer sur l'image pour donner la main au clavier.
3. *Fermer le navigateur* libère la mémoire du conteneur.

**La connexion est gardée.** Les cookies du navigateur sont enregistrés dans
`/data/session.json` (droits 0600) toutes les minutes et à la fermeture : après un
redémarrage du conteneur, la session est rechargée. Ils ne sont pas écrasés si le
navigateur est déconnecté. Si le site a fini par expirer la session, il faut se reconnecter.
« Effacer identifiants et session » (onglet Connexion) supprime ce fichier.

**Rapport technique :** en bas de l'onglet, un lien ouvre un texte qui résume ce que le
navigateur a contacté (adresses sans paramètres, en-têtes de sécurité, noms et attributs
des cookies, WebSocket). Il ne contient jamais de valeur de cookie, de mot de passe, de
paramètre ni de contenu de page. Il sert à préparer l'affichage du jeu par proxy.

Si le jeu s'ouvre dans un nouvel onglet, l'écran suit automatiquement ce nouvel onglet.
Attention : l'interface web n'a pas de mot de passe ; toute personne qui peut ouvrir
le port 1020 peut voir et piloter ce navigateur. Bogam est prévu pour un réseau local :
ne pas exposer ce port sur Internet.

## Onglet « Journal »

L'onglet **Journal** (`/journal`) liste ce que Bogam a fait, de la plus récente à la plus ancienne :
constructions, recherches, expéditions lancées, clics de lancement du serveur, session perdue et relance,
passages terminés, bouton BOT On/Off et « Forcer le passage ». Un menu permet de n'afficher qu'une fonctionnalité.
La vérification de routine « session valide » n'est pas écrite (elle remplirait le journal pour rien).

Les 500 dernières lignes sont gardées dans `/data/journal.json` : elles survivent à un redémarrage du conteneur.
La page se met à jour au rechargement (lien « Actualiser »). Le journal de chaque fonctionnalité, dans Réglages, existe toujours.

## Onglet « Réglages »

L'onglet **Réglages** (`/reglages`) est un formulaire : on remplit des champs, puis on
clique sur *Enregistrer* dans la section voulue. Chaque champ a une aide (pastille « ? »).
Une saisie refusée n'écrase rien et reste affichée avec la raison. *Remettre les valeurs
par défaut* est disponible pour chaque section. Une modification est prise en compte tout
de suite, sans redémarrage.

Les valeurs sont gardées dans `/data/reglages/` (`reglages.json`, `compte_principal.json`),
sans qu'il soit nécessaire d'ouvrir ces fichiers. Aujourd'hui, l'**adresse du lobby**
(section Général) sert à la connexion et à l'onglet Écran, et le **serveur à lancer**
(section Compte principal) sert au lancement automatique (voir plus bas). Le **nom du
compte** est seulement enregistré. L'e-mail et le mot de passe restent dans l'onglet
Connexion (`identifiants.json`, `session.json`) et ne sont pas affichés dans Réglages.

### Interrupteur et délai aléatoire de chaque fonctionnalité

Chaque fonctionnalité qui tourne en arrière-plan a **sa propre page** dans *Réglages* (menu de gauche) :
*Lancement du serveur*, *Surveillance de la session*, *Constructions*, *Expéditions*, *Recherche*, *Recherches formes de vie*, *Découverte formes de vie*, *Import / export*, *Ferrailleur* et *Banque flotte*. En haut à droite de chaque page, une
**carte** réunit :
- l'**interrupteur** (Activée / Éteinte) ;
- pour la surveillance, les constructions, les expéditions et les recherches, le délai **aléatoire** : « *Relancer toutes les X h Y min à X h Y min* ».
  Entre deux passages, Bogam attend une durée tirée au hasard entre ces deux bornes ; même valeur aux deux = délai fixe.
  Heures entières (0 à 24), minutes de 0 à 59 ; au moins 1 minute, au plus 24 h ; le minimum ne peut pas dépasser le maximum ;
- le **prochain passage** et le **dernier passage** avec ce qu'il a fait (par ex. « 0 construction(s) lancée(s) »,
  « session valide »). Ce suivi est gardé en mémoire : il repart de zéro au redémarrage.

On clique sur *Enregistrer* dans la carte ; une saisie refusée n'écrit rien et la raison s'affiche.

À côté de *Enregistrer*, le bouton **Forcer le passage** (pages à délai) lance un passage **tout de suite**, sans attendre la fin du délai.
Il ne change aucun réglage (ce qui est tapé sans *Enregistrer* est ignoré). Il respecte l'interrupteur enregistré, le bouton On/Off et le planning :
refusé si la fonctionnalité est éteinte, si le jeu n'est pas ouvert ou s'il n'y a rien à faire. Une demande non prise en compte est oubliée après 10 min.
Après un passage forcé, le délai repart à zéro.

| Fonctionnalité | Interrupteur éteint | Délai entre deux passages | Par défaut |
|---|---|---|---|
| Lancement du serveur | rien n'est lancé (ni à l'ouverture du navigateur, ni au démarrage du conteneur, ni après une session perdue) | non réglable (Bogam regarde le lobby toutes les 3 secondes) | allumé |
| Surveillance de la session | pas de vérification ni de relance (la relance passe par le lancement : il doit être allumé aussi) | réglable | allumée, 1 min |
| Constructions | rien n'est construit (la lecture des planètes reste possible) | réglable | éteintes, 5 min |
| Expéditions | aucune flotte n'est envoyée | réglable | éteintes, 10 min |
| Recherche | aucune recherche n'est lancée | réglable | éteinte, 10 min |
| Recherches formes de vie | aucune recherche de forme de vie n'est lancée | réglable | éteintes, 10 min |
| Découverte formes de vie | aucun vaisseau d'exploration n'est envoyé | réglable | éteinte, 30 min |
| Import / export | rien n'est payé ni récupéré | réglable | éteint, 1 h |
| Ferrailleur | aucun vaisseau n'est ferraillé | réglable | éteint, 1 h |
| Banque flotte | aucune flotte n'est renvoyée | réglable | éteinte, 5 min |

Les valeurs par défaut reprennent le fonctionnement d'avant (délais fixes). Un réglage est pris en compte au passage
suivant, sans redémarrage. Après un échec d'un passage de construction, le nouvel essai a lieu au bout du délai tiré,
mais au plus 60 s. Les valeurs sont dans `/data/reglages/fonctionnalites.json` (et `constructions.json` pour
l'interrupteur des constructions). Enregistrer le tableau des objectifs de construction ne change pas l'interrupteur.

### Lancement automatique du serveur

Dans **Réglages → Compte principal**, le champ *Serveur à lancer* contient le nom du serveur
(univers) tel qu'il est écrit dans la liste de vos comptes du lobby. Vide : rien n'est lancé.
Une fois le navigateur ouvert dans l'onglet **Écran**, Bogam regarde toutes les 3 secondes
(pendant 10 minutes) si le lobby est affiché et connecté ; il clique alors sur « Jouer » à côté
du serveur de ce nom (deux clics successifs, voir plus bas). L'état s'affiche au-dessus de l'écran. Rien n'est cliqué si
le nom n'est pas trouvé, ou si son bloc n'a pas son propre bouton « Jouer ».

**Relance automatique si la session de jeu est perdue** (ex. après un temps d'inactivité). Quand un
« Serveur à lancer » est réglé et que le jeu a été ouvert, Bogam vérifie chaque minute que le jeu accepte
encore sa session. **Vu sur le vrai jeu** : session perdue → le serveur de jeu répond par une redirection vers
le lobby. Après deux constats espacés de 15 secondes (une erreur passagère ne suffit pas), Bogam retourne au
lobby et refait le lancement (deux clics sur « Jouer »), puis l'onglet Écran l'indique. Au plus **3 relances par
heure** : au-delà, Bogam s'arrête et le dit, car une autre connexion au jeu (la vôtre, sur un autre appareil)
est peut-être en train de lui prendre la session ; fermer puis rouvrir le navigateur de l'onglet Écran remet
le compteur à zéro. La relance ne fonctionne que si le **lobby est toujours connecté** (pas de saisie
automatique du mot de passe) ; sinon l'onglet Écran demande de se reconnecter. Les constructions automatiques
notent « session de jeu perdue » dans leur journal et reprennent après la relance.
**Attention :** relancer le jeu déconnecte toute autre connexion à votre compte (Ogame n'admet qu'une session).

**Après un redémarrage du conteneur** : si un serveur est saisi ET qu'une session connectée a été
enregistrée (`session.json`), Bogam ouvre tout seul le navigateur au démarrage et lance le
serveur, sans rien à faire dans l'onglet Écran. Sans serveur saisi ou sans session, il n'ouvre rien.
Si la session a expiré, le lobby demande la connexion : rien n'est lancé et l'onglet Écran l'indique
au bout de 10 minutes (reconnectez-vous alors dans l'onglet Écran).

**Vu sur le vrai lobby** (rapport de structure, page connectée) : le lancement se fait en **deux clics**.
1. Sur l'accueil du lobby, un bloc contient un bouton « Jouer » (placé dans un lien) et, à côté, le texte
   « Galileo – Joueurs : 827 ». Ce « Jouer » ouvre la page **Vos comptes** (`/fr_FR/accounts`).
2. Dans « Vos comptes », chaque ligne a le nom du serveur (« Galileo ») et son propre bouton « Jouer » :
   c'est lui qui ouvre le jeu.

Bogam repère le nom saisi seul **ou suivi d'un tiret**, jamais comme début d'un autre nom (« Galileo 2 »
n'est pas « Galileo »), clique sur le « Jouer » de son bloc, puis recommence sur la page suivante.
Il annonce « lancé automatiquement » seulement quand le jeu est réellement ouvert ; après 4 clics sans
jeu ouvert, il s'arrête et le dit. Les boutons « Départ » (nouveaux univers) ne sont jamais cliqués.

**Diagnostic** : le rapport de l'onglet Écran (`/ecran/rapport`), navigateur ouvert, se termine par une
section « Structure de la page actuelle » : pour chaque élément qui contient « Jouer » ou le nom du
serveur, la balise, les premières classes, les parents et s'il est visible. Aucun autre texte de la page.
Sert à adapter le lancement à la vraie page du lobby.

**Pas encore vu** : ce que fait le lobby si le compte n'a pas encore le serveur saisi, ou en cas de captcha.

### Constructions automatiques (Réglages → Constructions)

Bogam peut améliorer tout seul les bâtiments des pages **Ressources**, **Installations** et **Formes de vie**,
planète par planète (les lunes ne sont pas gérées).

1. Ouvrir le jeu dans le navigateur de l'onglet **Écran** (le serveur doit être lancé).
2. **Réglages → Constructions → Lire mes planètes dans le jeu** : Bogam lit vos planètes et leurs bâtiments
   (3 pages par planète, avec des pauses ; cela prend quelques minutes).
3. Un **tableau** montre toutes les planètes en colonnes et les bâtiments en lignes (groupes Ressources,
   Installations, Formes de vie, que l'on peut replier). Chaque case affiche le niveau actuel, ou
   « niveau → objectif » en jaune quand un objectif est réglé. Sous chaque case, **+1** monte l'objectif de 1
   (niveau actuel + 1 si la case n'a pas d'objectif) et **−** le baisse de 1 (l'objectif disparaît quand il
   rejoint le niveau actuel). Le **+1** à gauche d'un bâtiment s'applique à toutes les planètes. Une case « — » :
   cette planète n'a pas ce bâtiment (les formes de vie diffèrent d'une planète à l'autre). Régler les objectifs, puis *Enregistrer* (tout le tableau est enregistré d'un coup) ; l'interrupteur et le délai
   sont dans la carte en haut de la page. **Rien n'est construit tant que l'interrupteur est éteint** (état de départ).

Règle : toutes les 5 minutes, pour chaque planète réglée, si la file de construction est libre, Bogam améliore le
premier bâtiment de la liste dont le niveau est sous l'objectif **et que le jeu autorise tout de suite** (ressources
suffisantes). Un bâtiment trop cher est sauté jusqu'à ce qu'il soit abordable. Une seule construction à la fois par file
(Ressources et Installations partagent une file ; les Formes de vie ont la leur). Ce travail se fait dans un second
navigateur invisible : il ne gêne pas l'écran de l'onglet Écran. Le journal en bas de la page montre ce qui a été fait
(il est vidé au redémarrage).

**Vu sur le vrai jeu** (28/11/2026) : structure des pages, files libres, boutons « Développer », et un vrai clic de
construction fait par Bogam (Centrale électrique solaire, niveau 2 → 3). Une amélioration de bas niveau dure environ 1
seconde : après le clic, Bogam recharge la page et compte la construction comme réussie si la file est occupée **ou**
si le niveau a monté. **Pas encore vu** : l'aspect d'une file occupée (une file dont l'état n'est pas lisible est
traitée comme occupée). Le journal explique chaque décision (« rien à construire : … ») sans se répéter.

### Expéditions automatiques (Réglages → Expéditions)

Bogam remplit les **slots d'expédition** libres en envoyant la flotte que vous avez réglée, **en position 16** de la galaxie
et du système de la planète de départ (c'est la destination proposée par défaut par le jeu, seule la position change).

À régler dans la page :
- l'**interrupteur** et le **délai aléatoire** entre deux passages (carte en haut) ;
- la **flotte** : le nombre de vaisseaux de chaque type à envoyer à chaque expédition (case vide : aucun) ;
- les **planètes de départ** (cases à cocher). Elles viennent de la lecture des planètes faite dans la page *Constructions* :
  tant qu'elle n'a pas eu lieu, la liste est vide.
- le **nombre maximum d'expéditions par planète** (une case par planète, de 1 à 99) : Bogam n'envoie pas plus d'expéditions que ce
  nombre depuis cette planète à chaque passage. Case vide : pas de limite (seuls les slots libres et les vaisseaux comptent).
  Chaque expédition emporte la flotte entière : s'il manque un seul vaisseau de la flotte sur la planète, rien ne part de cette planète.

À chaque passage, Bogam lit sur la page Flotte du jeu « Expéditions : x/y » et « Flottes : x/y » (les slots sont ceux du compte, pas
d'une planète), puis, planète après planète dans l'ordre de la liste, envoie la flotte autant de fois que les slots libres **et** les
vaisseaux présents sur la planète le permettent. Les nombres de slots lus s'affichent en haut de la page. Planètes seulement (pas les lunes).
Le temps d'expédition reste celui proposé par le jeu (1 h). Rien n'est envoyé hors des plages du planning ou bouton sur Off.

**Sécurité.** Une flotte envoyée ne se rattrape pas : Bogam contrôle chaque étape avant de cliquer sur « Envoyer la flotte »
(vaisseaux saisis, destination, mission Expédition possible) ; au moindre doute il n'envoie rien et le dit dans le journal.
Après un envoi il relit les compteurs : s'ils n'ont pas augmenté, ou en cas d'erreur pendant l'envoi, il se **suspend** (plus aucun envoi)
jusqu'à ce que vous enregistriez de nouveau le formulaire, ou qu'il redémarre. Les réglages sont dans `/data/reglages/expeditions.json`.

### Recherche automatique (Réglages → Recherche)

Bogam lance les recherches jusqu'au niveau que vous avez réglé. **La recherche est commune à toutes les planètes** : il n'y a
qu'une file pour tout le compte. Si une recherche est en cours, elle l'est pour toutes les planètes, et Bogam n'en lance pas
une autre (même si le jeu laisse encore voir les boutons).

À régler dans la page :
- l'**interrupteur** et le **délai aléatoire** entre deux passages (carte en haut) ;
- le **niveau voulu** pour chacune des 16 recherches (case vide : pas d'objectif). Elles sont traitées de haut en bas ;
- les **planètes à utiliser** (cases à cocher, comme pour les expéditions). Les ressources d'une recherche sont prises sur la
  planète choisie : Bogam essaie les planètes cochées dans l'ordre de la liste et lance la première recherche que le jeu autorise.

À chaque passage, si la file est libre, Bogam lance **une seule** recherche (le bouton « Rechercher », jamais le bouton « +5 »),
recharge la page et vérifie qu'une recherche est bien en cours. Planètes seulement (pas les lunes). Rien n'est lancé hors des plages
du planning ou bouton sur Off. Les réglages sont dans `/data/reglages/recherche.json`.

### Recherches des formes de vie (Réglages → Recherches formes de vie)

Bogam lance les recherches des formes de vie jusqu'au niveau que vous avez réglé. **Contrairement à la recherche de technologies,
chaque planète a sa propre file** : une recherche en cours sur une planète n'empêche pas d'en lancer une sur une autre
(observé sur le vrai jeu). C'est la page « Évolution de la forme de vie » du jeu (icône du menu de gauche, ou bouton « Forme de vie »
puis « Évolution de la forme de vie ») : **3 niveaux de 6 emplacements** par planète. **Bogam repère chaque recherche par son
emplacement** (niveau 2, 3ᵉ emplacement…), jamais par son nom : la recherche qui occupe un emplacement change avec la forme de vie de la
planète. Les niveaux sont propres à chaque planète. Les anciens réglages (par recherche) sont convertis automatiquement en emplacements.

À régler dans la page :
- l'**interrupteur** et le **délai aléatoire** entre deux passages (carte en haut) ;
- cliquer sur **Lire mes recherches dans le jeu** (jeu ouvert dans l'onglet Écran) : Bogam lit les planètes et leurs recherches ;
- dans le tableau (une colonne par planète, comme les constructions ; une ligne par emplacement, regroupées par niveau), le **niveau voulu** de chaque emplacement (case vide : pas d'objectif). Le nom actuel de la recherche s'affiche au survol de la case.

À chaque passage, sur chaque planète réglée dont la file est libre, Bogam lance **une seule** recherche : la première de la page dont
le niveau est sous l'objectif et que le jeu autorise tout de suite (le bouton « Rechercher », jamais le bouton « +5 »). Il recharge
la page et vérifie qu'une recherche est bien en cours, puis passe à la planète suivante. Si la file d'une planète est occupée ou
illisible, il n'y touche pas. Planètes seulement (pas les lunes). Rien n'est lancé hors des plages du planning ou bouton sur Off.
Les objectifs sont dans `/data/reglages/recherche_vie.json`, la dernière lecture dans `recherche_vie_catalogue.json`.

### Découverte des formes de vie (Réglages → Découverte formes de vie)

Cette fonction **fait gagner des artefacts**. Dans la vue Galaxie, chaque position a un lien de découverte (mission « Rechercher des formes
de vie » du jeu). **Le jeu envoie toujours un seul vaisseau** par position : le nombre de vaisseaux ne se choisit pas. Une fois une position
découverte, le jeu la bloque pendant plusieurs jours : Bogam ne compte pas ce délai, il saute simplement les positions où le jeu ne propose
plus de lien.

À régler dans la page :
- l'**interrupteur** et le **délai aléatoire** entre deux boucles (carte en haut ; éteinte et 30 min par défaut) ;
- la **planète de départ** (une seule, choisie dans une liste ; planètes lues dans la page Constructions) ;
- le **nombre maximum de slots par boucle** (de 1 à 99 ; case vide : 1). Un slot de flotte correspond à un envoi.

À chaque boucle, Bogam parcourt la galaxie **système par système** : il part du système de la planète de départ (dans sa galaxie), puis avance de 1 en 1,
avec retour au système 1 après le dernier. Dans chaque système, il envoie un vaisseau sur chaque position que le jeu propose (de la 1 à la 15),
en ignorant vos propres planètes et les positions déjà en route ou bloquées. Il s'arrête quand le maximum de slots de la boucle est atteint,
quand le compte n'a plus de slot de flotte libre, ou après 60 systèmes parcourus. **La boucle suivante reprend au système où il s'est arrêté**
(gardé dans `/data/decouverte_vie_curseur.json`, donc aussi après un redémarrage ; changer de planète de départ remet le parcours à zéro).
Après chaque clic, il vérifie que le jeu a bien pris l'envoi ; sinon il arrête la boucle. **Chaque envoi occupe un slot de flotte** : il peut concurrencer
les expéditions, gardez un maximum bas. Planète seulement (pas les lunes). Rien n'est envoyé hors des plages du planning ou bouton sur Off.
Les réglages sont dans `/data/reglages/decouverte_vie.json`.

### Import / export (Réglages → Import / export)

Chez les marchands du jeu, des conteneurs « au contenu inconnu » sont proposés chaque jour et s'achètent avec des ressources.
Bogam fait le même chemin que vous : **Marchands → Import / export → attribuer une ressource → Payer → Prendre l'objet**.

À régler dans la page :
- l'**interrupteur** et le **délai aléatoire** entre deux passages (carte en haut ; éteint et 1 h par défaut) ;
- la **planète** dont les ressources sont utilisées (une seule, choisie dans une liste ; planètes lues dans la page Constructions) ;
- la **ressource** à utiliser : Métal, Cristal ou Deutérium. Sans planète ou sans ressource, rien n'est payé.

À chaque passage, Bogam ouvre la page Import / export pour cette planète, lit le prix de l'offre et ce que la planète peut donner. **S'il n'y a pas
assez de la ressource choisie, il ne paie rien** (et le note dans le journal). Sinon il clique sur le bouton « >> » de la ressource (le jeu
remplit la quantité nécessaire), vérifie que « Payer » est devenu cliquable et que le total atteint le prix, paie, puis clique sur **« Prendre l'objet »**.
Si un objet déjà payé attend d'être récupéré, il le récupère sans payer une deuxième fois. **Un seul achat par passage.**
**Bogam ne clique jamais sur « Échanger »**, qui coûte 500 d'antimatière. Planète seulement (pas les lunes). Rien n'est payé hors des plages du planning ou bouton sur Off.

**Ce qui n'est pas encore vérifié en vrai** : la page et ses boutons ont été lus dans le jeu sans rien acheter, mais le paiement et la récupération
n'ont pas encore été essayés (à valider avec le bot). L'aspect de la page quand il n'y a plus d'offre n'a pas non plus été vu.
Les réglages sont dans `/data/reglages/import_export.json`.

### Ferrailleur (Réglages → Ferrailleur)

Chez les marchands du jeu, le ferrailleur reprend des vaisseaux contre 35 % de leur coût de construction.
Bogam fait le même chemin que vous : **Marchands → Ferrailleur → écrire le nombre de vaisseaux → Mettre à la ferraille → Oui**.

À régler dans la page :
- l'**interrupteur** et le **délai aléatoire** entre deux passages (carte en haut ; éteint et 1 h par défaut) ;
- pour chaque planète et chaque type de vaisseau, le **nombre à GARDER** sur la planète. Bogam ferraille tous les autres.
  **Case vide : ce type n'est jamais touché** (c'est le moyen de protéger les vaisseaux qu'on ne veut pas perdre ; `0` = tout ferrailler).
  Une planète dont toutes les cases sont vides n'est pas visitée.

À chaque passage, Bogam ouvre la page Ferrailleur de la planète, lit combien il y a de chaque vaisseau, écrit `présents − à garder`
dans les champs des types réglés, vérifie que le jeu a bien pris ces nombres (et que « Mettre à la ferraille » est devenu cliquable),
valide, puis compare ce qui reste avec ce qu'il devait garder. **Un ferraillage ne se rattrape pas** : si le jeu en a pris trop,
Bogam se **suspend** (plus rien n'est ferraillé) jusqu'à ce que la page soit enregistrée de nouveau. Il ne ferraille jamais de
défenses, ne clique jamais sur « Négocier » (antimatière), et ne gère pas les lunes. Rien n'est ferraillé hors des plages du planning
ou bouton sur Off.

Vérifié en vrai (29/11/2026) : la page, la fenêtre de confirmation et la réponse du jeu, avec une seule sonde ferraillée à la main.
**Pas encore vérifié en vrai** : le passage complet par le bot (à valider avec le bot).
Les réglages sont dans `/data/reglages/ferrailleur.json`.

### Banque flotte (Réglages → Banque flotte)

La « banque » est votre grosse flotte qui vole de **lune à lune** pour protéger vos ressources : tant qu'elle vole de lune à lune,
un autre joueur ne peut ni la voir ni voir son chargement. Dès qu'elle arrive sur une lune, elle est à quai et donc exposée :
Bogam la **renvoie aussitôt** vers une **autre lune choisie au hasard**, à une **vitesse choisie au hasard** (le trajet et les durées de vol varient). Elle ne vole **jamais vers une planète** (une planète peut être phalangée).

À régler dans la page :
- l'**interrupteur** et le **délai aléatoire** entre deux passages (carte en haut ; éteinte et 5 min par défaut : plus le délai est court,
  moins la flotte reste à quai) ;
- les **lunes du trajet** (au moins deux : la flotte part toujours vers une autre lune de la liste, jamais celle où elle est et, si possible, pas celle d'où elle vient). Les lunes sont lues avec
  vos planètes : si la liste est vide, cliquez sur « Lire mes planètes dans le jeu » (page Constructions) ;
- les **types de vaisseaux** de la banque : Bogam envoie **tous** ceux de ces types présents sur la lune ; les autres restent sur place ;
- la **vitesse** : de 10 % à 100 % (par défaut toute la plage). À chaque envoi, Bogam tire une vitesse au hasard entre vos deux valeurs ; plus elle est basse, plus le vol est long.
  La vitesse n'est réglable dans le jeu qu'une fois la mission choisie : Bogam la règle à ce moment-là et refuse l'envoi si le jeu ne l'a pas retenue ;
- la **durée de vol** (GRAZI-92, facultatif) : une durée **minimum** et **maximum** en heures ou en jours (par exemple de 6 h à 3 jours ; les deux ou aucune).
  Bogam demande au jeu la durée de chaque vitesse pour la destination choisie (calcul du jeu lui-même, rien n'est cliqué ni envoyé), garde les vitesses dont la
  durée tombe dans l'intervalle (et dans la plage de vitesse ci-dessus), tire une durée au hasard dans l'intervalle et prend la vitesse la plus proche : les
  durées varient d'un envoi à l'autre. Si aucune vitesse ne convient pour cette destination, il essaie une autre lune ; si aucune ne convient, **il n'envoie
  rien** et l'écrit dans le journal. Exception : en **départ d'urgence** (attaque annoncée) la flotte part quand même, avec une vitesse au hasard, et le journal le dit. Après le clic sur la
  vitesse, Bogam relit la durée affichée par le jeu et refuse l'envoi si elle sort de l'intervalle. L'**heure d'arrivée prévue** (maintenant + durée) est notée dans le journal et gardée en mémoire
  (`banque_flotte.vols_en_cours()`) pour les fonctions suivantes. Le nombre de vaisseaux n'est pas fixe : tous les vaisseaux des types cochés sont envoyés, quel que soit leur nombre ;
- **« Agir aussi en dehors des plages du planning »** : décoché (par défaut), la banque suit le planning comme les autres fonctionnalités ;
  coché, elle continue même hors des plages. Le bouton On/Off du bandeau l'arrête toujours.

À chaque passage, Bogam ouvre la page Flotte de chaque lune du trajet. Si des vaisseaux des types cochés y sont, il les envoie avec la
mission **Stationner** (celle de votre banque actuelle, observée sur la page Mouvements de flotte), vers une autre lune tirée au hasard, avec tout le
métal, le cristal et le deutérium que le jeu permet de charger. Avant de cliquer sur « Envoyer », il vérifie les vaisseaux, que la
destination est bien **une lune** aux bonnes coordonnées, la mission, la vitesse retenue et le bouton d'envoi ; après l'envoi, il vérifie que les vaisseaux
ont quitté la lune. Si ce n'est pas le cas, il se **suspend** jusqu'à ce que la page soit enregistrée de nouveau.
Si tous les slots de flotte sont pris, la flotte ne peut pas repartir : c'est écrit dans le journal.

**Sécurité contre les attaques (GRAZI-91).** Quand la banque est **à quai** (le dernier passage a vu des vaisseaux des types cochés sur une
lune du trajet), Bogam regarde **toutes les 20 à 40 secondes** (délai tiré au hasard) si le jeu annonce une attaque. Il lit d'abord le petit
compteur d'alertes du jeu (`hostile`) ; s'il est à zéro, il ne fait rien d'autre. Sinon il lit la liste des événements (la même que celle
des flottes en vol) et ne retient que les flottes **ennemies** en **attaque** ou **attaque groupée**, **à l'aller**, qui visent **une lune** du trajet. Si la banque est bien sur cette lune, elle **repart tout de suite** vers une autre lune tirée au hasard (de préférence une
lune qui n'est pas elle-même attaquée), avec le même envoi et les mêmes vérifications que le passage normal. L'attaque est prioritaire :
elle n'attend pas les autres travaux automatiques (constructions, expéditions…). L'alerte et le départ sont écrits dans le journal.
Rien n'est lu quand la banque n'est pas à quai, ni quand l'interrupteur est éteint ; le planning (ou « hors planning ») et le bouton On/Off
sont respectés. Espionnage, attaque sur une planète, flotte amie ou retour d'une flotte ennemie ne déclenchent rien.
Limite : la banque est repérée « à quai » par le passage normal (délai réglé dans la carte du haut) ; une banque arrivée entre deux passages
n'est surveillée qu'à partir du passage suivant, qui la renvoie de toute façon. Si tous les slots de flotte sont pris, elle ne peut pas
partir : c'est écrit dans le journal.
Vérifié en vrai (29/11/2026, en lecture seule) : le compteur `hostile` et la liste des événements (mise en page des lignes, mission, heure d'arrivée,
destination). **Pas observé** : une vraie ligne d'attaque ennemie (aucune n'était en cours) — la lecture suppose la même mise en page que
les lignes observées avec la classe `hostile`, missions 1 (attaque) et 2 (attaque groupée) ; à valider avec votre banque.

Vérifié en vrai (29/11/2026, en lecture seule) : la page Mouvements de flotte (votre banque : mission Stationner, de lune à lune), la page
Flotte d'une lune et ses champs, le sélecteur de vitesse (10 pas de 10 % à 100 %, utilisable après le choix de la mission ; la durée affichée change, rien n'a été envoyé). Durée (GRAZI-92, lecture seule) : `fleetDispatcher.getDuration()` (secondes), `fleetDispatcher.fleetHelper.calcDuration(distance, vitesse maximale, pas, mission)` et l'affichage `#duration` (« 73:02:05 h », heures non coupées à 24). **Pas encore vérifié en vrai** : aucun envoi n'a été fait avec cette fonctionnalité (à valider avec le bot,
d'abord avec une petite flotte).
**Regroupement des ressources (GRAZI-93, facultatif, éteint par défaut).** Pour mettre dans la banque les ressources des planètes non dépensées.
Réglages (Réglages → Banque flotte) : activer ; **seuil** (millions de ressources sur une planète pour qu'elle envoie) ; **reste** (millions : la banque repart
quand il en reste moins sur la planète d'arrivée) ; **écart maximal** (minutes) entre l'arrivée des ressources et celle de la banque ; **temps maximum à quai** (minutes).
- **Phase 1, banque en vol** (heure d'arrivée connue, gardée en mémoire à l'envoi) : chaque *autre* planète au-dessus du seuil envoie tout ce que ses petits et grands
  transporteurs peuvent porter (mission **Transporter**) vers la **planète de la lune d'arrivée**. Bogam demande au jeu la durée de chaque pas de vitesse, prend le plus lent qui
  arrive avant la banque et **attend l'heure de départ** ; si même à pleine vitesse le retard dépasse l'écart permis, rien n'est envoyé pour ce vol. Un seul envoi par planète et par vol.
- **Phase 2, banque à quai** : le passage de la banque l'enregistre et la **retient** (le journal le dit) ; les transporteurs de la planète montent les ressources sur la lune
  (mission Transporter, 100 %), par envois successifs ; la banque repart quand il reste moins que le « reste » sur la planète **et** que le dernier envoi est arrivé, ou au temps maximum
  à quai, ou s'il n'y a plus de transporteur, ou si la planète est illisible (jamais de retenue sur un doute).
- L'**attaque reste prioritaire** : le départ d'urgence ne passe jamais par le regroupement et ne l'attend pas ; les ressources sont exposées pendant le regroupement (risque accepté).
- Une boucle dédiée regarde toutes les 15 s s'il y a quelque chose à faire (elle cherche aussi la banque à l'heure de son arrivée prévue, sans attendre le passage normal) ;
  elle suit l'interrupteur et le planning de la banque, partage le verrou des autres travaux automatiques, et ne prend le verrou de la banque que le temps d'une tâche.
- Chaque envoi est vérifié AVANT le clic (mission proposée par le jeu, destination et type de cible, vaisseaux, vitesse, chargement non vide, arrivée dans l'écart) puis contrôlé APRÈS
  (les transporteurs ont quitté la planète) ; en cas de doute après un clic, **le regroupement se suspend** (pas la banque) jusqu'à l'enregistrement des réglages.
- **Pas observé** (le jeu n'était pas ouvert pendant le développement, aucun envoi réel) : la page Flotte d'une **planète** avec une vraie flotte, le numéro de la mission Transporter (3, comme
  dans le jeu ; le bouton `#button3` doit être actif avant tout clic), la valeur du type « planète » de la destination (reprise de `currentPlanet.type` de la planète de départ), le message du jeu
  après l'envoi. À valider avec le joueur, d'abord avec une petite quantité et peu de transporteurs.
Limites : l'heure d'arrivée de la banque est perdue au redémarrage (pas de phase 1 pour le vol en cours à ce moment-là) ; la capacité des transporteurs limite chaque envoi ; les durées d'un
vol planète → lune sont très courtes, mais plusieurs envois sont nécessaires si la planète a beaucoup plus de ressources que les transporteurs ne peuvent en porter.
**Dépense des ressources pour les constructions (GRAZI-94, facultatif, éteint par défaut).** Quand la banque est à quai, si la planète de la lune a une construction que la fonctionnalité
**Constructions** voudrait lancer (bâtiment sous son objectif, file libre) mais que le jeu refuse faute de ressources, Bogam envoie de la lune vers la planète ce qui manque **plus une marge**.
Réglages (Réglages → Banque flotte) : activer ; **marge** en pour cent de ce qui manque, **par planète** (10 % par défaut) ; **attente maximale** de la banque à quai (30 min par défaut).
- Constructions doit être allumée avec des objectifs pour la planète ; sinon la banque n'est pas retenue. Si un bâtiment peut déjà être lancé tout de suite, Constructions s'en charge seule : rien n'est envoyé.
- Le coût est lu dans le jeu (`technologydetails`, bloc `.costs`, lecture seule) et le niveau annoncé doit être le niveau suivant ; une construction dont le coût n'est pas en métal / cristal / deutérium est laissée de côté. Une construction par file (bâtiments, formes de vie) ; les coûts s'additionnent.
- **Les vaisseaux de la banque** (types cochés présents sur la lune) portent les ressources : ceux qui portent le plus par vaisseau d'abord, le moins possible, avec 1 % de capacité en plus ; mission Transporter à 100 % de vitesse, chargement exact saisi puis vérifié.
- **Si la lune n'a pas assez de ressources ou la banque pas assez de capacité, rien n'est envoyé** (un envoi partiel ne lancerait pas la construction) : le journal le dit et la banque repart.
- À l'arrivée des ressources, Bogam lance tout de suite un passage de **Constructions pour cette planète** (si Constructions est dans son planning). La banque attend ensuite le **retour** des vaisseaux (heure estimée puis relecture de la lune), au plus l'attente maximale.
- Pendant ce temps le regroupement ne remonte pas les ressources de la planète ; l'attaque reste prioritaire (départ immédiat, jamais retardé par ce module). Après un doute sur un envoi, **la dépense se suspend** (pas la banque) jusqu'à l'enregistrement des réglages.
- **Observé** (29/11/2026, lecture seule) : l'endpoint du coût et son HTML, `shipsData[id].baseCargoCapacity`, les champs `#metal` `#crystal` `#deuterium`, `fleetDispatcher.getCargoCapacity()`. **Pas observé** : la saisie de quantités précises dans ces champs
  (désactivés tant qu'aucune mission n'est possible) et l'envoi réel ; le chargement lu doit donc être exactement celui voulu, sinon l'envoi est refusé. À valider avec le joueur, d'abord sur une petite construction.

Les réglages sont dans `/data/reglages/banque_flotte.json`.

## Onglet « Jeu » (expérimental)

L'onglet **Jeu** affiche le jeu dans votre propre navigateur, relayé par Bogam
(même principe que le proxy local de TBot).

1. Onglet **Écran** : ouvrir le navigateur, se connecter, entrer dans l'univers.
2. Onglet **Jeu** : quand le jeu est détecté, il s'affiche dans la page (un lien permet aussi de l'ouvrir dans un nouvel onglet).

Comment ça marche : Bogam relaie les requêtes vers le serveur de l'univers (`sNNN-fr.ogame.gameforge.com`)
avec la session du navigateur de l'Écran, qui doit rester ouvert. Votre navigateur ne reçoit
pas les cookies du jeu. Seuls les chemins `/game/`, `/assets/`, `/cdn/` et `/headerCache/` de
ce serveur sont relayés ; le lobby ne l'est pas. Les images et scripts des serveurs de
contenu (`gfN.geo.gfsrv.net`) sont chargés directement. Le temps réel (`socket.io`, chat,
notifications) n'est pas relayé.

Attention : il n'y a pas de mot de passe ; toute personne qui atteint le port 1020 peut
jouer avec votre session. Réseau local uniquement.

## Publication de l'image

Le workflow `.github/workflows/docker-publish.yml` construit l'image à chaque
changement sur `main` et la publie sur `ghcr.io/kamegrazi56/bogam` avec les
tags `latest`, `main` et `sha-<commit>`.

### Rendre le package public (à faire une seule fois)

GHCR crée le package en **privé**. Pour que Portainer puisse le télécharger
sans identifiants :

1. GitHub → profil `Kamegrazi56` → onglet *Packages* → `bogam`.
2. *Package settings* → *Danger Zone* → *Change visibility* → **Public**.

Vérification : `docker pull ghcr.io/kamegrazi56/bogam:latest` doit fonctionner
sans `docker login`.

## Développement

```sh
python -m venv .venv && .venv/bin/pip install -r requirements-dev.txt
.venv/bin/python -m pytest
```
