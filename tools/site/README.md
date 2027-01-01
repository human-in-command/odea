# Showcase Site Sources (`tools/site/`)

Sources and static generator for the twelve-language Odea showcase hosted under `site/`.

## Regenerating `site/`

Never edit the twelve generated `site/**/index.html` files or `site/sitemap.xml` by hand. Edit `tools/site/template.html`, `tools/site/media.json`, or `tools/site/texts/<lang>.json`, then regenerate from the repository root:

```sh
python3 tools/site/build.py
python3 -m unittest discover -s tools/site -p 'test_*.py'
```

- **Local preview**: pass `--out-dir <dir> --media-root <relative-or-url>` to `tools/site/build.py` to test against a local media folder without touching `site/`.
- **Sharing images**: `tools/site/share.py --films <dir>` draws the twelve `site/assets/share-<lang>.jpg` images from the original dark 1080p renders (`film-<lang>-sombre-1080p.mp4`). The images are committed; neither `build.py` nor the unit tests redraw them.
- **Versioned videos**: `.mp4` files are rejected by `tools/leak_gate.py` in this repository. All hero films and UI loops live in the portal repository (`human-in-command.github.io`) under `site/media/odea/<version>/` (served at `https://human-in-command.github.io/media/odea/<version>/`, split into `film/` and `loops/`), configured through `root` in `tools/site/media.json`. This repository keeps only static still posters under `site/assets/film/` and screenshots under `site/assets/img/`. Screenshots added after 1.2.0 also live in the portal, under `site/media/odea/<version>/shots/`: their `<img>` carries `data-portal`.
- **Adding a film language**: add a language code to `films` in `tools/site/media.json` only once all of its dark and light videos and posters are ready; languages not listed show the full English film. Never overwrite an already published video under the same filename.

## Editorial and Compliance Rules

These rules apply to the root `README.md`, the public guides under `docs/`, and the showcase copy under `tools/site/`.

- **Audience**: never frame Odea as a developer-only tool. Show full cross-functional teams (editorial, ops, design, marketing, engineering) with enough concrete detail for a developer to grasp the architectural and operational implications immediately.
- **Orchestrator framing**: state the orchestrator sentence once per page ("Odea is an orchestrator, not an AI agent: it sits above yours and gets them working together."), alongside noting that agents consume their own tokens. Do not repeat "not an AI".
- **Tone and naming**: zero exclamation marks in public copy. Never use the project's former name.
- **Synthetic data only**: screenshots, videos, guides, and copy must use synthetic demo data only — no personal data, real names, or machine names.
- **Explicit operational boundaries**:
  - State that `credit_switch` and `auto_successor` are disabled by default.
  - State that ZDR isolation is owner-declared.
  - State that running a single Claude account per install is a compliance choice.
  - State that macOS has been tried on test machines only, not yet in daily use.
  - Describe CLI harness execution as: "runs the official unmodified CLI binaries installed on your machine with your own login". Never claim provider endorsement or write "Anthropic-compliant".
- **Agent guides scope**: do not modify `AGENT_GUIDES/` beyond the existing `tools/site/` entry in `AGENT_GUIDES/code-map.md`.
