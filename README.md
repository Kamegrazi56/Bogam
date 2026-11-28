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
