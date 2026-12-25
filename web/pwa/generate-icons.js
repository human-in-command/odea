// Maskable/iOS icons (180, 512) use a full square background so iOS does not render transparent corners black.
const { chromium } = require(process.env.PLAYWRIGHT_PATH || 'playwright');
const fs = require('fs');
const path = require('path');

const ICONS = path.join(__dirname, 'icons');
const source = fs.readFileSync(path.join(ICONS, 'constellation.svg'), 'utf8');
const full = source
  .replace(/rx="116"/g, 'rx="0"')
  .replace(/\s*<rect x="3" y="3"[^>]*\/>/, '');

const OUTPUTS = [
  ['icon-180.png', 180, full],
  ['icon-192.png', 192, source],
  ['icon-512.png', 512, source],
  ['icon-512-maskable.png', 512, full],
  ['favicon-32.png', 32, source],
];

(async () => {
  const b = await chromium.launch();
  const p = await b.newPage();
  for (const [name, side, svg] of OUTPUTS) {
    await p.setViewportSize({ width: side, height: side });
    await p.setContent(`<body style="margin:0;background:transparent">${
      svg.replace('<svg ', `<svg width="${side}" height="${side}" style="display:block" `)}</body>`);
    await p.locator('svg').screenshot({ path: path.join(ICONS, name), omitBackground: true });
  }
  await b.close();
  console.log(`icônes posées dans ${ICONS}`);
})();
