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

## Mot de passe de l'interface

À la **première visite**, Bogam demande de choisir un mot de passe (8 caractères au moins).
Tant qu'aucun mot de passe n'est choisi, la première personne qui ouvre la page peut le
faire : ouvrez donc la page juste après le déploiement. Ensuite, tous les onglets (dont
l'écran du navigateur) demandent ce mot de passe. Le mot de passe est enregistré haché
(`/data/acces.json`), jamais en clair ; la connexion dure 7 jours ; après 5 essais ratés
d'une même adresse, il faut attendre 1 minute. Le changer : onglet *Réglages*. Oublié :
supprimer `acces.json` dans `/data`, puis rouvrir la page.

Limite : la page n'est pas chiffrée (HTTP). Sur un réseau non fiable, placer Bogam derrière
un accès chiffré (VPN, proxy HTTPS).

## Onglet « Écran »

L'onglet **Écran** (`/ecran`) affiche en direct le navigateur de Bogam et permet de
le piloter à la main : clics, molette, clavier et collage (Ctrl+V).

1. Cliquer sur *Ouvrir le navigateur* : il s'ouvre sur le lobby Ogame (la session
   enregistrée, si elle existe, est utilisée en lecture seule).
2. Cliquer sur l'image pour donner la main au clavier.
3. *Fermer le navigateur* libère la mémoire du conteneur.

Si le jeu s'ouvre dans un nouvel onglet, l'écran suit automatiquement ce nouvel onglet.
Ce navigateur est protégé par le mot de passe de l'interface (voir *Mot de passe de
l'interface* ci-dessous).

## Onglet « Réglages »

L'onglet **Réglages** (`/reglages`) est un formulaire : on remplit des champs, puis on
clique sur *Enregistrer* dans la section voulue. Chaque champ a une aide (pastille « ? »).
Une saisie refusée n'écrase rien et reste affichée avec la raison. *Remettre les valeurs
par défaut* est disponible pour chaque section. Une modification est prise en compte tout
de suite, sans redémarrage.

Les valeurs sont gardées dans `/data/reglages/` (`reglages.json`, `compte_principal.json`),
sans qu'il soit nécessaire d'ouvrir ces fichiers. Aujourd'hui, seule l'**adresse du lobby**
(section Général) a un effet : elle sert à la connexion et à l'onglet Écran. Le **nom du
compte** est seulement enregistré. L'e-mail et le mot de passe restent dans l'onglet
Connexion (`identifiants.json`, `session.json`) et ne sont pas affichés dans Réglages.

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
