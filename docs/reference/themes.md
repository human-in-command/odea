# Create an Odea theme

*Version française : [themes.fr.md](themes.fr.md).*

Every colour of the Odea interface lives in CSS variables declared in `web/odea.css` (base tokens) and `web/css/palette-tokens-dark.css`, `web/css/palette-tokens-light.css`, `web/css/network-tokens-dark.css`, `web/css/network-tokens-light.css` (full generated list in [design-tokens.md](design-tokens.md)); no hardcoded colour is allowed outside the token blocks. The attributes `data-theme` (`sombre` = dark, or `clair` = light), `data-palette` (palette: `editorial` (the default), `sideral`, `emeraude`, `forge`, `obsidienne`, `nocturne`), `data-style3d` (style of the 3D Network view: `g` Sidereal, `i` Hologram, `j` Prism) and `data-sol` (floor marker: `aucun`, the default, or `radar`, `points`, `grille`) are set on `<html>` before first render by `web/js/theme-boot.ts`, then updated live by `web/js/shell/theme.ts` (`odea:theme` event).

Six palettes are built in, and each one exists in two versions, dark and light. The `⋯` menu offers both: the palette choice and the dark/light choice are independent (`odea.palette` and `odea.theme` in localStorage). The palettes are **Editorial** (the default), **Sidereal**, **Emerald**, **Forge**, **Obsidian** and **Nocturne**; their menu labels come from the `theme.pal_<id>` keys of `web/js/i18n/locales/en/shell-pure.ts` and `web/js/i18n/locales/fr/shell-pure.ts`. Your own palette needs only the CSS variables listed below, in both versions.

## Structure of the CSS blocks

- `:root` — base dark tokens and the **Sidereal** dark palette (`#05070f` / `#8f9bff`). Its 3D scene tokens (`--scene-*`) sit in a second `:root` block.
- `[data-theme="clair"]` — base light tokens and the **Sidereal** light palette. Sidereal has no palette block of its own: its light version is this base block (pearl background, white cards).
- `:root[data-theme="sombre"][data-palette="<id>"]` — the dark version of a palette (`editorial`, `emeraude`, `forge`, `obsidienne`, `nocturne`).
- `:root[data-theme="clair"][data-palette="<id>"]` — the light version of the same five palettes.

Each palette block with tokens has a companion block for its 3D scene (`--scene-*`, the second `:root[...]` block of each palette). The base `:root` and `[data-theme="clair"]` blocks live in `web/odea.css`, palette token blocks in `web/css/palette-tokens-dark.css` and `web/css/palette-tokens-light.css`, and 3D scene token blocks in `web/css/network-tokens-dark.css` and `web/css/network-tokens-light.css`. The `[data-theme="clair"] #view-reseau` and `:root[data-theme="sombre"|"clair"][data-palette="editorial"] #view-reseau` blocks in `web/css/network-tokens-light.css` hold the Network view overrides.

Component rules per palette live in the stylesheets under `web/css/`: `palette-variants.css` (emeraude, forge, obsidienne, nocturne, dark rules keyed on `:root[data-palette="<id>"]`) and `palette-editorial.css` (editorial, dark and light). Both are linked from `web/index.html`; some of their rules also key on `[data-theme="clair"]`.

The 3D scene reads its `--scene-*` tokens from these blocks. `web/js/network/network-palette.ts` only reads `data-theme` and `data-palette` from `<html>`; `web/js/network/network-palette-pure.ts` holds the fallback values, which `tests/front/network/network-palette.test.mjs` keeps consistent with the CSS.

## The essential variables of a dark palette

A `:root[data-theme="sombre"][data-palette="<id>"]` block inherits the `:root` tokens (`--live`, `--warn`, `--bad`, fonts, repository colours…) and needs only the variables below:

```css
:root[data-theme="sombre"][data-palette="my-theme"] {
  /* 1. Opaque surfaces and their RGB triplets (for rgba(var(--*-rgb), …)) */
  --bg: #05070f;
  --panel: #0a1024;
  --panel-2: #111a38;
  --bg-rgb: 5,7,15;
  --panel-rgb: 10,16,36;
  --panel-2-rgb: 17,26,56;

  /* 2. Lines, text and contrast on accent */
  --line: #222e58;
  --ligne-forte: #313c6c;
  --text: #eef1ff;
  --muted: #aab6de;
  --faint: #96a3d2;
  --tool: #c3ccff;
  --on-accent: #05070f;       /* text on an --accent / --grad-* / --warn button */

  /* 3. Accents and gradients */
  --accent: #8f9bff;
  --accent-rgb: 143,155,255;
  --accent-fond: #2a2f5e;      /* Mermaid: activations, active tasks */
  --accent-2: #3fd9ff;
  --accent-2-rgb: 63,217,255;
  --grad-1: #8f8dff;
  --grad-2: #5c9dff;
  --grad-3: #3fd9ff;
  --title-2: #b1b8ff;
  --title-3: #8fe6ff;

  /* 4. Halo veils (always laid on an opaque surface, never backdrop-filter) */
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

Recommended additions:
- **Scrollbars and 3D scene**: `--barre`, `--bar-hover`, `--neighbor-rgb`, and a second `:root[data-theme="sombre"][data-palette="my-theme"]` block for `--scene-fond`, `--scene-aurore-1..3`, `--scene-chaleur-0..4`, `--scene-fil-*`, `--scene-humain-*`, `--scene-electron-*`, `--scene-gris`, `--scene-session-eteinte`, `--scene-hors`, `--scene-voisin`, `--scene-equipe`.
- **Optional HUD styling** (`web/css/halo.css`): every colour must go through `var(--...)` or `rgba(var(--*-rgb), …)`. Avoid `backdrop-filter` (text legibility) and `clip-path` on cards (it clips shadows, halos and dropdown menus).

## The light version of a palette

Every palette is dark and light by construction: `DUAL_PALETTES` in `web/js/shell/theme-pure.ts` is a copy of `PALETTES`, so a palette registered once gets both versions and nothing else is needed for the menu to offer the light one.

Write the light block next to the dark one. The test requires these thirteen tokens in it (`theme.test.mjs`, "all light palettes override…"); the values below are only an illustration, and the contrast test decides whether they are acceptable:

```css
:root[data-theme="clair"][data-palette="my-theme"] {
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

- **Required**: the thirteen tokens above, in the light block. The dark block has the same required list.
- **Inherited**: every other token comes from the light base `[data-theme="clair"]`, which the test models as sitting on top of `:root` (`CLAIR` = `:root` + `[data-theme="clair"]`). Set `--bg-rgb`, `--panel-rgb` and the other `*-rgb` triplets yourself if you change their colours, since `rgba(var(--*-rgb), …)` does not follow a hex value.
- **Scene**: put the light `--scene-*` tokens in a second `:root[data-theme="clair"][data-palette="my-theme"]` block, as the dark palettes do.
- **Palette rules** (optional): a `web/css/palette-<id>.css` file, linked from `web/index.html`, or rules in `web/css/palette-variants.css`; any new stylesheet is picked up by the theme tests.

Where it is registered: the light version needs no list of its own. It is the palette's `PALETTES` entry (step 1 below) plus the test entries below.

## Wire the palette into the `⋯` menu

1. **`web/js/shell/theme-pure.ts`**: add the identifier to `PALETTES`, and a getter for its label to `PALETTE_LABELS` (`get <id>() { return tp('theme.pal_<id>'); }`).
2. **`web/js/i18n/locales/en/shell-pure.ts` & `web/js/i18n/locales/fr/shell-pure.ts`**: add `theme.pal_<id>` to each locale catalog.
3. **`web/js/theme-boot.ts`**: add the identifier to the guard on `localStorage.getItem('odea.palette')` (avoids any flash on load).
4. **`web/odea.css` & `web/css/halo.css`**: add the `--pal-<id>` token in `:root` of `web/odea.css` and the rule `.pal-chip.pal-<id> { background: var(--pal-<id>); }` in `web/css/halo.css` (the swatch of the menu, `pal-chip pal-<id>`).
5. **`tests/front/shell/theme.test.mjs`**: add the dark and the light palette to `TOUTES_PALETTES` (with a `<ID>_CLAIR` constant, as for the existing palettes) to lock their WCAG AA contrast in both versions.

## Validate your theme

```bash
# WCAG contrast >= 4.5:1 on all text, composite backgrounds (aurora, bubble,
# bar), gradient buttons, headings, Mermaid, no hardcoded colour, in both
# the dark and the light version of every palette:
node tests/front/shell/theme.test.mjs

# Detailed table of contrast ratios per palette:
node tests/front/shell/theme.test.mjs --rapport

# Consistency of the --scene-* tokens with the Network view fallback:
node tests/front/network/network-palette.test.mjs
```

### The series of the charts

Every palette, dark and light, also sets `--chart-1` … `--chart-6` and `--chart-other` (what adds up as "others"), in hues close to its own accents. `theme.test.mjs` holds them to 3:1 on `--bg` and `--panel`, to being told apart two by two, by color-blind readers included, and to leaving gold to the human.
