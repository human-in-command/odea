# Créer un thème Odea

*English version: [themes.md](themes.md).*

Toute couleur de l'interface Odea vit dans des variables CSS déclarées dans `web/odea.css` (jetons de base) et `web/css/palette-tokens-dark.css`, `web/css/palette-tokens-light.css`, `web/css/network-tokens-dark.css`, `web/css/network-tokens-light.css` (liste complète générée dans [design-tokens.md](design-tokens.md)) — aucune couleur en dur n'est autorisée hors des blocs de jetons. Les attributs `data-theme` (`sombre` ou `clair`), `data-palette` (palette : `editorial` (le défaut), `sideral`, `emeraude`, `forge`, `obsidienne`, `nocturne`), `data-style3d` (style de la vue Réseau 3D : `g` Sidéral, `i` Hologramme, `j` Prisme) et `data-sol` (repère au sol : `aucun`, le défaut, ou `radar`, `points`, `grille`) sont posés sur `<html>` avant le premier rendu par `web/js/theme-boot.ts`, puis mis à jour en direct par `web/js/shell/theme.ts` (événement `odea:theme`).

Six palettes sont incluses, et chacune existe en deux versions, sombre et claire. Le menu `⋯` les propose toutes deux : le choix de palette et le choix sombre/clair sont indépendants (`odea.palette` et `odea.theme` dans le localStorage). Les palettes sont **Éditorial** (le défaut), **Sidéral**, **Émeraude**, **Forge**, **Obsidienne** et **Nocturne** ; leurs libellés du menu viennent des clés `theme.pal_<id>` de `web/js/i18n/locales/fr/shell-pure.ts` et `web/js/i18n/locales/en/shell-pure.ts`. Votre propre palette n'a besoin que des variables CSS listées ci-dessous, dans les deux versions.

## Architecture des blocs CSS

- `:root` — jetons sombres de base et palette **Sidéral** sombre (`#05070f` / `#8f9bff`). Ses jetons de scène 3D (`--scene-*`) sont dans un second bloc `:root`.
- `[data-theme="clair"]` — jetons clairs de base et palette **Sidéral** claire. Sidéral n'a pas de bloc de palette propre : sa version claire est ce bloc de base (fond perle, cartes blanches).
- `:root[data-theme="sombre"][data-palette="<id>"]` — la version sombre d'une palette (`editorial`, `emeraude`, `forge`, `obsidienne`, `nocturne`).
- `:root[data-theme="clair"][data-palette="<id>"]` — la version claire des cinq mêmes palettes.

Chaque bloc de palette qui porte des jetons a un bloc compagnon pour sa scène 3D (`--scene-*`, le second bloc `:root[...]` de chaque palette). Les blocs de base `:root` et `[data-theme="clair"]` vivent dans `web/odea.css`, les jetons de palettes dans `web/css/palette-tokens-dark.css` et `web/css/palette-tokens-light.css`, et les jetons de scène 3D dans `web/css/network-tokens-dark.css` et `web/css/network-tokens-light.css`. Les blocs `[data-theme="clair"] #view-reseau` et `:root[data-theme="sombre"|"clair"][data-palette="editorial"] #view-reseau` dans `web/css/network-tokens-light.css` portent les surcharges de la vue Réseau.

Les règles de composants par palette vivent dans les feuilles de `web/css/` : `palette-variants.css` (émeraude, forge, obsidienne, nocturne, règles sombres sur `:root[data-palette="<id>"]`) et `palette-editorial.css` (éditorial, sombre et clair). Les deux sont liées depuis `web/index.html` ; certaines de leurs règles visent aussi `[data-theme="clair"]`.

La scène 3D lit ses jetons `--scene-*` dans ces blocs. `web/js/network/network-palette.ts` ne lit que `data-theme` et `data-palette` sur `<html>` ; `web/js/network/network-palette-pure.ts` porte les valeurs de repli, que `tests/front/network/network-palette.test.mjs` garde cohérentes avec le CSS.

## Les variables essentielles d'une palette sombre

Un bloc `:root[data-theme="sombre"][data-palette="<id>"]` hérite des jetons de `:root` (`--live`, `--warn`, `--bad`, polices, palet des dépôts…) et n'a besoin que des variables ci-dessous :

```css
:root[data-theme="sombre"][data-palette="mon-theme"] {
  /* 1. Surfaces opaques et leurs triplets RGB (pour rgba(var(--*-rgb), …)) */
  --bg: #05070f;
  --panel: #0a1024;
  --panel-2: #111a38;
  --bg-rgb: 5,7,15;
  --panel-rgb: 10,16,36;
  --panel-2-rgb: 17,26,56;

  /* 2. Traits, textes et contraste sur accent */
  --line: #222e58;
  --ligne-forte: #313c6c;
  --text: #eef1ff;
  --muted: #aab6de;
  --faint: #96a3d2;
  --tool: #c3ccff;
  --on-accent: #05070f;       /* texte sur bouton --accent / --grad-* / --warn */

  /* 3. Accents et dégradés */
  --accent: #8f9bff;
  --accent-rgb: 143,155,255;
  --accent-fond: #2a2f5e;      /* Mermaid : activations, tâches actives */
  --accent-2: #3fd9ff;
  --accent-2-rgb: 63,217,255;
  --grad-1: #8f8dff;
  --grad-2: #5c9dff;
  --grad-3: #3fd9ff;
  --title-2: #b1b8ff;
  --title-3: #8fe6ff;

  /* 4. Voiles Halo (toujours posés sur une surface opaque, jamais backdrop-filter) */
  --aurore-1: rgba(96,110,255,.20);
  --aurore-2: rgba(40,190,255,.13);
  --aurore-3: rgba(60,70,220,.10);
  --bubble-1: rgba(143,155,255,.14);
  --bubble-2: rgba(63,217,255,.05);
  --glass-reflection: rgba(170,200,255,.055);
  --veil-nav: rgba(150,180,255,.045);
  --edging: rgba(150,175,255,.11);
}
```

Compléments recommandés :
- **Ascenseurs & scène 3D** : `--barre`, `--bar-hover`, `--neighbor-rgb`, et un second bloc `:root[data-theme="sombre"][data-palette="mon-theme"]` pour `--scene-fond`, `--scene-aurore-1..3`, `--scene-chaleur-0..4`, `--scene-fil-*`, `--scene-humain-*`, `--scene-electron-*`, `--scene-gris`, `--scene-session-eteinte`, `--scene-hors`, `--scene-voisin`, `--scene-equipe`.
- **Habillage HUD optionnel** (`web/css/halo.css`) : toutes les couleurs doivent passer par `var(--...)` ou `rgba(var(--*-rgb), …)`. Éviter `backdrop-filter` (lisibilité du texte) et `clip-path` sur les cartes (rogne les ombres, halos et menus déroulants).

## La version claire d'une palette

Chaque palette est sombre et claire par construction : `DUAL_PALETTES` dans `web/js/shell/theme-pure.ts` est une copie de `PALETTES`. Une palette enregistrée une fois reçoit donc ses deux versions, et le menu propose la version claire sans autre liste à tenir.

Écrivez le bloc clair à côté du bloc sombre. Le test exige ces treize jetons dans ce bloc (`theme.test.mjs`, « all light palettes override… ») ; les valeurs ci-dessous ne sont qu'une illustration, et le test de contraste tranche sur leur acceptabilité :

```css
:root[data-theme="clair"][data-palette="mon-theme"] {
  --bg: #f4f5fb;
  --panel: #ffffff;
  --panel-2: #eef0f8;
  --line: #d6dbec;
  --text: #15183a;
  --muted: #4a5278;
  --faint: #5d6692;
  --accent: #4b52d6;
  --accent-rgb: 75,82,214;
  --accent-2: #0b70a0;
  --accent-2-rgb: 11,112,160;
  --on-accent: #ffffff;
  --scene-fond: #f4f5fb;
}
```

- **Obligatoires** : les treize jetons ci-dessus, dans le bloc clair. Le bloc sombre a la même liste obligatoire.
- **Hérités** : tous les autres jetons viennent du thème clair de base `[data-theme="clair"]`, que le test modélise comme posé sur `:root` (`CLAIR` = `:root` + `[data-theme="clair"]`). Si vous changez leurs couleurs, réécrivez vous-même les triplets `*-rgb` (`--bg-rgb`, `--panel-rgb`…) : `rgba(var(--*-rgb), …)` ne suit pas une valeur hexadécimale.
- **Scène** : placez les jetons `--scene-*` clairs dans un second bloc `:root[data-theme="clair"][data-palette="mon-theme"]`, comme le font les palettes sombres.
- **Règles de palette** (facultatif) : un fichier `web/css/palette-<id>.css`, lié depuis `web/index.html`, ou des règles dans `web/css/palette-variants.css` ; toute nouvelle feuille de style est reprise par les tests de thème.

Où l'enregistrer : la version claire n'a pas de liste à elle. Elle découle de l'entrée de la palette dans `PALETTES` (étape 1 ci-dessous) et des entrées de test ci-dessous.

## Brancher la palette dans le menu `⋯`

1. **`web/js/shell/theme-pure.ts`** : ajouter l'identifiant dans `PALETTES`, et un accesseur de libellé dans `PALETTE_LABELS` (`get <id>() { return tp('theme.pal_<id>'); }`).
2. **`web/js/i18n/locales/fr/shell-pure.ts` et `web/js/i18n/locales/en/shell-pure.ts`** : ajouter `theme.pal_<id>` dans chaque catalogue de langue.
3. **`web/js/theme-boot.ts`** : ajouter l'identifiant à la garde de `localStorage.getItem('odea.palette')` (évite tout flash au chargement).
4. **`web/odea.css` et `web/css/halo.css`** : ajouter le jeton `--pal-<id>` dans `:root` de `web/odea.css` et la règle `.pal-chip.pal-<id> { background: var(--pal-<id>); }` dans `web/css/halo.css` (la pastille du menu, `pal-chip pal-<id>`).
5. **`tests/front/shell/theme.test.mjs`** : ajouter la palette sombre et la palette claire à `TOUTES_PALETTES` (avec une constante `<ID>_CLAIR`, comme pour les palettes existantes) pour verrouiller leur contraste WCAG AA dans les deux versions.

## Valider son thème

```bash
# Contraste WCAG >= 4,5:1 sur tous les textes, fonds composés (aurore, bulle,
# barre), boutons dégradés, titres, Mermaid, absence de couleurs en dur, pour
# la version sombre et la version claire de chaque palette :
node tests/front/shell/theme.test.mjs

# Tableau détaillé des ratios de contraste pour chaque palette :
node tests/front/shell/theme.test.mjs --rapport

# Cohérence des jetons --scene-* avec le repli de la vue Réseau :
node tests/front/network/network-palette.test.mjs
```

### Les séries des graphiques

Chaque palette, sombre comme claire, définit aussi `--chart-1` … `--chart-6` et `--chart-other` (ce qui se cumule en « autres »), dans des teintes proches de ses accents. `theme.test.mjs` exige 3:1 sur `--bg` et `--panel`, des couleurs distinctes deux à deux, y compris pour un daltonien, et l'or laissé à l'humain.
