import { SLOT_COLORS } from '../core/tints-pure.ts';

export const SCENE_FOLD = Object.freeze({
  fond: '#050b20', brume: '0.0011',
  'aurore-1': 'rgba(80,120,255,.30)', 'aurore-2': 'rgba(40,190,255,.18)', 'aurore-3': 'rgba(70,80,240,.22)',
  'depot-0': '#78a6fd', 'depot-1': '#b88dfe', 'depot-2': '#ff6ea7', 'depot-3': '#189d0a', 'depot-4': '#09bae1',
  'depot-5': '#aed5ff', 'depot-6': '#55c44b', 'depot-7': '#2d84ff', 'depot-8': '#8273ff', 'depot-9': '#e875e0',
  'depot-10': '#fe7a6c', 'depot-11': '#03997e', 'depot-12': '#79eac2', 'depot-13': '#ecbcff', 'depot-14': '#ffbdc0',
  'depot-15': '#0b90c5', 'depot-16': '#b958fe', 'depot-17': '#de44d0', 'depot-18': '#fa308b', 'depot-19': '#fe3831',
  gris: '#5a6592', 'session-eteinte': '#3d4874', vif: '#ffffff', 'vif-part': '0.3',
  'chaleur-0': '#232b4e', 'chaleur-1': '#4257c8', 'chaleur-2': '#8f9bff',
  'chaleur-3': '#3fd9ff', 'chaleur-4': '#9af3ff',
  'fil-actif': '#3fd9ff', 'fil-actif-coeur': '#8f9bff', 'fil-pause': '#6470c0', 'fil-eteint': '#3a4468',
  'humain-coeur': '#fff6dc', 'humain-1': '#f3d48a', 'humain-2': '#e0a93f', 'humain-maille': '#f7e2a8',
  message: '#ffffff', 'message-shade': '#000000',
  'electron-tete': '#e8fbff', 'electron-lueur': '#3fd9ff', 'electron-trainee': '#8f9bff',
  'invite-coeur': '#fff1cc', 'invite-1': '#ffb020', 'invite-2': '#ff7a1a',
  'invite-electron-tete': '#fff4d6', 'invite-electron-lueur': '#ffb020', 'invite-electron-trainee': '#ff7a1a',
  voisin: '#b1b8ff', hors: '#141a30', equipe: '#8f9bff',
  lueur: '0.6 0.35 0.45', melange: 'additif',
  'compte-claude': '#f0936a', 'compte-glm': '#6f9bff', 'compte-groupe': '#c9d36a', 'compte-autre': '#9aa0c4',
  'compte-openai': '#e07ad8', 'compte-google': '#4fd1a5',
});

export const CIRCUIT_FLASH = { dark: '#ffffff', light: '#7b8494' };
export const CIRCUIT_GOLD_HOT = '#ffcc5c';
export const CIRCUIT_GOLD_LIT = '#ffe7a3';
export const CIRCUIT_GOLD_LIGHT = { base: '#c88814', lit: '#ffe7a3', edge: '#4d2b00' };
export const CIRCUIT_CROSS = { dark: '#d6dfec', light: '#5c6675' };
export const CIRCUIT_SILVER_EDGE = { dark: '#293548', light: '#1e293b' };

export function buildScenePalette(readSceneVar: (key: string) => string, readMuted: () => string, { version, clair, editorial, tint = (hex) => hex }: { version: number, clair: boolean, editorial: boolean, tint?: (hex: string) => string }) {
  const fold = (SCENE_FOLD as Record<string, string>);
    const v = (k: string): string => (readSceneVar(k) || fold[k]);
    const numbers = (k: string): number[] => v(k).split(/\s+/).map(Number).filter(Number.isFinite);
  const gleam = numbers('lueur');
  return {
    version,
    clair,
    editorial,
    fond: v('fond'),
    brume: Number(v('brume')) || 0,
    aurore: [v('aurore-1'), v('aurore-2'), v('aurore-3')],
    depots: SLOT_COLORS.map((_, i) => tint(v(`depot-${i}`))),
    gris: v('gris'),
    sessionEteinte: v('session-eteinte'),
    repos: readMuted() || SCENE_FOLD['compte-autre'],
    vif: v('vif'),
    vifPart: Number(v('vif-part')) || 0,
    chaleur: [0, 1, 2, 3, 4].map((i) => v(`chaleur-${i}`)),
    fil: { actif: v('fil-actif'), coeur: v('fil-actif-coeur'), pause: v('fil-pause'), eteint: v('fil-eteint') },
    humain: { coeur: v('humain-coeur'), de: v('humain-1'), a: v('humain-2'), maille: v('humain-maille') },
    message: { heart: v('message'), shade: v('message-shade') },
    electron: { tete: v('electron-tete'), lueur: v('electron-lueur'), trainee: v('electron-trainee') },
    invite: {
      coeur: v('invite-coeur'), de: v('invite-1'), a: v('invite-2'), maille: v('invite-1'),
      electron: {
        tete: v('invite-electron-tete'), lueur: v('invite-electron-lueur'),
        trainee: v('invite-electron-trainee'),
      },
    },
    inviteClos: {
      coeur: v('session-eteinte'), de: v('session-eteinte'), a: v('gris'),
      maille: v('session-eteinte'),
    },
    voisin: v('voisin'),
    hors: v('hors'),
    equipe: v('equipe'),
    lueur: gleam.length === 3 && gleam[0] > 0 ? gleam : null,
    additif: v('melange') === 'additif',
    comptes: {
      claude: v('compte-claude'), glm: v('compte-glm'), groupe: v('compte-groupe'),
      openai: v('compte-openai'), google: v('compte-google'), autre: v('compte-autre'),
    },
  };
}

export const VIEW_LIGHTS = {
  dark: { key: '#fff1d6', rim: '#d8e6ff', sky: '#dfe6f5', floor: '#26221b' },
  light: { key: '#fff1d6', rim: '#d8e6ff', sky: '#fbf8f0', floor: '#8f887c' },
};

export const PLAIN_SKIN = { towerEdgeMix: 0, towerLine: 1, roof: 'flat', roofDepth: 0, footFlare: 0 };

export const ROOFS = ['flat', 'spire', 'gem', 'anvil', 'shard', 'dome'];
export const PLATE_SHAPES = ['soft', 'pill', 'square', 'cut', 'notch'];

export const TOWER_PAPER = { dark: '#03050b', light: '#f4f5fb' };

export function towerPaper(fond: string, clair: boolean, editorial: boolean): string {
  if (editorial) return fond;
  return clair ? TOWER_PAPER.light : TOWER_PAPER.dark;
}

export const EDITORIAL_METAL_DEFAULTS = Object.freeze({
  goldDark: 0xe6c373,
  goldLight: 0xb88f3b,
  silverDark: 0xb6c0ce,
  silverLight: 0x8a929e,
  envDark: 1.35,
  envLight: 1.0,
  goldRoughness: 0.22,
  silverRoughness: 0.26,
});

export const STYLE_3D_COLORS = Object.freeze({
  fenduCore: '#e8fbff',
  feuilletsAxis: '#eaffff',
  prismeCore: '#eefbff',
  forgeSide: '#1c222e',
  forgeTop: '#121722',
});

export function resolveEditorialMetalConfig(readVar: (name: string) => string, { version, clair }: { version: number, clair: boolean }) {
    const readNum = (name: string, fallback: number, min: number, max: number): number => {
    const raw = readVar(name);
    if (!raw) return fallback;
    const n = Number(raw);
    return Number.isFinite(n) ? Math.min(max, Math.max(min, n)) : fallback;
  };
  const light = !!clair;
  return {
    version,
    light,
    goldColor: readVar('--scene-metal-or') || (light ? EDITORIAL_METAL_DEFAULTS.goldLight : EDITORIAL_METAL_DEFAULTS.goldDark),
    silverColor: readVar('--scene-metal-argent') || (light ? EDITORIAL_METAL_DEFAULTS.silverLight : EDITORIAL_METAL_DEFAULTS.silverDark),
    envIntensity: readNum('--scene-metal-env', light ? EDITORIAL_METAL_DEFAULTS.envLight : EDITORIAL_METAL_DEFAULTS.envDark, 0, 4),
    goldRoughness: readNum('--scene-metal-or-rugosite', EDITORIAL_METAL_DEFAULTS.goldRoughness, 0.04, 1),
    silverRoughness: readNum('--scene-metal-argent-rugosite', EDITORIAL_METAL_DEFAULTS.silverRoughness, 0.04, 1),
  };
}
