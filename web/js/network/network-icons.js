
/** @typedef {(g: CanvasRenderingContext2D, m: number) => void} Draw */
/** @typedef {{forme?: Draw, signe?: Draw, icosa?: Draw}} IconDrawing */

/** @type {Record<string, IconDrawing> & {autre: Required<IconDrawing>}} */
const DRAWINGS = {
  claude: {
    signe(g, m) {
      g.lineWidth = 10;
      for (let i = 0; i < 4; i++) {
        const a = i * Math.PI / 4;
        g.beginPath();
        g.moveTo(m - 34 * Math.cos(a), m - 34 * Math.sin(a));
        g.lineTo(m + 34 * Math.cos(a), m + 34 * Math.sin(a));
        g.stroke();
      }
    },
    icosa(g, m) {
      g.lineWidth = 7;
      for (let i = 0; i < 4; i++) {
        const a = i * Math.PI / 4;
        g.beginPath(); g.moveTo(m - 25 * Math.cos(a), m - 25 * Math.sin(a)); g.lineTo(m + 25 * Math.cos(a), m + 25 * Math.sin(a)); g.stroke();
      }
    },
  },
  cursor: {
    forme(g, m) {
      for (let i = 0; i < 6; i++) {
        const a = -Math.PI / 2 + i * Math.PI / 3;
        g.lineTo(m + 60 * Math.cos(a), m + 60 * Math.sin(a));
      }
    },
    signe(g, m) {
      g.lineWidth = 9;
      g.beginPath();
      for (const i of [0, 2, 4]) {
        const a = -Math.PI / 2 + i * Math.PI / 3;
        g.moveTo(m, m); g.lineTo(m + 46 * Math.cos(a), m + 46 * Math.sin(a));
      }
      g.stroke();
    },
    icosa(g, m) {
      g.lineWidth = 7;
      g.beginPath();
      for (const i of [0, 2, 4]) { const a = -Math.PI / 2 + i * Math.PI / 3; g.moveTo(m, m); g.lineTo(m + 30 * Math.cos(a), m + 30 * Math.sin(a)); }
      g.stroke();
    },
  },
  zcode: {
    forme(g, m) {
      g.moveTo(m, m - 62); g.lineTo(m + 62, m); g.lineTo(m, m + 62); g.lineTo(m - 62, m);
    },
    signe(g, m) {
      g.lineWidth = 11;
      g.beginPath();
      g.moveTo(m - 22, m - 22); g.lineTo(m + 22, m - 22); g.lineTo(m - 22, m + 22); g.lineTo(m + 22, m + 22);
      g.stroke();
    },
    icosa(g, m) {
      g.lineWidth = 8;
      g.beginPath(); g.moveTo(m - 17, m - 17); g.lineTo(m + 17, m - 17); g.lineTo(m - 17, m + 17); g.lineTo(m + 17, m + 17); g.stroke();
    },
  },
  codex: {
    forme(g, m) {
      g.roundRect(m - 54, m - 54, 108, 108, 22);
    },
    signe(g, m) {
      g.lineWidth = 10;
      g.beginPath();
      g.moveTo(m - 28, m - 22); g.lineTo(m - 6, m); g.lineTo(m - 28, m + 22);
      g.moveTo(m + 4, m + 24); g.lineTo(m + 30, m + 24);
      g.stroke();
    },
    icosa(g, m) {
      g.lineWidth = 7;
      g.beginPath(); g.moveTo(m - 20, m - 16); g.lineTo(m - 4, m); g.lineTo(m - 20, m + 16);
      g.moveTo(m + 3, m + 18); g.lineTo(m + 22, m + 18); g.stroke();
    },
  },
  gemini: {
    forme(g, m) {
      g.moveTo(m, m - 64);
      g.quadraticCurveTo(m + 8, m - 8, m + 64, m);
      g.quadraticCurveTo(m + 8, m + 8, m, m + 64);
      g.quadraticCurveTo(m - 8, m + 8, m - 64, m);
      g.quadraticCurveTo(m - 8, m - 8, m, m - 64);
    },
    signe(g, m) {
      g.beginPath(); g.arc(m, m, 12, 0, Math.PI * 2); g.fill();
    },
    icosa(g, m) {
      g.beginPath();
      g.moveTo(m, m - 28);
      g.quadraticCurveTo(m + 4, m - 4, m + 28, m);
      g.quadraticCurveTo(m + 4, m + 4, m, m + 28);
      g.quadraticCurveTo(m - 4, m + 4, m - 28, m);
      g.quadraticCurveTo(m - 4, m - 4, m, m - 28);
      g.fill();
    },
  },
  opencode: {
    signe(g, m) {
      g.lineWidth = 9;
      g.beginPath();
      g.moveTo(m - 8, m - 30); g.lineTo(m - 26, m - 30); g.lineTo(m - 26, m + 30); g.lineTo(m - 8, m + 30);
      g.moveTo(m + 8, m - 30); g.lineTo(m + 26, m - 30); g.lineTo(m + 26, m + 30); g.lineTo(m + 8, m + 30);
      g.stroke();
      g.fillRect(m - 8, m - 11, 16, 22);
    },
    icosa(g, m) {
      g.lineWidth = 6;
      g.beginPath();
      g.moveTo(m - 6, m - 22); g.lineTo(m - 20, m - 22); g.lineTo(m - 20, m + 22); g.lineTo(m - 6, m + 22);
      g.moveTo(m + 6, m - 22); g.lineTo(m + 20, m - 22); g.lineTo(m + 20, m + 22); g.lineTo(m + 6, m + 22);
      g.stroke();
      g.fillRect(m - 5.5, m - 7.5, 11, 15);
    },
  },
  pi: {
    forme(g, m) {
      g.moveTo(m - 52, m - 26);
      g.quadraticCurveTo(m - 44, m - 48, m - 20, m - 48);
      g.lineTo(m + 52, m - 48); g.lineTo(m + 52, m - 28);
      g.lineTo(m + 30, m - 28); g.lineTo(m + 30, m + 22);
      g.quadraticCurveTo(m + 30, m + 32, m + 42, m + 30);
      g.lineTo(m + 50, m + 26); g.lineTo(m + 50, m + 44);
      g.quadraticCurveTo(m + 34, m + 52, m + 22, m + 46);
      g.quadraticCurveTo(m + 10, m + 40, m + 10, m + 22);
      g.lineTo(m + 10, m - 28); g.lineTo(m - 12, m - 28);
      g.quadraticCurveTo(m - 14, m + 16, m - 24, m + 48);
      g.lineTo(m - 44, m + 48);
      g.quadraticCurveTo(m - 34, m + 14, m - 32, m - 28);
      g.quadraticCurveTo(m - 40, m - 28, m - 44, m - 18);
    },
    signe() {},
    icosa(g, m) {
      g.lineWidth = 7;
      g.beginPath();
      g.moveTo(m - 22, m - 12);
      g.quadraticCurveTo(m - 17, m - 20, m - 8, m - 20);
      g.lineTo(m + 22, m - 20);
      g.moveTo(m - 9, m - 20);
      g.quadraticCurveTo(m - 10, m + 6, m - 16, m + 20);
      g.moveTo(m + 10, m - 20);
      g.lineTo(m + 10, m + 11);
      g.quadraticCurveTo(m + 10, m + 20, m + 18, m + 20);
      g.lineTo(m + 22, m + 18);
      g.stroke();
    },
  },
  dsh: {
    forme(g, m) {
      g.arc(m - 8, m + 4, 44, 0, Math.PI * 2);
      g.rect(m + 26, m - 62, 16, 124);
    },
    signe(g, m) {
      g.beginPath(); g.arc(m - 8, m + 4, 26, 0, Math.PI * 2); g.fill();
    },
    icosa(g, m) {
      g.lineWidth = 8;
      g.beginPath(); g.arc(m - 4, m + 4, 20, 0, Math.PI * 2); g.stroke();
      g.beginPath(); g.moveTo(m + 22, m - 26); g.lineTo(m + 22, m + 26); g.stroke();
    },
  },
  vibe: {
    forme(g, m) {
      g.moveTo(m - 56, m - 48);
      g.lineTo(m - 34, m - 48); g.lineTo(m - 34, m - 28); g.lineTo(m - 12, m - 28); g.lineTo(m - 12, m - 8);
      g.lineTo(m + 12, m - 8); g.lineTo(m + 12, m - 28); g.lineTo(m + 34, m - 28); g.lineTo(m + 34, m - 48);
      g.lineTo(m + 56, m - 48); g.lineTo(m + 56, m + 48); g.lineTo(m + 34, m + 48); g.lineTo(m + 34, m + 2);
      g.lineTo(m + 12, m + 2); g.lineTo(m + 12, m + 24); g.lineTo(m - 12, m + 24); g.lineTo(m - 12, m + 2);
      g.lineTo(m - 34, m + 2); g.lineTo(m - 34, m + 48); g.lineTo(m - 56, m + 48);
    },
    signe() {},
    icosa(g, m) {
      g.beginPath();
      g.moveTo(m - 28, m - 24);
      g.lineTo(m - 17, m - 24); g.lineTo(m - 17, m - 14); g.lineTo(m - 6, m - 14); g.lineTo(m - 6, m - 4);
      g.lineTo(m + 6, m - 4); g.lineTo(m + 6, m - 14); g.lineTo(m + 17, m - 14); g.lineTo(m + 17, m - 24);
      g.lineTo(m + 28, m - 24); g.lineTo(m + 28, m + 24); g.lineTo(m + 17, m + 24); g.lineTo(m + 17, m + 1);
      g.lineTo(m + 6, m + 1); g.lineTo(m + 6, m + 12); g.lineTo(m - 6, m + 12); g.lineTo(m - 6, m + 1);
      g.lineTo(m - 17, m + 1); g.lineTo(m - 17, m + 24); g.lineTo(m - 28, m + 24);
      g.fill();
    },
  },
  grok: {
    signe(g, m) {
      g.lineWidth = 10;
      g.beginPath(); g.moveTo(m - 52, m + 52); g.lineTo(m + 52, m - 52); g.stroke();
    },
    icosa(g, m) {
      g.lineWidth = 7;
      g.beginPath(); g.arc(m, m, 13, 0, Math.PI * 2); g.stroke();
      g.beginPath(); g.moveTo(m - 15, m + 15); g.lineTo(m + 15, m - 15); g.stroke();
    },
  },
  autre: {
    forme(g, m) {
      g.arc(m, m, 58, 0, Math.PI * 2);
    },
    signe(g, m) {
      g.beginPath(); g.arc(m, m, 16, 0, Math.PI * 2); g.fill();
    },
    icosa(g, m) {
      g.beginPath(); g.arc(m, m, 14, 0, Math.PI * 2); g.fill();
    },
  },
};

export const DRAWN_ICONS = Object.keys(DRAWINGS);

/** @param {string} tool @param {keyof IconDrawing} what @returns {Draw} */
function drawing(tool, what) {
  const d = Object.hasOwn(DRAWINGS, tool) ? DRAWINGS[tool] : DRAWINGS.autre;
  return d[what] || DRAWINGS.autre[what];
}

/**
 * @param {CanvasRenderingContext2D} g @param {string} tool @param {number} m
 */
export function iconShape(g, tool, m) {
  drawing(tool, 'forme')(g, m);
}

/**
 * @param {CanvasRenderingContext2D} g @param {string} tool @param {number} m
 */
export function iconSign(g, tool, m) {
  drawing(tool, 'signe')(g, m);
}

/**
 * @param {CanvasRenderingContext2D} g @param {string} tool @param {number} m
 */
export function icosaSign(g, tool, m) {
  drawing(tool, 'icosa')(g, m);
}
