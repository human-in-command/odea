#!/usr/bin/env python3
"""Draw the sharing image of every language from its generated page, over a moment of the original dark film. Run it after build.py.

  python3 tools/site/share.py --films <folder of the original dark videos>         # every language
  python3 tools/site/share.py --films <folder of the original dark videos> fr ja   # only these ones
  CHROMIUM=/path/to/chrome python3 tools/site/share.py --films <folder>

Expects `film-<code>-sombre-1080p.mp4` in `--films` for each language listed in `media.json`.
Needs Chromium, ffmpeg and ImageMagick. The images are committed: neither the build nor the tests draw them.
"""
from __future__ import annotations

import argparse
import os
import pathlib
import shutil
import subprocess
import tempfile
from concurrent.futures import ThreadPoolExecutor

from build import LANGUAGES, load_media_config, share_file

WIDTH, HEIGHT = 1200, 630
FILM_SECOND = 46.6
WORKERS = 3
STYLE = """<style>
html{overflow:hidden}body{width:1200px;height:630px;overflow:hidden;background:#0a0a0c}
.top>:not(.br),.eyebrow,.hero-aside,.hero-film,main>:not(.hero),footer{display:none!important}
.top{position:absolute;padding:44px 60px 0;background:none!important}.top .br{font-size:36px}.top .br img{width:50px;height:50px;margin-right:14px}
.hero{height:630px;padding:0 60px!important;background:none!important}
.hero-top{display:block;position:relative;z-index:2;width:500px;margin:0;padding-top:190px}
h1{font-size:68px!important;text-wrap:balance}.mot{font-size:37px!important;margin-top:24px!important}
:root:is([lang=ru],[lang=uk],[lang=tr],[lang=de],[lang=es]) h1{font-size:58px!important}
:root:is([lang=ru],[lang=uk],[lang=tr],[lang=de],[lang=es]) .mot{font-size:33px!important}
:root:is([lang=ja],[lang=ko],[lang=zh-Hans],[lang=zh-Hant]) h1{font-size:52px!important}
:root:is([lang=ja],[lang=ko],[lang=zh-Hans],[lang=zh-Hant]) .mot{font-size:29px!important}
:root:is([lang=ru],[lang=uk]) h1{font-size:54px!important}
.hero::after{content:"";position:absolute;left:386px;top:58px;width:980px;height:551px;background:url(FRAME) 0 0/100% 100%;-webkit-mask:linear-gradient(90deg,#0000 6%,#000 24%),linear-gradient(#0000,#000 14%,#000 84%,#0000);-webkit-mask-composite:source-in;mask-composite:intersect}
</style>"""


def browser() -> str:
    names = (os.environ.get("CHROMIUM"), "chromium", "chromium-browser", "google-chrome")
    found = next((path for name in names if name and (path := shutil.which(name))), None)
    if not found:
        raise SystemExit("Chromium not found: set CHROMIUM to its path")
    return found


def draw_frame(films: pathlib.Path, work: pathlib.Path, code: str) -> None:
    film = films / f"film-{code}-sombre-1080p.mp4"
    if not film.is_file():
        raise SystemExit(f"missing original dark film: {film}")
    subprocess.run([
        "ffmpeg", "-v", "error", "-ss", str(FILM_SECOND), "-i", str(film), "-frames:v", "1",
        "-vf", "scale=1920:1080:flags=accurate_rnd+full_chroma_int:in_color_matrix=bt709:in_range=tv",
        str(work / f"frame-{code}.png"),
    ], check=True)


def draw(chromium: str, site: pathlib.Path, work: pathlib.Path, language: dict[str, str], film: str) -> str:
    code = language["code"]
    page = work / "site" / language["dir"] / "share.html"
    source = (site / language["dir"] / "index.html").read_text(encoding="utf-8")
    style = STYLE.replace("FRAME", (work / f"frame-{film}.png").as_uri())
    page.write_text(source.replace("location.replace(", "void (").replace("</head>", f"{style}</head>"), encoding="utf-8")
    shot, target = work / f"{code}.png", site / "assets" / share_file(code)
    subprocess.run([
        chromium, "--headless", "--no-sandbox", "--disable-gpu", "--hide-scrollbars", "--force-prefers-reduced-motion", "--lang=en",
        f"--user-data-dir={work / code}", f"--window-size={WIDTH},{HEIGHT}", "--virtual-time-budget=5000",
        f"--screenshot={shot}", f"{page.as_uri()}?mode=dark",
    ], check=True, capture_output=True, timeout=90)
    subprocess.run(["convert", str(shot), "-crop", f"{WIDTH}x{HEIGHT}+0+0", "+repage", "-strip", "-quality", "90", str(target)], check=True)
    return f"{target.name} {target.stat().st_size // 1000} kB"


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n", 1)[0])
    parser.add_argument("--films", type=pathlib.Path, required=True)
    parser.add_argument("codes", nargs="*")
    arguments = parser.parse_args()
    source = pathlib.Path(__file__).resolve().parent
    site = source.parents[1] / "site"
    own_films = load_media_config(source / "media.json")["films"]
    chosen = [language for language in LANGUAGES if not arguments.codes or language["code"] in arguments.codes]
    films = {language["code"]: language["code"] if language["code"] in own_films else "en" for language in chosen}
    chromium = browser()
    with tempfile.TemporaryDirectory(prefix="odea-share-") as folder:
        work = pathlib.Path(folder)
        shutil.copytree(site, work / "site", ignore=shutil.ignore_patterns("img", "film"))
        with ThreadPoolExecutor(WORKERS) as pool:
            list(pool.map(lambda code: draw_frame(arguments.films, work, code), sorted(set(films.values()))))
            for line in pool.map(lambda language: draw(chromium, site, work, language, films[language["code"]]), chosen):
                print(line)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
