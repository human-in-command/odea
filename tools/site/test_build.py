#!/usr/bin/env python3
"""Unit tests for the Odea 12-language static site generator (stdlib only)."""
from __future__ import annotations

import html
import json
import pathlib
import re
import shutil
import tempfile
import unittest
import xml.etree.ElementTree as ET

import build

HERE = pathlib.Path(__file__).resolve().parent


class BuildTests(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = pathlib.Path(tempfile.mkdtemp(prefix="odea-site-test-"))
        self.addCleanup(lambda: shutil.rmtree(self.tmp, ignore_errors=True))
        self.film_dir = self.tmp / "film"
        self.film_dir.mkdir()
        for code in {"en", "fr", *build.load_media_config(HERE / "media.json")["films"]}:
            self.add_posters(code)

    def add_posters(self, code: str) -> None:
        for name in build.poster_files(code).values():
            (self.film_dir / name).touch()

    def source_with_films(self, films: list[str]) -> pathlib.Path:
        source = self.tmp / "source"
        shutil.copytree(HERE, source, ignore=shutil.ignore_patterns("__pycache__", "outils"), dirs_exist_ok=True)
        config = build.load_media_config(HERE / "media.json")
        config["films"] = films
        (source / "media.json").write_text(json.dumps(config), encoding="utf-8")
        return source

    def copy_base_texts(self) -> pathlib.Path:
        tdir = self.tmp / "texts"
        shutil.copytree(HERE / "texts", tdir)
        return tdir

    def test_strict_12_lang_fails_when_translations_missing(self) -> None:
        out = self.tmp / "out"
        tdir = self.copy_base_texts()
        (tdir / "tr.json").unlink()
        with self.assertRaises(build.BuildError) as ctx:
            build.generate(HERE, out, texts_dir=tdir, film_dir=self.film_dir)
        self.assertIn("Missing translation file", str(ctx.exception))
        self.assertFalse((out / "index.html").exists(), "All-or-nothing build must not write partial output")

    def test_missing_key_stops_build(self) -> None:
        tdir = self.copy_base_texts()
        fr = json.loads((tdir / "fr.json").read_text(encoding="utf-8"))
        del fr["hero"]["motto"]
        (tdir / "fr.json").write_text(json.dumps(fr, ensure_ascii=False), encoding="utf-8")
        with self.assertRaises(build.BuildError) as ctx:
            build.generate(HERE, self.tmp / "out", texts_dir=tdir, film_dir=self.film_dir, available_only=True)
        self.assertIn("hero.motto", str(ctx.exception))

    def test_unknown_key_stops_build(self) -> None:
        tdir = self.copy_base_texts()
        fr = json.loads((tdir / "fr.json").read_text(encoding="utf-8"))
        fr["hero"]["extraKey"] = "oops"
        (tdir / "fr.json").write_text(json.dumps(fr, ensure_ascii=False), encoding="utf-8")
        with self.assertRaises(build.BuildError) as ctx:
            build.generate(HERE, self.tmp / "out", texts_dir=tdir, film_dir=self.film_dir, available_only=True)
        self.assertIn("extraKey", str(ctx.exception))

    def test_empty_value_stops_build(self) -> None:
        tdir = self.copy_base_texts()
        fr = json.loads((tdir / "fr.json").read_text(encoding="utf-8"))
        fr["nav"]["install"] = "   "
        (tdir / "fr.json").write_text(json.dumps(fr, ensure_ascii=False), encoding="utf-8")
        with self.assertRaises(build.BuildError) as ctx:
            build.generate(HERE, self.tmp / "out", texts_dir=tdir, film_dir=self.film_dir, available_only=True)
        self.assertIn("empty value", str(ctx.exception))

    def test_missing_placeholder_stops_build(self) -> None:
        tdir = self.copy_base_texts()
        fr = json.loads((tdir / "fr.json").read_text(encoding="utf-8"))
        fr["guardrails"]["col3Body"] = "Sans les jetons de code."
        (tdir / "fr.json").write_text(json.dumps(fr, ensure_ascii=False), encoding="utf-8")
        with self.assertRaises(build.BuildError) as ctx:
            build.generate(HERE, self.tmp / "out", texts_dir=tdir, film_dir=self.film_dir, available_only=True)
        self.assertIn("placeholder mismatch", str(ctx.exception))

    def test_exclamation_mark_stops_build(self) -> None:
        tdir = self.copy_base_texts()
        fr = json.loads((tdir / "fr.json").read_text(encoding="utf-8"))
        fr["hero"]["motto"] = "Vous gardez le dernier mot !"
        (tdir / "fr.json").write_text(json.dumps(fr, ensure_ascii=False), encoding="utf-8")
        with self.assertRaises(build.BuildError) as ctx:
            build.generate(HERE, self.tmp / "out", texts_dir=tdir, film_dir=self.film_dir, available_only=True)
        self.assertIn("exclamation mark", str(ctx.exception))

    def base_language_texts(self) -> pathlib.Path:
        tdir = self.copy_base_texts()
        for item in build.LANGUAGES:
            if item["code"] not in ("en", "fr"):
                (tdir / f"{item['code']}.json").unlink(missing_ok=True)
        return tdir

    def test_french_punctuation_never_starts_a_line(self) -> None:
        out = self.tmp / "out"
        build.generate(HERE, out, texts_dir=self.base_language_texts(), film_dir=self.film_dir, available_only=True)
        page = (out / "fr" / "index.html").read_text(encoding="utf-8")
        text = html.unescape(re.sub(r"<[^>]+>", "\n", re.sub(r"<(script|style)\b.*?</\1>", "", page, flags=re.S)))
        self.assertEqual(re.findall(r".{0,20}(?:« | [?;:!»%]).{0,10}", text), [])

    def test_first_carousel_has_six_screens_in_order(self) -> None:
        out = self.tmp / "out"
        build.generate(HERE, out, texts_dir=self.base_language_texts(), film_dir=self.film_dir, available_only=True)
        for lang, rel in (("en", "index.html"), ("fr", "fr/index.html")):
            page = (out / rel).read_text(encoding="utf-8")
            screens = json.loads((HERE / "texts" / f"{lang}.json").read_text(encoding="utf-8"))["screens"]
            block = page[page.index('id="htabs"'):page.index('id="scale"')]
            self.assertEqual(re.findall(r'data-shot="([^"]+)"', block), ["for-you", "deck", "network", "threads-relay", "documents", "plans-subs"])
            tabs = re.findall(r'data-cap="([^"]*)">([^<]*)</button>', block)
            self.assertEqual([(html.unescape(c).replace("\u00a0", " "), html.unescape(t)) for c, t in tabs], [(screens["captions"][k], screens["tabs"][k]) for k in screens["tabs"]])
            self.assertEqual(block.count('aria-selected="true"'), 1)
            self.assertIn(f'id="hcp">{tabs[0][0]}</p>', block)
            self.assertEqual(page.count('data-shot="decide"'), 1)

    def test_full_12_language_generation_and_contracts(self) -> None:
        out = self.tmp / "out12"
        built = build.generate(HERE, out, film_dir=self.film_dir)
        self.assertEqual(len(built), 12)
        self.assertEqual(built, [x["code"] for x in build.LANGUAGES])

        for item in build.LANGUAGES:
            code = item["code"]
            page = out / ("index.html" if not item["dir"] else f"{item['dir']}/index.html")
            self.assertTrue(page.is_file(), f"Missing page {page}")
            content = page.read_text(encoding="utf-8")
            self.assertIn(f'<html lang="{code}"', content)
            self.assertIn('hreflang="x-default"', content)
            self.assertEqual(content.count(f"{build.SITE_ORIGIN}assets/share-{code}.jpg"), 3)
            self.assertIn('https://github.com/human-in-command/odea/issues/new', content)

            for other in build.LANGUAGES:
                self.assertIn(f'lang="{other["code"]}"', content)
                self.assertIn(f'>{other["native"]}</a>', content)
                self.assertIn(f'hreflang="{other["code"]}"', content)

            if item["fonts"] == "latin":
                self.assertNotIn("fonts-latcyr.css", content)
                self.assertNotIn("fonts-cjk.css", content)
                self.assertIn("Fraunces.woff2", content)
            elif item["fonts"] == "latcyr":
                self.assertIn("fonts-latcyr.css", content)
                self.assertNotIn("fonts-cjk.css", content)
                self.assertIn("NotoSerif-LatCyr.woff2", content)
                self.assertNotIn("Fraunces.woff2", content)
            elif item["fonts"] == "cjk":
                self.assertIn("fonts-cjk.css", content)
                self.assertNotIn("fonts-latcyr.css", content)
                self.assertNotIn("Fraunces.woff2", content)

            if code == "fr":
                self.assertIn('data-shots="fr"', content)
                self.assertIn("deck-editorial-dark-fr.webp", content)
                self.assertIn("machines-a-fr.webp", content)
            else:
                self.assertIn('data-shots="en"', content)
                self.assertIn("deck-editorial-dark-en.webp", content)
                self.assertIn("machines-a-en.webp", content)

        tree = ET.parse(out / "sitemap.xml")
        root = tree.getroot()
        ns = {"s": "http://www.sitemaps.org/schemas/sitemap/0.9", "x": "http://www.w3.org/1999/xhtml"}
        urls = root.findall("s:url", ns)
        self.assertEqual(len(urls), 12)
        for u in urls:
            links = u.findall("x:link", ns)
            self.assertEqual(len(links), 13)
            hreflangs = {l.attrib["hreflang"] for l in links}
            self.assertEqual(hreflangs, {x["code"] for x in build.LANGUAGES} | {"x-default"})

    def test_every_language_has_the_zoom_dialog_with_its_close_label(self) -> None:
        out = self.tmp / "zoom12"
        build.generate(HERE, out, film_dir=self.film_dir)
        for item in build.LANGUAGES:
            code = item["code"]
            page = out / ("index.html" if not item["dir"] else f"{item['dir']}/index.html")
            content = page.read_text(encoding="utf-8")
            label = json.loads((HERE / "texts" / f"{code}.json").read_text(encoding="utf-8"))["shots"]["close"]
            self.assertEqual(content.count('<dialog class="zoom" id="zoom">'), 1)
            self.assertIn(f'<button type="button" class="zoom-close" id="zoom-close" autofocus aria-label="{html.escape(label)}"', content)
            self.assertNotIn("zoomable", content, "the zoom state is set by app.js, not by the markup")

    def film_referenced(self, out: pathlib.Path, code: str) -> set[str]:
        content = (out / build.LANG_BY_CODE[code]["dir"] / "index.html").read_text(encoding="utf-8")
        return set(re.findall(r"film-[\w-]+\.(?:av1\.mp4|mp4|webp)", content))

    def film_files(self, code: str) -> set[str]:
        return set(build.video_files(code).values()) | set(build.poster_files(code).values())

    def test_languages_without_their_film_show_the_whole_english_one(self) -> None:
        out = self.tmp / "out"
        build.generate(self.source_with_films(["en", "fr"]), out, film_dir=self.film_dir)
        for item in build.LANGUAGES:
            film = "fr" if item["code"] == "fr" else "en"
            self.assertEqual(self.film_referenced(out, item["code"]), self.film_files(film), item["code"])

    def test_a_language_joins_with_its_own_posters(self) -> None:
        source = self.source_with_films(["en", "ja"])
        for name in build.poster_files("ja").values():
            (self.film_dir / name).unlink(missing_ok=True)
        with self.assertRaisesRegex(build.BuildError, "film-ja-poster.webp"):
            build.generate(source, self.tmp / "out", film_dir=self.film_dir)
        self.add_posters("ja")
        build.generate(source, self.tmp / "out", film_dir=self.film_dir)
        self.assertEqual(self.film_referenced(self.tmp / "out", "ja"), self.film_files("ja"))

    def test_unknown_language_or_missing_english_film_stops_build(self) -> None:
        for films in (["fr"], ["en", "xx"]):
            with self.subTest(films), self.assertRaises(build.BuildError):
                build.generate(self.source_with_films(films), self.tmp / "out", film_dir=self.film_dir)

    def test_videos_come_from_the_media_root_and_posters_from_the_site(self) -> None:
        root = build.load_media_config(HERE / "media.json")["root"]
        for films, shown in ((["en", "de"], "de"), (["en"], "en")):
            with self.subTest(films):
                out = self.tmp / f"out-{shown}"
                build.generate(self.source_with_films(films), out, film_dir=self.film_dir)
                page = (out / "de" / "index.html").read_text(encoding="utf-8")
                self.assertIn(f'data-media="{root}"', page)
                for name, file in build.video_files(shown).items():
                    self.assertIn(f'data-{name}="{root}film/{file}"', page)
                for name, file in build.poster_files(shown).items():
                    self.assertIn(f'data-{name}="../assets/film/{file}"', page)

    def test_new_captures_come_from_the_media_root(self) -> None:
        root = build.load_media_config(HERE / "media.json")["root"]
        out = self.tmp / "out"
        build.generate(HERE, out, film_dir=self.film_dir)
        page = (out / "fr" / "index.html").read_text(encoding="utf-8")
        for name in ("product", "creative", "finance"):
            self.assertIn(f'data-shot="who-{name}" data-portal src="{root}shots/who-{name}-editorial-dark-fr.webp"', page)

    def test_local_media_root_follows_the_page(self) -> None:
        out = self.tmp / "out"
        build.generate(HERE, out, film_dir=self.film_dir, media_root_override="media/")
        self.assertIn('data-media="media/"', (out / "index.html").read_text(encoding="utf-8"))
        self.assertIn('data-media="../media/"', (out / "fr" / "index.html").read_text(encoding="utf-8"))

    def test_default_mode_follows_device_preference_with_dark_fallback(self) -> None:
        out = self.tmp / "out"
        build.generate(HERE, out, texts_dir=self.base_language_texts(), film_dir=self.film_dir, available_only=True)
        for rel in ("index.html", "fr/index.html"):
            page = (out / rel).read_text(encoding="utf-8")
            self.assertIn('data-mode="dark"', page)
            head = page[:page.index("</head>")]
            i_query = head.index("p.get(k)")
            i_storage = head.index("localStorage.getItem('odea.site.' + k)")
            i_media = head.index("prefers-color-scheme: light")
            i_theme = head.index('meta[name="theme-color"]')
            i_poster = head.index("rel: 'preload'")
            self.assertLess(i_query, i_storage)
            self.assertLess(i_storage, i_media)
            self.assertLess(i_media, i_theme)
            self.assertLess(i_theme, i_poster)
            self.assertIn("v.parentElement.dataset.film = m", page)


if __name__ == "__main__":
    unittest.main()
