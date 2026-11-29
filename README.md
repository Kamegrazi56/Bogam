# Bogam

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
