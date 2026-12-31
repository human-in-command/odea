#!/usr/bin/env python3
"""Zero-dependency static site generator for the 12-language Odea homepage.

Usage, from the repository root:
  python3 tools/site/build.py                                      # the twelve languages
  python3 tools/site/build.py --out-dir /tmp/site --media-root media/   # local preview, videos in /tmp/site/media/

Videos are served by the portal, one folder per version (`root` in media.json); their stills live in site/assets/.
A language joins `films` in media.json only once its six files exist, dark and light. The others show the English film.
"""
from __future__ import annotations

import argparse
import html
import json
import pathlib
import re
import sys
from typing import TypedDict

SITE_ORIGIN = "https://human-in-command.github.io/odea/"

LANGUAGES = [
    {"code": "en",      "dir": "",        "native": "English",            "short": "EN",  "og": "en_US", "fonts": "latin",  "currency": "USD", "shots": "en"},
    {"code": "fr",      "dir": "fr",      "native": "Français",           "short": "FR",  "og": "fr_FR", "fonts": "latin",  "currency": "EUR", "shots": "fr"},
    {"code": "zh-Hans", "dir": "zh-Hans", "native": "简体中文",            "short": "简中", "og": "zh_CN", "fonts": "cjk",    "currency": "CNY", "shots": "en"},
    {"code": "zh-Hant", "dir": "zh-Hant", "native": "繁體中文",            "short": "繁中", "og": "zh_TW", "fonts": "cjk",    "currency": "TWD", "shots": "en"},
    {"code": "es",      "dir": "es",      "native": "Español",            "short": "ES",  "og": "es_ES", "fonts": "latin",  "currency": "EUR", "shots": "en"},
    {"code": "pt-BR",   "dir": "pt-BR",   "native": "Português (Brasil)", "short": "PT",  "og": "pt_BR", "fonts": "latin",  "currency": "BRL", "shots": "en"},
    {"code": "de",      "dir": "de",      "native": "Deutsch",            "short": "DE",  "og": "de_DE", "fonts": "latin",  "currency": "EUR", "shots": "en"},
    {"code": "ja",      "dir": "ja",      "native": "日本語",              "short": "JA",  "og": "ja_JP", "fonts": "cjk",    "currency": "JPY", "shots": "en"},
    {"code": "ko",      "dir": "ko",      "native": "한국어",              "short": "KO",  "og": "ko_KR", "fonts": "cjk",    "currency": "KRW", "shots": "en"},
    {"code": "ru",      "dir": "ru",      "native": "Русский",            "short": "RU",  "og": "ru_RU", "fonts": "latcyr", "currency": "RUB", "shots": "en"},
    {"code": "uk",      "dir": "uk",      "native": "Українська",         "short": "UK",  "og": "uk_UA", "fonts": "latcyr", "currency": "UAH", "shots": "en"},
    {"code": "tr",      "dir": "tr",      "native": "Türkçe",             "short": "TR",  "og": "tr_TR", "fonts": "latcyr", "currency": "TRY", "shots": "en"},
]

LANG_BY_CODE = {item["code"]: item for item in LANGUAGES}
PLACEHOLDER_RE = re.compile(r"\{[a-zA-Z0-9_]+\}")
FRENCH_SPACE = re.compile(r"(?<=«) | (?=[?;:!»%])")
TOKEN_RE = re.compile(r"\{\{[A-Z0-9_]+\}\}")

THANKS_ORDER = [
    ("postgresql", "PostgreSQL",     "https://www.postgresql.org/"),
    ("go",         "Go",             "https://go.dev/"),
    ("minio",      "MinIO",          "https://github.com/minio/minio"),
    ("threejs",    "Three.js",       "https://threejs.org/"),
    ("forceGraph", "3D Force Graph", "https://github.com/vasturiano/3d-force-graph"),
    ("pdfjs",      "PDF.js",         "https://mozilla.github.io/pdf.js/"),
    ("mermaid",    "Mermaid",        "https://mermaid.js.org/"),
    ("katex",      "KaTeX",          "https://katex.org/"),
    ("fraunces",   "Fraunces",       "https://github.com/undercasetype/Fraunces"),
    ("opencode",   "OpenCode",       "https://opencode.ai/"),
]


class BuildError(Exception):
    pass


class MediaConfig(TypedDict):
    av1HdType: str
    root: str
    films: list[str]


def load_media_config(path: pathlib.Path) -> MediaConfig:
    config: MediaConfig = json.loads(path.read_text(encoding="utf-8"))
    unknown = [code for code in config["films"] if code not in LANG_BY_CODE]
    if unknown or "en" not in config["films"] or not config["root"].endswith("/"):
        raise BuildError(f"{path}: `films` needs `en` and known languages only, `root` ends with a slash")
    return config


def flatten(node: object, prefix: str = "") -> dict[str, str]:
    if not isinstance(node, dict):
        raise BuildError(f"Expected JSON object at '{prefix or '<root>'}'")
    out: dict[str, str] = {}
    for k, v in node.items():
        path = f"{prefix}.{k}" if prefix else k
        if isinstance(v, dict):
            out.update(flatten(v, path))
        elif isinstance(v, str):
            out[path] = v
        else:
            raise BuildError(f"Key '{path}' must be a string, got {type(v).__name__}")
    return out


def with_french_spaces(code: str, texts: dict[str, str]) -> dict[str, str]:
    return {key: FRENCH_SPACE.sub("\u00a0", text) for key, text in texts.items()} if code == "fr" else texts


def load_and_validate(texts_dir: pathlib.Path, code: str, schema: dict[str, str]) -> dict[str, str]:
    path = texts_dir / f"{code}.json"
    if not path.is_file():
        raise BuildError(f"Missing translation file: {path}")
    try:
        raw = json.loads(path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        raise BuildError(f"Invalid JSON in {path}: {exc}") from exc
    flat = with_french_spaces(code, flatten(raw))

    missing = sorted(set(schema) - set(flat))
    if missing:
        raise BuildError(f"{path.name}: missing {len(missing)} key(s): {', '.join(missing[:10])}")
    extra = sorted(set(flat) - set(schema))
    if extra:
        raise BuildError(f"{path.name}: unknown {len(extra)} key(s): {', '.join(extra[:10])}")

    for k, val in flat.items():
        if not val.strip():
            raise BuildError(f"{path.name}: empty value for '{k}'")
        if "!" in val:
            raise BuildError(f"{path.name}: forbidden exclamation mark in '{k}': {val!r}")
        want_ph = sorted(PLACEHOLDER_RE.findall(schema[k]))
        got_ph = sorted(PLACEHOLDER_RE.findall(val))
        if want_ph != got_ph:
            raise BuildError(
                f"{path.name}: placeholder mismatch in '{k}' (expected {want_ph}, got {got_ph})"
            )
    return flat


TITLE_BREAK_BEFORE = {"zh-Hans": "成为", "zh-Hant": "成為"}


def title_html(code: str, title: str) -> str:
    word = TITLE_BREAK_BEFORE.get(code)
    if word is None:
        return re.sub(r"\w+-\w+", r'<span class="nb">\g<0></span>', esc(title))
    if title.count(word) != 1:
        raise BuildError(f"{code}: hero.h1 needs a break before '{word}', update TITLE_BREAK_BEFORE")
    return esc(title).replace(word, f"<wbr>{word}")


def esc(text: str) -> str:
    return html.escape(text, quote=True)


def expand_rich(text: str, replacements: dict[str, str]) -> str:
    escaped = esc(text)
    for token, replacement_html in replacements.items():
        if token not in escaped:
            raise BuildError(f"Missing required token {token} in {text!r}")
        escaped = escaped.replace(token, replacement_html, 1)
    return escaped


def lang_url(meta: dict[str, str]) -> str:
    return SITE_ORIGIN if not meta["dir"] else f"{SITE_ORIGIN}{meta['dir']}/"


def rel_href(from_meta: dict[str, str], to_meta: dict[str, str]) -> str:
    prefix = "" if not from_meta["dir"] else "../"
    if not to_meta["dir"]:
        return "./" if not from_meta["dir"] else "../"
    return f"{prefix}{to_meta['dir']}/"


def build_lang_script(meta: dict[str, str], active_langs: list[dict[str, str]]) -> str:
    codes_js = json.dumps([item["code"] for item in active_langs], ensure_ascii=False)
    dirs_js = json.dumps({item["code"]: (f"{item['dir']}/" if item["dir"] else "") for item in active_langs}, ensure_ascii=False)
    base = "" if not meta["dir"] else "../"
    current = meta["code"]
    if not meta["dir"]:
        return (
            "<script>\n"
            "document.documentElement.classList.add('js');\n"
            "try {\n"
            f"  const LANGS = {codes_js}, DIRS = {dirs_js};\n"
            "  const norm = (s) => LANGS.find((c) => c.toLowerCase() === (s || '').toLowerCase()) || '';\n"
            "  const match = (list) => {\n"
            "    for (const raw of list) {\n"
            "      const t = (raw || '').toLowerCase().replace(/_/g, '-');\n"
            "      if (!t) continue;\n"
            "      if (t.startsWith('zh')) {\n"
            "        const h = /-(hant|tw|hk|mo)\\b/.test(t) ? 'zh-Hant' : 'zh-Hans';\n"
            "        if (DIRS[h] !== undefined) return h;\n"
            "      }\n"
            "      if (t === 'pt' || t.startsWith('pt-')) { if (DIRS['pt-BR'] !== undefined) return 'pt-BR'; }\n"
            "      const exact = norm(t); if (exact) return exact;\n"
            "      const base = norm(t.split('-')[0]); if (base) return base;\n"
            "    }\n"
            "    return 'en';\n"
            "  };\n"
            "  const p = new URLSearchParams(location.search), q = norm(p.get('lang'));\n"
            "  const go = (code) => {\n"
            "    p.delete('lang'); const r = p.toString();\n"
            "    const target = DIRS[code] + (r ? '?' + r : '') + location.hash;\n"
            "    if (code === 'en') { if (q) history.replaceState(history.state, '', './' + (r ? '?' + r : '') + location.hash); }\n"
            "    else location.replace(target);\n"
            "  };\n"
            "  if (q) {\n"
            "    localStorage.setItem('odea.site.lang', q);\n"
            "    localStorage.setItem('odea.site.lang.seen', '1');\n"
            "    go(q);\n"
            "  } else {\n"
            "    const saved = norm(localStorage.getItem('odea.site.lang'));\n"
            "    if (saved) {\n"
            "      if (saved !== 'en') go(saved);\n"
            "    } else if (!localStorage.getItem('odea.site.lang.seen')) {\n"
            "      localStorage.setItem('odea.site.lang.seen', '1');\n"
            "      const list = navigator.languages && navigator.languages.length ? navigator.languages : [navigator.language];\n"
            "      const detected = match(list);\n"
            "      if (detected !== 'en') go(detected);\n"
            "    }\n"
            "  }\n"
            "} catch (e) {}\n"
            "</script>"
        )
    return (
        "<script>\n"
        "document.documentElement.classList.add('js');\n"
        "try {\n"
        f"  const LANGS = {codes_js}, DIRS = {dirs_js}, CUR = {json.dumps(current)};\n"
        "  const p = new URLSearchParams(location.search);\n"
        "  const q = LANGS.find((c) => c.toLowerCase() === (p.get('lang') || '').toLowerCase()) || '';\n"
        "  if (q) {\n"
        "    localStorage.setItem('odea.site.lang', q);\n"
        "    localStorage.setItem('odea.site.lang.seen', '1');\n"
        "    p.delete('lang'); const r = p.toString();\n"
        f"    if (q === CUR) history.replaceState(history.state, '', './' + (r ? '?' + r : '') + location.hash);\n"
        f"    else location.replace('{base}' + DIRS[q] + (r ? '?' + r : '') + location.hash);\n"
        "  }\n"
        "} catch (e) {}\n"
        "</script>"
    )


VIDEO_FILES = {"av1-hd": "1080p.av1.mp4", "mp4-sd": "720p.mp4"}
POSTER_FILE = "poster.webp"


def share_file(code: str) -> str:
    return f"share-{code}.jpg"


def video_files(code: str) -> dict[str, str]:
    dark = {name: f"film-{code}-{suffix}" for name, suffix in VIDEO_FILES.items()}
    light = {f"light-{name}": f"film-{code}-light-{suffix}" for name, suffix in VIDEO_FILES.items()}
    return dark | light


def poster_files(code: str) -> dict[str, str]:
    return {"poster": f"film-{code}-{POSTER_FILE}", "light-poster": f"film-{code}-light-{POSTER_FILE}"}


def media_root(base: str, root: str) -> str:
    return root if "://" in root else f"{base}{root}"


def resolve_film_media(code: str, base: str, film_dir: pathlib.Path, media_cfg: MediaConfig) -> dict[str, str]:
    """The film of the language in both themes, or the whole English film: two languages never mix."""
    language = code if code in media_cfg["films"] else "en"
    missing = [name for name in poster_files(language).values() if not (film_dir / name).is_file()]
    if missing:
        raise BuildError(f"Missing film poster in {film_dir}: {', '.join(missing)}")
    videos = {name: f"{media_root(base, media_cfg['root'])}film/{file}" for name, file in video_files(language).items()}
    posters = {name: f"{base}assets/film/{file}" for name, file in poster_files(language).items()}
    return {"av1-hd-type": media_cfg["av1HdType"]} | videos | posters


def build_page(
    template: str,
    meta: dict[str, str],
    t: dict[str, str],
    active_langs: list[dict[str, str]],
    film_dir: pathlib.Path,
    media_cfg: MediaConfig,
) -> str:
    code = meta["code"]
    base = "" if not meta["dir"] else "../"
    shot_lang = meta["shots"]
    canonical = lang_url(meta)
    is_fr = code == "fr"
    hic_url = "https://human-in-command.github.io/fr/" if is_fr else "https://human-in-command.github.io/"
    visum_url = "https://human-in-command.github.io/visum/fr/" if is_fr else "https://human-in-command.github.io/visum/"
    themes_doc_url = (
        "https://github.com/human-in-command/odea/blob/main/docs/reference/themes.fr.md"
        if is_fr
        else "https://github.com/human-in-command/odea/blob/main/docs/reference/themes.md"
    )

    hreflang_lines = [
        f'<link rel="alternate" hreflang="{item["code"]}" href="{lang_url(item)}">'
        for item in active_langs
    ]
    hreflang_lines.append(f'<link rel="alternate" hreflang="x-default" href="{SITE_ORIGIN}">')

    if meta["fonts"] == "latcyr":
        font_preload = f'<link rel="preload" href="{base}assets/fonts/NotoSerif-LatCyr.woff2" as="font" type="font/woff2" crossorigin>'
        extra_font_css = f'<link rel="stylesheet" href="{base}assets/fonts/fonts-latcyr.css">'
    elif meta["fonts"] == "cjk":
        font_preload = ""
        extra_font_css = f'<link rel="stylesheet" href="{base}assets/fonts/fonts-cjk.css">'
    else:
        font_preload = f'<link rel="preload" href="{base}assets/fonts/Fraunces.woff2" as="font" type="font/woff2" crossorigin>'
        extra_font_css = ""

    lang_menu_items = []
    for item in active_langs:
        href = rel_href(meta, item)
        cur_attr = ' aria-current="page"' if item["code"] == code else ""
        lang_menu_items.append(
            f'      <li><a href="{esc(href)}" hreflang="{item["code"]}" lang="{item["code"]}" '
            f'data-choose-lang="{item["code"]}"{cur_attr}>{esc(item["native"])}</a></li>'
        )
    lang_pop_mod = " single-col" if len(active_langs) <= 4 else ""

    json_ld = json.dumps(
        {
            "@context": "https://schema.org",
            "@type": "SoftwareApplication",
            "name": "Odea",
            "inLanguage": code,
            "url": canonical,
            "description": t["meta.ldDescription"],
            "applicationCategory": "BusinessApplication, DeveloperApplication",
            "operatingSystem": "Linux, Windows, macOS",
            "license": "https://www.gnu.org/licenses/agpl-3.0.html",
            "image": f"{SITE_ORIGIN}assets/{share_file(code)}",
            "codeRepository": "https://github.com/human-in-command/odea",
            "sameAs": ["https://github.com/human-in-command/odea"],
            "publisher": {
                "@type": "Organization",
                "name": "Human in Command",
                "url": hic_url,
            },
            "offers": {
                "@type": "Offer",
                "price": "0",
                "priceCurrency": meta["currency"],
            },
        },
        ensure_ascii=False,
        indent=2,
    ).replace("</", "<\\/")

    site_i18n_json = json.dumps(
        {
            "copy": t["install.copy"],
            "copied": t["install.copied"],
            "switchLight": t["nav.switchLight"],
            "switchDark": t["nav.switchDark"],
            "filmPauseAria": t["hero.filmPauseAria"],
            "filmPlayAria": t["hero.filmPlayAria"],
            "filmPauseLabel": t["hero.filmPauseLabel"],
            "filmPlayLabel": t["hero.filmPlayLabel"],
        },
        ensure_ascii=False,
    ).replace("</", "<\\/")

    def img_src(name: str) -> str:
        return f"{base}assets/img/{name}-editorial-dark-{shot_lang}.webp"

    def portal_img_src(name: str) -> str:
        return f"{media_root(base, media_cfg['root'])}shots/{name}-editorial-dark-{shot_lang}.webp"

    credits_parts = [f'      <div class="ti">{esc(t["footer.creditsTitle"])}</div>']
    for key, label, url in THANKS_ORDER:
        credits_parts.append(f'      <i>{esc(t[f"footer.thanks.{key}"])}</i><a href="{esc(url)}">{esc(label)}</a>')
    credits_parts.append('      <div class="sep"></div>')
    credits_parts.append(f'      <div class="ti">{esc(t["footer.houseTitle"])}</div>')
    credits_parts.append(f'      <i>{esc(t["footer.house.visum"])}</i><a href="{esc(visum_url)}">Visum</a>')
    credits_parts.append(f'      <i>{esc(t["footer.house.hic"])}</i><a href="{esc(hic_url)}">Human in Command</a>')

    film = resolve_film_media(code, base, film_dir, media_cfg)

    agent_prompt = expand_rich(
        t["install.agentPrompt"],
        {
            "{guideUrl}": "https://github.com/human-in-command/odea/blob/main/docs/guides/install-with-agent.md",
            "{localUrl}": "http://127.0.0.1:7820",
        },
    )
    docker_comment = expand_rich(t["install.dockerComment"], {"{localUrl}": "http://127.0.0.1:7820"})

    values = {
        "LANG": code,
        "BASE": base,
        "SHOT_LANG": shot_lang,
        "MEDIA_ROOT": esc(media_root(base, media_cfg["root"])),
        "OG_LOCALE": meta["og"],
        "SHARE_URL": f"{SITE_ORIGIN}assets/{share_file(code)}",
        "CANONICAL_URL": canonical,
        "HREFLANG_LINKS": "\n".join(hreflang_lines),
        "FONT_PRELOAD": font_preload,
        "EXTRA_FONT_STYLESHEET": extra_font_css,
        "LANG_SCRIPT": build_lang_script(meta, active_langs),
        "JSON_LD": json_ld,
        "SITE_I18N_JSON": site_i18n_json,
        "LANG_CODE_SHORT": esc(meta["short"]),
        "LANG_POP_MOD": lang_pop_mod,
        "LANG_MENU_ITEMS": "\n".join(lang_menu_items),
        "THEMES_DOC_URL": themes_doc_url,
        "VISUM_URL": visum_url,
        "HIC_URL": hic_url,
        "FILM_POSTER": esc(film["poster"]),
        "FILM_LIGHT_POSTER": esc(film["light-poster"]),
        "FILM_DATA_ATTRS": "".join(f' data-{name}="{esc(value)}"' for name, value in film.items()),
        "IMG_DECK": img_src("deck"),
        "IMG_NET1": img_src("net1"),
        "IMG_NET2": img_src("net2"),
        "IMG_NET3": img_src("net3"),
        "IMG_DECIDE": img_src("decide"),
        "IMG_FOR_YOU": img_src("for-you"),
        "IMG_NETWORK": img_src("network"),
        "IMG_DOCUMENTS": img_src("documents"),
        "IMG_THREADS": img_src("threads-relay"),
        "IMG_PLANS_SUBS": img_src("plans-subs"),
        "IMG_PLANS_CASCADE": img_src("plans-cascade"),
        "IMG_PLANS_USAGE": img_src("plans-usage"),
        "IMG_PHONE": img_src("phone"),
        "IMG_FOLLOW": img_src("follow"),
        "IMG_WRITE": img_src("write"),
        "IMG_RECEIVE": img_src("receive"),
        "IMG_MACHINES": img_src("machines"),
        "IMG_MACHINES_DIAGRAM": f"{base}assets/machines-a-{shot_lang}.webp",
        "META_TITLE": esc(t["meta.title"]),
        "META_DESCRIPTION": esc(t["meta.description"]),
        "META_OG_DESCRIPTION": esc(t["meta.ogDescription"]),
        "META_OG_IMAGE_ALT": esc(t["meta.ogImageAlt"]),
        "META_TWITTER_DESCRIPTION": esc(t["meta.twitterDescription"]),
        "NAV_NETWORK": esc(t["nav.network"]),
        "NAV_WHO": esc(t["nav.who"]),
        "NAV_VERDICTS": esc(t["nav.verdicts"]),
        "NAV_PLANS": esc(t["nav.plans"]),
        "NAV_MACHINES": esc(t["nav.machines"]),
        "NAV_INSTALL": esc(t["nav.install"]),
        "NAV_CHOOSE_PALETTE": esc(t["nav.choosePalette"]),
        "NAV_PALETTE_GROUP": esc(t["nav.paletteGroup"]),
        "PAL_EDITORIAL": esc(t["nav.palettes.editorial"]),
        "PAL_SIDERAL": esc(t["nav.palettes.sideral"]),
        "PAL_EMERAUDE": esc(t["nav.palettes.emeraude"]),
        "PAL_FORGE": esc(t["nav.palettes.forge"]),
        "PAL_OBSIDIENNE": esc(t["nav.palettes.obsidienne"]),
        "PAL_NOCTURNE": esc(t["nav.palettes.nocturne"]),
        "NAV_SWITCH_LIGHT": esc(t["nav.switchLight"]),
        "NAV_CHOOSE_LANG": esc(t["nav.chooseLang"]),
        "NAV_LANG_MENU_ARIA": esc(t["nav.langMenuAria"]),
        "HERO_EYEBROW": esc(t["hero.eyebrow"]),
        "HERO_H1": title_html(code, t["hero.h1"]),
        "HERO_MOTTO": esc(t["hero.motto"]),
        "HERO_SUB": esc(t["hero.sub"]),
        "HERO_NOT_AI_LEAD": esc(t["hero.notAiLead"]),
        "HERO_NOT_AI_BODY": esc(t["hero.notAiBody"]),
        "HERO_CTA_START": esc(t["hero.ctaStart"]),
        "HERO_CTA_SCREENS": esc(t["hero.ctaScreens"]),
        "HERO_WORKS_WITH": esc(t["hero.worksWith"]),
        "HERO_WORKS_OWN": esc(t["hero.worksOwn"]),
        "HERO_FILM_ARIA": esc(t["hero.filmAria"]),
        "HERO_FILM_PLAY_ARIA": esc(t["hero.filmPlayAria"]),
        "HERO_FILM_PLAY_LABEL": esc(t["hero.filmPlayLabel"]),
        "SCREENS_ARIA": esc(t["screens.aria"]),
        "SCREENS_TAB_DECK": esc(t["screens.tabs.deck"]),
        "SCREENS_TAB_NETWORK": esc(t["screens.tabs.network"]),
        "SCREENS_TAB_FOR_YOU": esc(t["screens.tabs.forYou"]),
        "SCREENS_TAB_DOCUMENTS": esc(t["screens.tabs.documents"]),
        "SCREENS_TAB_THREADS": esc(t["screens.tabs.threads"]),
        "SCREENS_TAB_PLANS": esc(t["screens.tabs.plans"]),
        "SCREENS_ALT_DECK": esc(t["screens.alts.deck"]),
        "SCREENS_ALT_NETWORK": esc(t["screens.alts.network"]),
        "SCREENS_ALT_FOR_YOU": esc(t["screens.alts.forYou"]),
        "SCREENS_ALT_DOCUMENTS": esc(t["screens.alts.documents"]),
        "SCREENS_ALT_THREADS": esc(t["screens.alts.threads"]),
        "SCREENS_ALT_PLANS": esc(t["screens.alts.plans"]),
        "SCREENS_CAP_DECK": esc(t["screens.captions.deck"]),
        "SCREENS_CAP_NETWORK": esc(t["screens.captions.network"]),
        "SCREENS_CAP_FOR_YOU": esc(t["screens.captions.forYou"]),
        "SCREENS_CAP_DOCUMENTS": esc(t["screens.captions.documents"]),
        "SCREENS_CAP_THREADS": esc(t["screens.captions.threads"]),
        "SCREENS_CAP_PLANS": esc(t["screens.captions.plans"]),
        "SCALE_H2_1": esc(t["scale.h2Line1"]),
        "SCALE_H2_2": esc(t["scale.h2Line2"]),
        "SCALE_TABS_ARIA": esc(t["scale.tabsAria"]),
        "SCALE_TAB_SOLO": esc(t["scale.tabs.solo"]),
        "SCALE_TAB_TEAM": esc(t["scale.tabs.team"]),
        "SCALE_TAB_ORG": esc(t["scale.tabs.org"]),
        "SCALE_LEAD": esc(t["scale.lead"]),
        "SCALE_ALT_SOLO": esc(t["scale.alts.solo"]),
        "SCALE_ALT_TEAM": esc(t["scale.alts.team"]),
        "SCALE_ALT_ORG": esc(t["scale.alts.org"]),
        "SCALE_CAP_SOLO": esc(t["scale.captions.solo"]),
        "SCALE_CAP_TEAM": esc(t["scale.captions.team"]),
        "SCALE_CAP_ORG": esc(t["scale.captions.org"]),
        "STYLE_H2_1": esc(t["style.h2Line1"]),
        "STYLE_H2_2": esc(t["style.h2Line2"]),
        "STYLE_LEAD": esc(t["style.lead"]),
        "STYLE_TABS_ARIA": esc(t["style.tabsAria"]),
        "STYLE_TAB_CHOOSE": esc(t["style.tabChoose"]),
        "STYLE_TAB_BUILD": esc(t["style.tabBuild"]),
        "STYLE_MODE_GROUP_ARIA": esc(t["style.modeGroupAria"]),
        "STYLE_MODE_DARK": esc(t["style.modeDark"]),
        "STYLE_MODE_LIGHT": esc(t["style.modeLight"]),
        "STYLE_BUILD_H3": esc(t["style.buildH3"]),
        "STYLE_BUILD_INTRO": esc(t["style.buildIntro"]),
        "STYLE_STEP1_TITLE": esc(t["style.step1Title"]),
        "STYLE_STEP1_BODY_HTML": expand_rich(t["style.step1Body"], {"{code}": "<code>web/odea.css</code>"}),
        "STYLE_STEP2_TITLE": esc(t["style.step2Title"]),
        "STYLE_STEP2_BODY": esc(t["style.step2Body"]),
        "STYLE_STEP3_TITLE": esc(t["style.step3Title"]),
        "STYLE_STEP3_BODY": esc(t["style.step3Body"]),
        "STYLE_DOC_LINK": esc(t["style.docLink"]),
        "STYLE_CODE_CAPTION": esc(t["style.codeCaption"]),
        "WHO_H2_1": esc(t["who.h2Line1"]),
        "WHO_H2_2": esc(t["who.h2Line2"]),
        "WHO_LEAD": esc(t["who.lead"]),
        "WHO_COL1_TITLE": esc(t["who.col1Title"]),
        "WHO_COL1_BODY": esc(t["who.col1Body"]),
        "WHO_COL2_TITLE": esc(t["who.col2Title"]),
        "WHO_COL2_BODY": esc(t["who.col2Body"]),
        "WHO_COL3_TITLE": esc(t["who.col3Title"]),
        "WHO_COL3_BODY": esc(t["who.col3Body"]),
        "WHO_COL1_ALT": esc(t["who.col1Alt"]),
        "WHO_COL2_ALT": esc(t["who.col2Alt"]),
        "WHO_COL3_ALT": esc(t["who.col3Alt"]),
        "VERDICTS_FMT_IMAGE": esc(t["verdicts.fmt.image"]),
        "VERDICTS_FMT_PDF": esc(t["verdicts.fmt.pdf"]),
        "VERDICTS_FMT_OFFICE": esc(t["verdicts.fmt.office"]),
        "VERDICTS_FMT_DIAGRAM": esc(t["verdicts.fmt.diagram"]),
        "VERDICTS_FMT_FORMULA": esc(t["verdicts.fmt.formula"]),
        "VERDICTS_FMT_AUDIO": esc(t["verdicts.fmt.audio"]),
        "VERDICTS_FMT_VIDEO": esc(t["verdicts.fmt.video"]),
        "VERDICTS_FMT_CODE": esc(t["verdicts.fmt.code"]),
        "IMG_WHO_PRODUCT": portal_img_src("who-product"),
        "IMG_WHO_CREATIVE": portal_img_src("who-creative"),
        "IMG_WHO_FINANCE": portal_img_src("who-finance"),
        "VERDICTS_H2_1": esc(t["verdicts.h2Line1"]),
        "VERDICTS_H2_2": esc(t["verdicts.h2Line2"]),
        "VERDICTS_LEAD": esc(t["verdicts.lead"]),
        "VERDICTS_DECK_ALT": esc(t["verdicts.deckAlt"]),
        "VERDICTS_DECIDE_TITLE": esc(t["verdicts.decideTitle"]),
        "VERDICTS_DECIDE_BODY": esc(t["verdicts.decideBody"]),
        "VERDICTS_DECIDE_ALT": esc(t["verdicts.decideAlt"]),
        "VERDICTS_PHONE_TITLE": esc(t["verdicts.phoneTitle"]),
        "VERDICTS_PHONE_BODY": esc(t["verdicts.phoneBody"]),
        "VERDICTS_PHONE_ALT": esc(t["verdicts.phoneAlt"]),
        "VERDICTS_FOLLOW_TITLE": esc(t["verdicts.followTitle"]),
        "VERDICTS_FOLLOW_BODY": esc(t["verdicts.followBody"]),
        "VERDICTS_FOLLOW_ALT": esc(t["verdicts.followAlt"]),
        "VERDICTS_WRITE_TITLE": esc(t["verdicts.writeTitle"]),
        "VERDICTS_WRITE_BODY": esc(t["verdicts.writeBody"]),
        "VERDICTS_WRITE_ALT": esc(t["verdicts.writeAlt"]),
        "VERDICTS_RECEIVE_TITLE": esc(t["verdicts.receiveTitle"]),
        "VERDICTS_RECEIVE_BODY": esc(t["verdicts.receiveBody"]),
        "VERDICTS_RECEIVE_ALT": esc(t["verdicts.receiveAlt"]),
        "PLANS_H2_1": esc(t["plans.h2Line1"]),
        "PLANS_H2_2": esc(t["plans.h2Line2"]),
        "PLANS_LEAD": esc(t["plans.lead"]),
        "PLANS_LOCAL_LABEL": esc(t["plans.localLabel"]),
        "PLANS_TAB_SUBS": esc(t["plans.tabs.subs"]),
        "PLANS_TAB_CASCADE": esc(t["plans.tabs.cascade"]),
        "PLANS_TAB_USAGE": esc(t["plans.tabs.usage"]),
        "PLANS_ALT_SUBS": esc(t["plans.alts.subs"]),
        "PLANS_ALT_CASCADE": esc(t["plans.alts.cascade"]),
        "PLANS_ALT_USAGE": esc(t["plans.alts.usage"]),
        "PLANS_CAP_SUBS": esc(t["plans.captions.subs"]),
        "PLANS_CAP_CASCADE": esc(t["plans.captions.cascade"]),
        "PLANS_CAP_USAGE": esc(t["plans.captions.usage"]),
        "PLANS_COL1_TITLE": esc(t["plans.col1Title"]),
        "PLANS_COL1_BODY": esc(t["plans.col1Body"]),
        "PLANS_COL2_TITLE": esc(t["plans.col2Title"]),
        "PLANS_COL2_BODY": esc(t["plans.col2Body"]),
        "PLANS_COL3_TITLE": esc(t["plans.col3Title"]),
        "PLANS_COL3_BODY": esc(t["plans.col3Body"]),
        "PLANS_DOC_LINK": esc(t["plans.docLink"]),
        "MACHINES_H2_1": esc(t["machines.h2Line1"]),
        "MACHINES_H2_2": esc(t["machines.h2Line2"]),
        "MACHINES_LEAD": esc(t["machines.lead"]),
        "MACHINES_TAB_LIVE": esc(t["machines.tabs.live"]),
        "MACHINES_TAB_DIAGRAM": esc(t["machines.tabs.diagram"]),
        "MACHINES_ALT_LIVE": esc(t["machines.alts.live"]),
        "MACHINES_ALT_DIAGRAM": esc(t["machines.alts.diagram"]),
        "MACHINES_CAP_LIVE": esc(t["machines.captions.live"]),
        "MACHINES_CAP_DIAGRAM": esc(t["machines.captions.diagram"]),
        "GUARDRAILS_H2_1": esc(t["guardrails.h2Line1"]),
        "GUARDRAILS_H2_2": esc(t["guardrails.h2Line2"]),
        "GUARDRAILS_LEAD": esc(t["guardrails.lead"]),
        "GUARDRAILS_COL1_TITLE": esc(t["guardrails.col1Title"]),
        "GUARDRAILS_COL1_BODY": esc(t["guardrails.col1Body"]),
        "GUARDRAILS_COL2_TITLE": esc(t["guardrails.col2Title"]),
        "GUARDRAILS_COL2_BODY": esc(t["guardrails.col2Body"]),
        "GUARDRAILS_COL3_TITLE": esc(t["guardrails.col3Title"]),
        "GUARDRAILS_COL3_BODY_HTML": expand_rich(
            t["guardrails.col3Body"],
            {
                "{code1}": "<code>auto_successor</code>",
                "{code2}": "<code>credit_switch</code>",
                "{code3}": "<code>warm_hibernate</code>",
            },
        ),
        "GUARDRAILS_DOC_LINK": esc(t["guardrails.docLink"]),
        "GUARDRAILS_VISUM_TITLE_HTML": expand_rich(
            t["guardrails.visumTitle"],
            {"{em}": f'<em>{esc(t["guardrails.visumTitleEm"])}</em>'},
        ),
        "GUARDRAILS_VISUM_BODY": esc(t["guardrails.visumBody"]),
        "GUARDRAILS_VISUM_LINK": esc(t["guardrails.visumLink"]),
        "INSTALL_H2_1": esc(t["install.h2Line1"]),
        "INSTALL_H2_2": esc(t["install.h2Line2"]),
        "INSTALL_LEAD": esc(t["install.lead"]),
        "INSTALL_AGENT_TITLE": esc(t["install.agentTitle"]),
        "INSTALL_AGENT_INTRO": esc(t["install.agentIntro"]),
        "INSTALL_AGENT_PROMPT": agent_prompt,
        "INSTALL_AGENT_GUIDE_LINK": esc(t["install.agentGuideLink"]),
        "INSTALL_COPY": esc(t["install.copy"]),
        "INSTALL_DOCKER_COMMENT": docker_comment,
        "INSTALL_WORKSTATION_SUMMARY": esc(t["install.workstationSummary"]),
        "INSTALL_RELEASES_NOTE_HTML": expand_rich(
            t["install.releasesNote"],
            {
                "{releases}": f'<a href="https://github.com/human-in-command/odea/releases/latest">{esc(t["install.releasesLink"])}</a>',
                "{deployment}": f'<a href="https://github.com/human-in-command/odea/blob/main/docs/guides/deployment.md">{esc(t["install.deploymentLink"])}</a>',
            },
        ),
        "FOOTER_CREDITS_SUMMARY": esc(t["footer.creditsSummary"]),
        "FOOTER_CREDITS_HTML": "\n".join(credits_parts),
        "FOOTER_SECURITY": esc(t["footer.security"]),
        "FOOTER_LIMITATIONS": esc(t["footer.limitations"]),
        "FOOTER_TOUR": esc(t["footer.tour"]),
        "FOOTER_CONTRIBUTE": esc(t["footer.contribute"]),
        "FOOTER_REPORT_WORDING": esc(t["footer.reportWording"]),
        "SHOT_CLOSE": esc(t["shots.close"]),
        "FOOTER_BACK_TO_TOP": esc(t["footer.backToTop"]),
    }

    def replace_token(m: re.Match[str]) -> str:
        name = m.group(0)[2:-2]
        if name not in values:
            raise BuildError(f"Unknown template token: {m.group(0)}")
        return values[name]

    rendered = TOKEN_RE.sub(replace_token, template)
    rendered = re.sub(r"\n{3,}", "\n\n", rendered)
    rendered = rendered.replace("\n\n<link rel=\"preload\"", "\n<link rel=\"preload\"")
    rendered = rendered.replace("\n\n<script>\ndocument.documentElement", "\n<script>\ndocument.documentElement")
    leftover = TOKEN_RE.findall(rendered)
    if leftover:
        raise BuildError(f"Unresolved template token(s) in {code}: {leftover}")
    return rendered


def build_sitemap(active_langs: list[dict[str, str]]) -> str:
    lines = [
        '<?xml version="1.0" encoding="UTF-8"?>',
        '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"',
        '        xmlns:xhtml="http://www.w3.org/1999/xhtml">',
    ]
    for item in active_langs:
        lines.append("  <url>")
        lines.append(f"    <loc>{lang_url(item)}</loc>")
        for alt in active_langs:
            lines.append(f'    <xhtml:link rel="alternate" hreflang="{alt["code"]}" href="{lang_url(alt)}"/>')
        lines.append(f'    <xhtml:link rel="alternate" hreflang="x-default" href="{SITE_ORIGIN}"/>')
        lines.append("  </url>")
    lines.append("</urlset>")
    return "\n".join(lines) + "\n"


def generate(
    src_dir: pathlib.Path,
    out_dir: pathlib.Path,
    texts_dir: pathlib.Path | None = None,
    film_dir: pathlib.Path | None = None,
    langs: list[str] | None = None,
    available_only: bool = False,
    media_root_override: str | None = None,
) -> list[str]:
    texts_dir = texts_dir or (src_dir / "texts")
    film_dir = film_dir or (out_dir / "assets" / "film")
    template_path = src_dir / "template.html"
    if not template_path.is_file():
        raise BuildError(f"Missing template: {template_path}")
    template = template_path.read_text(encoding="utf-8")

    media_cfg = load_media_config(src_dir / "media.json")
    if media_root_override is not None:
        media_cfg["root"] = media_root_override

    en_path = texts_dir / "en.json"
    if not en_path.is_file():
        raise BuildError(f"Missing reference schema: {en_path}")
    schema = flatten(json.loads(en_path.read_text(encoding="utf-8")))

    if langs is not None:
        unknown = [c for c in langs if c not in LANG_BY_CODE]
        if unknown:
            raise BuildError(f"Unknown language code(s): {', '.join(unknown)}")
        active_langs = [LANG_BY_CODE[c] for c in langs]
    elif available_only:
        active_langs = [item for item in LANGUAGES if (texts_dir / f"{item['code']}.json").is_file()]
        if not active_langs or active_langs[0]["code"] != "en":
            raise BuildError("en.json must be present when using --available")
    else:
        active_langs = list(LANGUAGES)

    loaded: dict[str, dict[str, str]] = {}
    for item in active_langs:
        loaded[item["code"]] = load_and_validate(texts_dir, item["code"], schema)

    rendered_pages: dict[str, str] = {}
    for item in active_langs:
        rendered_pages[item["code"]] = build_page(template, item, loaded[item["code"]], active_langs, film_dir, media_cfg)

    sitemap_xml = build_sitemap(active_langs)

    out_dir.mkdir(parents=True, exist_ok=True)
    for item in active_langs:
        target = out_dir / "index.html" if not item["dir"] else out_dir / item["dir"] / "index.html"
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(rendered_pages[item["code"]], encoding="utf-8")

    (out_dir / "sitemap.xml").write_text(sitemap_xml, encoding="utf-8")
    return [item["code"] for item in active_langs]


def main(argv: list[str] | None = None) -> int:
    here = pathlib.Path(__file__).resolve().parent
    ap = argparse.ArgumentParser(description="Build static Odea homepage HTML files and sitemap.xml.")
    ap.add_argument("--src-dir", type=pathlib.Path, default=here, help="Directory holding template.html and texts/")
    ap.add_argument("--texts-dir", type=pathlib.Path, default=None, help="Override directory holding <lang>.json")
    ap.add_argument("--out-dir", type=pathlib.Path, default=here.parents[1] / "site", help="Output site/ directory")
    ap.add_argument("--film-dir", type=pathlib.Path, default=None, help="Directory holding the film posters")
    ap.add_argument("--media-root", type=str, default=None, help="Address of the videos instead of `root` in media.json")
    ap.add_argument("--available", action="store_true", help="Build only languages whose <lang>.json currently exists")
    ap.add_argument("--langs", type=str, default="", help="Comma-separated subset of language codes to build")
    args = ap.parse_args(argv)

    lang_list = [c.strip() for c in args.langs.split(",") if c.strip()] if args.langs else None
    try:
        built = generate(
            src_dir=args.src_dir,
            out_dir=args.out_dir,
            texts_dir=args.texts_dir,
            film_dir=args.film_dir,
            langs=lang_list,
            available_only=args.available,
            media_root_override=args.media_root,
        )
    except BuildError as exc:
        print(f"build error: {exc}", file=sys.stderr)
        return 1

    print(f"Built {len(built)} language(s) into {args.out_dir}: {', '.join(built)}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
