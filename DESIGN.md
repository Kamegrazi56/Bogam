# Charte graphique — Bogam

Document de référence de l’identité visuelle de **Bogam**, défini et validé sur le ticket `GRAZI-242`.
Toutes les pages de l’interface (`/compte`, `/ecran`, `/jeu`, `/construire`, `/journal`, `/reglage`) suivent cette charte via le paquet commun `pkg/habillage`.

---

## 1. Direction visuelle

- **Univers** : interface de pilotage spatiale et futuriste, inspirée de l’ADN visuel d’**OGame v12** (châssis acier/carbone très sombre `#0D1014` / `#13181D`, bleu acier `#6F9FC8`, codes d’état vert / ambre / rouge), modernisée pour une utilisation quotidienne prolongée.
- **Posture (mode pilotage / *Operate*)** : la lisibilité, la hiérarchie immédiate et la cohérence passent avant l’effet décoratif. Le caractère futuriste s’exprime par des surfaces sombres stratifiées, une géométrie tendue, des titres biseautés et des accents cyan précis — jamais par une surcharge de néons ou d’animations gratuites.

---

## 2. Couleurs — Piste A « Passerelle Tactique »

Tous les couples texte/fond respectent les seuils de lisibilité **WCAG AA/AAA** (contrastes mesurés sur le panneau principal `#111822`).

### Surfaces et châssis

| Jeton CSS | Valeur | Rôle |
|---|---|---|
| `--creux` | `#060A0F` | Plan −1 : champs de saisie, terminal `Journal`, cadres `Écran` et `Jeu`, grille horaire |
| `--fond` | `#080C12` | Plan 0 : fond global spatial de toutes les pages |
| `--haut` | `rgba(14, 21, 32, 0.92)` | Plan +3 : barre du haut fixe (`#0E1520` plein) et barre d’enregistrement fixe |
| `--carte` | `#111822` | Plan +1 : panneaux, cartes, tableaux, barre latérale de `Réglage` |
| `--carte2` | `#192331` | Plan +2 : en-têtes de tableaux, éléments au survol, boutons secondaires |

### Bordures (4 niveaux)

| Niveau | Jeton CSS | Valeur | Contraste / Usage |
|---|---|---|---|
| 1 — Structurelle | `--bord` | `#28384D` (`1 px`) | Contours de cartes, tableaux, séparateurs, barre du haut |
| 2 — Interactive | `--bord-fort` | `#4E6B8A` (`1 px`) | Contraste `3,22:1` : contours de champs, listes et boutons secondaires |
| 3 — Active | `--bord-actif` / `--clair` | `#2A5B82` / `#4DC4FF` | Onglet courant, rubrique active, bouton principal |
| 4 — État & Focus | `--clair` / `--rouge` | `2 px` | Focus clavier (`outline: 2px solid #4DC4FF`, décalage `2 px`), champ invalide (`2 px solid #F87171`) |

### Textes et icônes

| Jeton CSS | Valeur | Contraste sur `#111822` | Rôle |
|---|---|---|---|
| `--texte` | `#EDF3FA` | `15,97:1` (AAA) | Titres, libellés, valeurs principales |
| `--doux` | `#9FB4CC` | `8,39:1` (AAA) | Descriptions, sous-titres, **teinte par défaut des icônes (« atténué »)** |
| `--discret` | `#7D95B0` | `5,77:1` (AA) | Horodatages, métadonnées, indications secondaires |

### Accents et actions

| Jeton CSS | Valeur | Contraste | Rôle |
|---|---|---|---|
| `--bleu` | `#1868A6` | `5,88:1` (texte `#FFFFFF`, AA) | Bouton d’action principale au repos |
| `--bleu-vif` | `#1F7BC0` | `4,51:1` (texte `#FFFFFF`, AA) | Bouton d’action principale au survol |
| `--clair` | `#4DC4FF` | `9,05:1` sur `#111822` (AAA) | Liens, onglet/rubrique actif, focus clavier, repères HUD |
| `--bleu-fond` | `#132B42` | `7,34:1` (texte `#4DC4FF`, AAA) | Fond d’onglet courant, rubrique active, médaillon d’icône |

### États sémantiques

Chaque état est toujours accompagné d’un texte ou d’une icône (jamais la couleur seule).

| État | Couleur texte/icône | Fond teinté | Bordure | Contraste | Usage |
|---|---|---|---|---|---|
| Succès / Actif | `--vert` `#6EE787` | `#11291D` | `#23573A` | `11,42:1` (AAA) | Bot On, robot connecté, tâche active, amortissement court |
| Alerte / Pause | `--ambre` `#F7B733` | `#2C2210` | `#6B501C` | `10,00:1` (AAA) | Bot Off, risques, modifications non enregistrées, en route |
| Erreur / Danger | `--rouge` `#F87171` | `#2E1418` | `#7A2D35` | `6,45:1` (AA) | Connexion impossible, champ invalide, logs `ERRO`/`CRIT` |
| Spécial / Technique | `--violet` `#B892FF` | `#1B1630` | `#4C3B82` | `7,30:1` (AAA) | Logs `DEBU`, badges Formes de vie |

### Ressources OGame (5 jetons dédiés)

| Ressource | Jeton CSS | Valeur | Contraste sur `#111822` |
|---|---|---|---|
| Métal | `--res-metal` | `#A8B7C7` | `8,72:1` (AAA) |
| Cristal | `--res-cristal` | `#5AC8FA` | `9,41:1` (AAA) |
| Deutérium | `--res-deuterium` | `#52D999` | `9,97:1` (AAA) |
| Énergie | `--res-energie` | `#F7C948` | `11,38:1` (AAA) |
| Antimatière | `--res-antimatiere` | `#C09BFF` | `7,96:1` (AAA) |

---

## 3. Typographie — T2 « HUD Tactique »

Les trois polices libres (licence SIL OFL) sont **embarquées localement au format WOFF2** dans `pkg/habillage/polices/` et servies par Bogam sous `/habillage/polices/` (fonctionnement 100 % hors ligne, support complet des accents français `latin` + `latin-ext`).

| Rôle | Police | Graisses | Jeton CSS | Réglages mode sombre |
|---|---|---|---|---|
| Titres, marque, badges HUD | **Chakra Petch** | `600`, `700` | `--police-titre` | Interligne `1,18–1,28`, espacement `+0,02em` (`+0,07em` en majuscules courtes) |
| Interface, formulaires, aides | **IBM Plex Sans** | `400`, `500`, `600` | `--police` | Interligne `1,55` (corps), `1,25` (boutons/onglets) |
| Chiffres, tableaux, Journal | **JetBrains Mono** | `400`, `500`, `600` | `--mono` | Interligne `1,55`, `font-variant-numeric: tabular-nums` |

### Échelle modulaire fixe (ratio `1,200`, base `1 rem = 16 px`)

Le palier −2 (`11,1 px`) est interdit dans l’interface. Sur mobile (`< 640 px`), `H1` descend au palier `+2` et `H2` au palier `+1`.

| Palier | Jeton CSS | Taille (`rem` / `px`) | Police & graisse | Usage |
|---|---|---|---|---|
| `+3` | `--t-h1` | `1.728 rem` (`27,6 px`) | Chakra Petch 700 | Titre principal de page (`H1` bureau) |
| `+2` | `--t-h2` | `1.440 rem` (`23,0 px`) | Chakra Petch 700 | Titre de panneau majeur (`H2`), `H1` mobile |
| `+1` | `--t-h3` | `1.200 rem` (`19,2 px`) | Chakra Petch 600 | Titre de groupe (`H3`), marque `Bogam`, `H2` mobile |
| `0` | `--t-corps` | `1.000 rem` (`16,0 px`) | IBM Plex Sans 400/600 | Texte courant, formulaires, boutons, navigation, aides |
| `−1` | `--t-meta` | `0.833 rem` (`13,3 px`) | JetBrains Mono / IBM Plex Sans | Journal, badges, en-têtes compacts, métadonnées courtes |

### Longueurs de ligne par section

| Section | Mesure maximale | Règle CSS | Pages concernées |
|---|---|---|---|
| Titres `H1` / `H2` | `35–45 ch` | `max-width: 45ch; text-wrap: balance` | Toutes |
| Intros, descriptions, aides | `60–68 ch` (cible `65 ch`), exception pleine largeur sur l’intro de `Construire` | `max-width: 65ch; text-wrap: pretty` (`max-width: none` sur `/construire`) | `Construire`, `Réglage`, `Compte`, `Journal`, `Jeu` |
| Encarts de risque / alerte | `55–65 ch` | `max-width: 65ch` | `Réglage`, `Construire` |
| Formulaires | `560 px` centré / `32–52 ch` par col. | Gabarit étroit ou grille 2 col. | `Compte`, `Réglage` |
| Tableaux & Journal | `110–140 ch` (max `1280 px`) | Défilement horizontal interne au tableau | `Construire`, `Journal` |
| Vues plein cadre | `100 %` (max `1440 px`) | Hauteur maximale utile | `Écran`, `Jeu` |

---

## 4. Espacement et grille

### Échelle d’espacement (base `4 px`, 8 paliers stricts)

| Jeton CSS | Valeur | Rôle |
|---|---|---|
| `--sp-1` | `4 px` (`0.25 rem`) | Micro-écart : libellé ↔ aide, intérieur de badge |
| `--sp-2` | `8 px` (`0.50 rem`) | Écart minimum entre cibles cliquables, icône + texte |
| `--sp-3` | `12 px` (`0.75 rem`) | Intérieur de champ/cellule, groupe serré |
| `--sp-4` | `16 px` (`1.00 rem`) | Marges externes mobile, écart entre cartes empilées |
| `--sp-5` | `20 px` (`1.25 rem`) | Marge interne des cartes sur bureau, marges externes tablette |
| `--sp-6` | `24 px` (`1.50 rem`) | Gouttière bureau, marges externes bureau |
| `--sp-8` | `32 px` (`2.00 rem`) | Séparation entre grandes sections de page |
| `--sp-12` | `48 px` (`3.00 rem`) | Respiration basse de page |

**Rythme** : éléments liés (`8–12 px`) < blocs (`16–24 px`) < grandes sections (`32 px`).

### Seuils réactifs unifiés et 4 gabarits

- **Mobile (`< 640 px`)** : 4 colonnes, marges `16 px`, gouttière `16 px`, 1 colonne, actions principales pleine largeur.
- **Tablette (`640–1023 px`)** : 8 colonnes, marges `20 px`, gouttière `16 px`, sommaire de `Réglage` replié en sélecteur haut de page.
- **Bureau (`≥ 1024 px`)** : 12 colonnes, marges `24 px`, gouttière `24 px`, sommaire latéral fixe `280 px` dans `Réglage`.
- **4 gabarits** :
  1. **Étroit (`560 px`)** : `Compte`
  2. **Pilotage 2 colonnes (`280 px + 1fr`, max `1280 px`)** : `Réglage`
  3. **Données (max `1280 px`)** : `Construire`, `Journal`
  4. **Plein cadre (max `1440 px`)** : `Écran`, `Jeu`
- **Confort tactile** : cibles cliquables `≥ 44 px` de haut, espacement minimal `8 px`, barre du haut `64 px` (`sticky`), zéro défilement horizontal global.

---

## 5. Formes, bordures et profondeurs

### Rayons (4 valeurs fixes)

| Jeton CSS | Valeur | Usage |
|---|---|---|
| `--r-xs` | `4 px` | Badges techniques, cellules de planning horaire, cases |
| `--r-sm` / `--forme-haut` | `6 px` | Boutons, champs, onglets de navigation, boutons d’état |
| `--r-md` / `--rayon` | `8 px` | Panneaux, cartes, tableaux, terminal Journal, cadres Jeu/Écran |
| `--r-pill` | `999 px` | Réservé uniquement aux interrupteurs (`switch`) et voyants ronds (`50%`) |

### Profondeurs (5 plans)

La hiérarchie visuelle repose sur la luminosité des surfaces et les bordures fines de `1 px`, jamais sur des ombres lourdes ni des halos néon généralisés :

- **Plan −1 (Creusé)** : `#060A0F` + `box-shadow: inset 0 1px 3px rgba(0, 0, 0, .55)`
- **Plan 0 (Fond)** : `#080C12` + halo supérieur cyan très doux (`radial-gradient`)
- **Plan +1 (Panneau)** : `#111822` + bord `1 px #28384D` + filet haut interne `rgba(255, 255, 255, .05)`
- **Plan +2 (Surélevé)** : `#192331` + bord `1 px #4E6B8A`
- **Plan +3 (Flottant)** : `rgba(14, 21, 32, .92)` + `backdrop-filter: blur(8px)` + `0 8px 24px rgba(0, 0, 0, .48)`
- **Alertes** : pleine bordure teintée + fond teinté + icône SVG en tête (pas de bande verticale unilatérale sur coin arrondi).
- **Éclat lumineux** : limité aux voyants d’état circulaires (`● Bot On / Off / Erreur`).

---

## 6. Iconographie standardisée

Collection officielle de **32 icônes SVG** produite pour Bogam (sources dans `design/grazi-242/icones/`, embarquées dans `pkg/habillage/icones/`).

- **Géométrie** : `viewBox="0 0 24 24"`, zone utile `20×20` (marge `2 px`), trait uniforme `stroke-width="1.75"`, `fill="none"`, `stroke-linecap="square"`, `stroke-linejoin="miter"`, angles chanfreinés assortis à `Chakra Petch`. **Zéro emoji** dans l’interface.
- **Taille par défaut validée** : **`24 × 24 px`** (navigation principale, menu latéral et en-têtes de `Réglage`, icônes de section ; `16 × 16 px` autorisé uniquement pour les micro-indicateurs intégrés à un libellé de champ ou une alerte compacte).
- **Teinte par défaut validée** : **atténuée (`#9FB4CC`, `--doux`)** au repos via `stroke="currentColor"`, passant à `#EDF3FA` (`--texte`) au survol et `#4DC4FF` (`--clair`) à l’état actif.
- **Exceptions couleur** :
  - `bogam-logo.svg` représente Escadre, un vaisseau acier à trois réacteurs cyan (marque `30×30` et favicon). Le fichier `bogam.png` à la racine en est l’export transparent `512×512` pour Docker et le README.
  - Les 5 icônes de ressources (`res-*.svg`) s’affichent avec leur jeton ressource (`--res-metal`, `--res-cristal`, `--res-deuterium`, `--res-energie`, `--res-antimatiere`).
  - Les 3 icônes d’état (`ui-ok`, `ui-alerte`, `ui-erreur`) prennent `--vert`, `--ambre`, `--rouge`.
- **Accessibilité** : `aria-hidden="true"` lorsque l’icône accompagne un texte visible ; `aria-label` explicite en français si un bouton ne contient qu’une icône.

---

## 7. Transitions et surfaces navigateur

- **Transitions** : `150–200 ms ease-out` sur les changements d’état uniquement (`background-color`, `border-color`, `color`, `transform`), entièrement désactivées sous `prefers-reduced-motion: reduce`.
- **Surfaces navigateur** : `color-scheme: dark`, `::selection` en `#1868A6` / `#FFFFFF`, `caret-color: #4DC4FF`, barres de défilement sombres assorties (`#28384D` sur `#080C12`), `outline: 2px solid #4DC4FF` visible au clavier.
