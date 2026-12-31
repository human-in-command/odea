// Interactive tabs, palettes and mode, language menu, hero film, copy buttons and reveals. Zero dependencies.
const root = document.documentElement;
root.classList.add('js');
const $ = (id) => document.getElementById(id);
const base = root.dataset.base || '';
const media = root.dataset.media;
const shotLang = root.dataset.shots || (root.lang === 'fr' ? 'fr' : 'en');

const I18N = (() => {
  const el = $('site-i18n');
  if (el) {
    try { return JSON.parse(el.textContent); } catch {}
  }
  return {
    copy: 'Copy',
    copied: 'Copied',
    switchLight: 'Switch to light mode',
    switchDark: 'Switch to dark mode',
    filmPauseAria: 'Pause the film',
    filmPlayAria: 'Play the film',
    filmPauseLabel: 'Pause',
    filmPlayLabel: 'Play'
  };
})();

const GROUPS = [
  ['htabs', 'hpv', 'hcp'],
  ['ptabs', 'pv', 'pcp'],
  ['mtabs', 'mv-frame', 'mcp'],
  ['tabs', 'net', 'cp'],
  ['stabs', 'spanels', null]
];

const active = GROUPS.map(() => 0);

function renderGroup(j) {
  const [tid, vid, cid] = GROUPS[j];
  const tEl = $(tid), vEl = $(vid), cEl = $(cid);
  if (!tEl || !vEl) return;
  const idx = active[j];
  const tabs = [...tEl.querySelectorAll('[role=tab]')];
  tabs.forEach((b, i) => {
    const on = i === idx;
    b.classList.toggle('on', on);
    b.setAttribute('aria-selected', on);
    b.tabIndex = on ? 0 : -1;
  });
  [...vEl.children].filter((el) => !el.dataset.loop).forEach((el, i) => {
    if (el.tagName === 'IMG') { el.classList.toggle('on', i === idx); load(el); }
    else el.hidden = i !== idx;
  });
  root.dispatchEvent(new Event('odea:tab'));
  if (cEl && tabs[idx]?.dataset.cap !== undefined) cEl.textContent = tabs[idx].dataset.cap;
}

GROUPS.forEach(([tid], j) => {
  const tEl = $(tid);
  if (!tEl) return;
  const tabs = [...tEl.querySelectorAll('[role=tab]')];
  const show = (i) => { active[j] = i; renderGroup(j); };
  tabs.forEach((b, i) => {
    b.onclick = () => show(i);
    b.onkeydown = (e) => {
      const step = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
      if (!step) return;
      e.preventDefault();
      const n = (i + step + tabs.length) % tabs.length;
      show(n);
      tabs[n].focus();
    };
  });
});

const look = root.dataset;
const shots = document.querySelectorAll('img[data-src]');

const captureFile = (name) => `${name}-${look.palette}-${look.mode}-${shotLang}.webp`;

function load(im) {
  if (!im.dataset.src) return;
  const folder = 'portal' in im.dataset ? `${media}shots/` : `${base}assets/img/`;
  const next = im.dataset.shot ? `${folder}${captureFile(im.dataset.shot)}` : im.dataset.src;
  im.classList.toggle('own', Boolean(im.dataset.shot));
  const fresh = im.getAttribute('src') === next;
  if (im.closest('.stage-frame, .net') && !im.classList.contains('on')) {
    if (!fresh) im.removeAttribute('src');
  } else if (!fresh) im.src = next;
}

function paint() {
  shots.forEach(load);
  document.querySelectorAll('[data-set-palette]').forEach((b) => b.setAttribute('aria-pressed', b.dataset.setPalette === look.palette));
  document.querySelectorAll('[data-set-mode]').forEach((b) => b.setAttribute('aria-pressed', b.dataset.setMode === look.mode));
  document.querySelectorAll('[data-toggle-mode]').forEach((b) => {
    const isLight = look.mode === 'light';
    b.setAttribute('aria-pressed', isLight);
    const label = isLight ? I18N.switchDark : I18N.switchLight;
    b.setAttribute('aria-label', label);
    b.title = label;
  });
  document.querySelector('meta[name="theme-color"]').content = getComputedStyle(root).getPropertyValue('--bg').trim();
}

function choose(key, value) {
  look[key] = value;
  try { localStorage.setItem(`odea.site.${key}`, value); } catch {}
  const url = new URL(location.href);
  url.searchParams.set('palette', look.palette);
  url.searchParams.set('mode', look.mode);
  history.replaceState(history.state, '', url);
  paint();
  root.dispatchEvent(new Event('odea:look'));
}

document.querySelectorAll('[data-set-palette]').forEach((b) => { b.onclick = () => choose('palette', b.dataset.setPalette); });
document.querySelectorAll('[data-set-mode]').forEach((b) => { b.onclick = () => choose('mode', b.dataset.setMode); });
document.querySelectorAll('[data-toggle-mode]').forEach((b) => { b.onclick = () => choose('mode', look.mode === 'light' ? 'dark' : 'light'); });
GROUPS.forEach((_, j) => renderGroup(j));
paint();

const th = $('th'), thBtn = $('th-btn'), lp = $('lp');
const openTh = (on) => {
  if (!th || !thBtn) return;
  th.classList.toggle('open', on);
  thBtn.setAttribute('aria-expanded', on);
  if (on && lp) lp.open = false;
};
if (th && thBtn) {
  thBtn.onclick = () => openTh(!th.classList.contains('open'));
  addEventListener('click', (e) => { if (!th.contains(e.target)) openTh(false); });
  th.addEventListener('focusout', (e) => { if (e.relatedTarget && !th.contains(e.relatedTarget)) openTh(false); });
  addEventListener('keydown', (e) => {
    if (e.key !== 'Escape' || !th.classList.contains('open')) return;
    openTh(false);
    thBtn.focus();
  });
}

if (lp) {
  const lpSum = lp.querySelector('summary');
  lp.addEventListener('toggle', () => { if (lp.open) openTh(false); });
  addEventListener('click', (e) => { if (lp.open && !lp.contains(e.target)) lp.open = false; });
  lp.addEventListener('focusout', (e) => { if (lp.open && e.relatedTarget && !lp.contains(e.relatedTarget)) lp.open = false; });
  addEventListener('keydown', (e) => {
    if (e.key !== 'Escape' || !lp.open) return;
    lp.open = false;
    lpSum?.focus();
  });
  const rememberLang = (a) => {
    const code = a.dataset.chooseLang;
    if (!code) return;
    try {
      localStorage.setItem('odea.site.lang', code);
      localStorage.setItem('odea.site.lang.seen', '1');
    } catch {}
  };
  lp.querySelectorAll('a[data-choose-lang]').forEach((a) => {
    a.addEventListener('auxclick', () => rememberLang(a));
    a.addEventListener('click', (e) => {
      rememberLang(a);
      if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
      if (a.getAttribute('aria-current') === 'page') { e.preventDefault(); lp.open = false; return; }
      const dest = new URL(a.getAttribute('href'), location.href);
      const cur = new URLSearchParams(location.search);
      cur.delete('lang');
      const qs = cur.toString();
      dest.search = qs ? '?' + qs : '';
      dest.hash = location.hash;
      e.preventDefault();
      location.href = dest.href;
    });
  });
}

document.querySelectorAll('.copy-btn').forEach((btn) => {
  btn.onclick = async () => {
    const target = $(btn.dataset.copy);
    if (!target) return;
    const raw = target.innerText
      .split('\n')
      .filter((line) => !line.trim().startsWith('#'))
      .join('\n')
      .trim();
    try {
      await navigator.clipboard.writeText(raw);
      btn.textContent = I18N.copied;
      btn.classList.add('ok');
      setTimeout(() => {
        btn.textContent = I18N.copy;
        btn.classList.remove('ok');
      }, 1800);
    } catch {
      const range = document.createRange();
      range.selectNodeContents(target);
      const sel = window.getSelection();
      sel.removeAllRanges();
      sel.addRange(range);
    }
  };
});

const heroFilm = $('hero-film'), filmCtrl = $('film-ctrl');
let film = $('hero-video');
if (heroFilm && film && filmCtrl) {
  const reduceMotion = matchMedia('(prefers-reduced-motion: reduce)');
  const narrow = matchMedia('(max-width: 720px)');
  const saveData = Boolean(navigator.connection && navigator.connection.saveData);
  const files = { ...film.dataset };
  const themeOf = () => (look.mode === 'light' ? 'light' : 'dark');
  const posterOf = (theme) => (theme === 'light' ? files.lightPoster : files.poster);
  let shown = themeOf(), pending = null, loaded = false, userPaused = false, visible = true;
  let wantsPlay = !(reduceMotion.matches || saveData);

  const setCtrl = (playing) => {
    heroFilm.classList.toggle('is-paused', !playing);
    const label = playing ? I18N.filmPauseAria : I18N.filmPlayAria;
    filmCtrl.setAttribute('aria-label', label);
    filmCtrl.title = label;
    const lbl = filmCtrl.querySelector('.film-ctrl-lbl');
    if (lbl) lbl.textContent = playing ? I18N.filmPauseLabel : I18N.filmPlayLabel;
  };

  const attachSources = (video, theme) => {
    const hd = !narrow.matches, light = theme === 'light';
    const add = (src, type) => {
      if (!src) return;
      const s = document.createElement('source');
      s.src = src;
      s.type = type;
      video.append(s);
    };
    if (hd) add(light ? files.lightAv1Hd : files.av1Hd, files.av1HdType);
    // Desktops without AV1 play the 720p H.264 track.
    add(light ? files.lightMp4Sd : files.mp4Sd, 'video/mp4');
    video.lastElementChild.onerror = () => fail(video);
    video.preload = 'auto';
    video.load();
  };

  // Without its video the film stays a still picture: no button, and another try at the next change of theme.
  const fail = (video) => {
    if (video !== film && video !== pending) return;
    if (pending) { drop(pending); pending = null; }
    film.pause();
    film.replaceChildren();
    film.load();
    loaded = false;
    filmCtrl.hidden = true;
    showPoster(themeOf());
  };

  const play = () => {
    if (!loaded) { attachSources(film, shown); loaded = true; }
    const video = film;
    video.play().then(() => { if (video === film) setCtrl(true); }, () => { if (video === film && !pending) setCtrl(false); });
  };

  const toggleFilm = () => {
    wantsPlay = film.paused;
    userPaused = !wantsPlay;
    if (wantsPlay) play();
    else film.pause();
  };

  const listen = (video) => {
    video.onclick = toggleFilm;
    video.addEventListener('play', () => { if (video === film) setCtrl(true); });
    video.addEventListener('pause', () => { if (video === film) setCtrl(false); });
    video.addEventListener('playing', () => { if (video === film) filmCtrl.hidden = false; });
    video.addEventListener('error', () => { if (video.error) fail(video); });
  };

  const drop = (video) => {
    video.remove();
    video.pause();
    video.replaceChildren();
    video.load();
  };

  const showTheme = (theme) => {
    shown = theme;
    heroFilm.dataset.film = theme;
  };

  const showPoster = (theme) => {
    film.poster = posterOf(theme);
    showTheme(theme);
  };

  // A paused film may have painted its frame already: the timer then stands in for the callback.
  const nextFrame = (video) => new Promise((done) => {
    video.requestVideoFrameCallback?.(done);
    setTimeout(done, video.paused ? 80 : 400);
  });
  const once = (video, event) => new Promise((done) => video.addEventListener(event, done, { once: true }));

  // The film on display keeps playing until the other theme is ready at the same instant, on top of it.
  const changeTheme = async () => {
    const theme = themeOf();
    if (pending) { drop(pending); pending = null; }
    if (theme === shown) return;
    if (!loaded) {
      const image = new Image();
      image.src = posterOf(theme);
      await image.decode().catch(() => {});
      if (theme !== themeOf() || loaded) { if (loaded) changeTheme(); return; }
      showPoster(theme);
      if (!filmCtrl.hidden) return;
      if (wantsPlay && visible) play();
      else filmCtrl.hidden = false;
      return;
    }
    const next = film.cloneNode(false);
    pending = next;
    next.removeAttribute('id');
    next.removeAttribute('poster');
    next.muted = true;
    next.classList.add('film-next');
    film.after(next);
    attachSources(next, theme);
    const seek = async (time) => {
      const settled = once(next, 'seeked');
      next.currentTime = time % next.duration;
      await settled;
      if (next.readyState < 3) await once(next, 'canplay');
    };
    await once(next, 'loadedmetadata');
    if (next !== pending) return;
    next.addEventListener('error', () => { if (next === pending) fail(next); });
    let lead = 0;
    for (let i = 0; i < 4; i += 1) {
      const playing = !film.paused, asked = performance.now();
      await seek(film.currentTime + (playing ? lead : 0));
      if (next !== pending) return;
      if (playing) await next.play().catch(() => {});
      await nextFrame(next);
      if (next !== pending) return;
      const gap = film.currentTime - next.currentTime;
      if (film.paused === !playing && Math.abs(gap) < 0.09) break;
      lead = Math.min(1.5, playing ? lead + gap : (performance.now() - asked) / 1000);
    }
    const old = film;
    if (old.paused) next.pause();
    film = next;
    pending = null;
    listen(next);
    showTheme(theme);
    next.classList.remove('film-next');
    old.removeAttribute('id');
    next.id = 'hero-video';
    drop(old);
    setCtrl(!next.paused);
  };

  filmCtrl.onclick = (e) => { e.stopPropagation(); toggleFilm(); };
  listen(film);
  showTheme(shown);
  root.addEventListener('odea:look', changeTheme);

  new IntersectionObserver((entries) => {
    visible = entries[entries.length - 1].isIntersecting;
    if (!visible) film.pause();
    else if (wantsPlay && !userPaused && loaded) play();
  }, { threshold: 0.5 }).observe(heroFilm);

  reduceMotion.addEventListener('change', (e) => {
    if (e.matches) { wantsPlay = false; film.pause(); }
  });

  if (wantsPlay) play();
  else setCtrl(false);
}

const LOOPS = ['for-you-editorial-dark-en', 'for-you-editorial-dark-fr', 'for-you-editorial-light-en', 'for-you-editorial-light-fr'];

const stage = $('hpv');
if (stage && LOOPS.length && !matchMedia('(prefers-reduced-motion: reduce)').matches && !navigator.connection?.saveData) {
  const hero = $('hero-film');
  const unavailable = new Set();
  let video = null, button = null, inView = false, held = false;

  const label = () => {
    const playing = !video.paused;
    button.classList.toggle('is-held', !playing);
    button.setAttribute('aria-label', playing ? I18N.filmPauseAria : I18N.filmPlayAria);
    button.title = button.getAttribute('aria-label');
  };

  const remove = () => {
    if (!video) return;
    const old = video;
    video = null;
    old.remove();
    button.remove();
    old.pause();
    old.removeAttribute('src');
    old.load();
  };

  // One moving picture at a time: the loop waits until the hero film is paused, by the reader or out of sight.
  const refresh = () => {
    const name = stage.querySelector('img.on')?.getAttribute('src')?.match(/([^/]+)\.webp$/)?.[1];
    if (video && video.dataset.loop !== name) remove();
    const clear = inView && ($('hero-video')?.paused ?? true);
    if (!clear || held) { video?.pause(); return; }
    if (!video && LOOPS.includes(name) && !unavailable.has(name)) {
      video = Object.assign(document.createElement('video'), { muted: true, loop: true, playsInline: true, src: `${media}loops/${name}.mp4` });
      video.className = 'stage-loop';
      video.dataset.loop = name;
      video.setAttribute('aria-hidden', 'true');
      video.addEventListener('playing', (e) => e.target.classList.add('on'), { once: true });
      video.addEventListener('error', () => { if (video?.dataset.loop === name) { unavailable.add(name); remove(); } });
      button = $('film-ctrl').cloneNode(true);
      button.removeAttribute('id');
      button.removeAttribute('aria-controls');
      button.className = 'film-ctrl loop-ctrl';
      button.dataset.loop = name;
      button.onclick = () => {
        held = !video.paused;
        if (!held && !$('hero-video').paused) $('film-ctrl').click();
        refresh();
      };
      for (const event of ['play', 'pause']) video.addEventListener(event, () => { if (video) label(); });
      label();
      stage.append(video, button);
    }
    video?.play().catch(() => {});
  };

  new IntersectionObserver((entries) => {
    inView = entries[entries.length - 1].isIntersecting;
    refresh();
  }, { threshold: 0.5 }).observe(stage);
  for (const event of ['play', 'pause']) hero?.addEventListener(event, refresh, true);
  root.addEventListener('odea:tab', refresh);
  root.addEventListener('odea:look', refresh);
}

const zoom = $('zoom');
if (zoom && zoom.showModal) {
  const zoomBox = $('zoom-box'), zoomImg = $('zoom-img'), zoomClose = $('zoom-close');
  const SHOTS = 'img[data-shot], img.night';
  let opener = null;

  const onDisplay = (im) => !im.closest('.stage-frame, .net') || im.classList.contains('on');

  const markShots = () => document.querySelectorAll(SHOTS).forEach((im) => {
    const open = onDisplay(im) && Boolean(im.getAttribute('src'));
    im.classList.toggle('zoomable', open);
    if (open) {
      im.tabIndex = 0;
      im.setAttribute('role', 'button');
      im.setAttribute('aria-haspopup', 'dialog');
    } else {
      im.removeAttribute('tabindex');
      im.removeAttribute('role');
      im.removeAttribute('aria-haspopup');
    }
  });

  const centre = () => {
    zoomBox.scrollLeft = (zoomBox.scrollWidth - zoomBox.clientWidth) / 2;
    zoomBox.scrollTop = (zoomBox.scrollHeight - zoomBox.clientHeight) / 2;
  };

  const openShot = (im) => {
    opener = im;
    const wide = im.naturalWidth > im.naturalHeight;
    zoomImg.classList.toggle('wide', wide);
    zoomImg.style.setProperty('--h', `${im.naturalHeight}px`);
    zoomImg.src = im.currentSrc || im.src;
    zoomImg.alt = im.alt;
    zoom.setAttribute('aria-label', im.alt);
    zoom.showModal();
    root.classList.add('zoom-open');
    centre();
  };

  zoom.addEventListener('close', () => {
    root.classList.remove('zoom-open');
    zoomImg.removeAttribute('src');
    opener?.focus();
    opener = null;
  });
  zoomImg.addEventListener('load', centre);
  zoomClose.onclick = () => zoom.close();
  zoom.addEventListener('keydown', (e) => { if (e.key === 'Tab') { e.preventDefault(); zoomClose.focus(); } });
  zoom.addEventListener('click', (e) => { if (e.target === zoom || e.target === zoomBox) zoom.close(); });
  document.addEventListener('click', (e) => { if (e.target.classList?.contains('zoomable')) openShot(e.target); });
  document.addEventListener('keydown', (e) => {
    if (!['Enter', ' '].includes(e.key) || !e.target.classList?.contains('zoomable')) return;
    e.preventDefault();
    openShot(e.target);
  });
  root.addEventListener('odea:tab', markShots);
  root.addEventListener('odea:look', markShots);
  markShots();
}

addEventListener('scroll', () => $('top')?.classList.toggle('on', scrollY > 32), { passive: true });
const io = new IntersectionObserver((entries) => {
  entries.forEach((e) => {
    if (e.isIntersecting) {
      e.target.classList.add('seen');
      io.unobserve(e.target);
    }
  });
}, { threshold: 0.1 });
document.querySelectorAll('.rv').forEach((el) => io.observe(el));
if (new URLSearchParams(location.search).has('all')) {
  document.querySelectorAll('.rv').forEach((el) => el.classList.add('seen'));
}
