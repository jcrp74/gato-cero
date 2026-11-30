// Renderizador pixel-art 32x32 de Gato Cero
// Portado de oracle/gato-cara/sprites.rs con TypeScript estricto (strict: true, cero any implícitos).
// Cero llamadas de red; solo manipulación de canvas y ImageData.

export type VisualStateCode =
  | "ALL_CLEAR"
  | "PROWLING"
  | "HUNTING"
  | "NEEDS_YOU"
  | "STORE_CLOSED"
  | "OFFLINE"
  | "FISH";

export enum CatPose {
  SitA,
  SitB,
  Blink,
  AlertA,
  AlertB,
  ContentA,
  ContentB,
  Groom1,
  Groom2,
  Scratch1,
  Scratch2,
  HuntA,
  HuntB,
  FishA,
  FishB,
  SleepA,
  SleepB,
}

export interface CatPalette {
  outline: [number, number, number, number];
  fur: [number, number, number, number];
  shade: [number, number, number, number];
  patch: [number, number, number, number];
  cream: [number, number, number, number];
  pink: [number, number, number, number];
  eye: [number, number, number, number];
  collar: [number, number, number, number];
  bell: [number, number, number, number];
  fish: [number, number, number, number];
  fishDark: [number, number, number, number];
  isCalico: boolean;
  isSiamese: boolean;
}

export function buildPalette(coat: string, collar: string): CatPalette {
  const collarRgba = (color: string): [number, number, number, number] => {
    switch (color.toLowerCase()) {
      case "azul": return [0x2b, 0x7a, 0xd8, 0xff];
      case "verde": return [0x26, 0x9b, 0x62, 0xff];
      case "dorado": return [0xe0, 0xa1, 0x20, 0xff];
      case "morado": return [0x84, 0x4b, 0xc7, 0xff];
      default: return [0xd6, 0x3b, 0x45, 0xff]; // rojo
    }
  };

  const bell: [number, number, number, number] = [0xf7, 0xd0, 0x52, 0xff];
  const fish: [number, number, number, number] = [0x8e, 0xc5, 0xe6, 0xff];
  const fishDark: [number, number, number, number] = [0x3f, 0x78, 0xa8, 0xff];

  const coatSlug = coat.trim().toLowerCase();
  const isCalico = coatSlug === "calico" || coatSlug === "vaquita";
  const isSiamese = coatSlug === "siames" || coatSlug === "siamés";

  switch (coatSlug) {
    case "tuxedo":
    case "negro": {
      return {
        outline: [0x14, 0x16, 0x1c, 0xff],
        fur: [0x2f, 0x34, 0x40, 0xff],
        shade: [0x1f, 0x23, 0x2c, 0xff],
        patch: [0x26, 0x2b, 0x36, 0xff],
        cream: [0xf7, 0xf9, 0xfc, 0xff],
        pink: [0xed, 0x95, 0xa4, 0xff],
        eye: [0xf0, 0xc4, 0x46, 0xff],
        collar: collarRgba(collar),
        bell,
        fish,
        fishDark,
        isCalico: false,
        isSiamese: false,
      };
    }
    case "siames":
    case "siamés": {
      return {
        outline: [0x33, 0x25, 0x1e, 0xff],
        fur: [0xeb, 0xdc, 0xc8, 0xff],
        shade: [0x6a, 0x4c, 0x3e, 0xff],
        patch: [0x5b, 0x40, 0x33, 0xff],
        cream: [0xfb, 0xf4, 0xea, 0xff],
        pink: [0xe8, 0x9c, 0xa6, 0xff],
        eye: [0x45, 0x9c, 0xd6, 0xff],
        collar: collarRgba(collar),
        bell,
        fish,
        fishDark,
        isCalico: false,
        isSiamese: true,
      };
    }
    case "gris": {
      return {
        outline: [0x25, 0x2a, 0x32, 0xff],
        fur: [0x99, 0xa4, 0xb2, 0xff],
        shade: [0x6e, 0x79, 0x87, 0xff],
        patch: [0x7c, 0x87, 0x96, 0xff],
        cream: [0xec, 0xf0, 0xf6, 0xff],
        pink: [0xf2, 0xa2, 0xb0, 0xff],
        eye: [0x46, 0xa8, 0x99, 0xff],
        collar: collarRgba(collar),
        bell,
        fish,
        fishDark,
        isCalico: false,
        isSiamese: false,
      };
    }
    case "calico":
    case "vaquita": {
      return {
        outline: [0x24, 0x20, 0x1e, 0xff],
        fur: [0xfa, 0xf5, 0xee, 0xff],
        shade: [0xe4, 0x8b, 0x42, 0xff],
        patch: [0x38, 0x33, 0x37, 0xff],
        cream: [0xff, 0xff, 0xff, 0xff],
        pink: [0xf3, 0xa0, 0xad, 0xff],
        eye: [0x47, 0x9b, 0x62, 0xff],
        collar: collarRgba(collar),
        bell,
        fish,
        fishDark,
        isCalico: true,
        isSiamese: false,
      };
    }
    default: // naranja
      return {
        outline: [0x2b, 0x23, 0x20, 0xff],
        fur: [0xf0, 0xa3, 0x5e, 0xff],
        shade: [0xc9, 0x76, 0x3a, 0xff],
        patch: [0xd9, 0x86, 0x43, 0xff],
        cream: [0xff, 0xf4, 0xe6, 0xff],
        pink: [0xf3, 0xa0, 0xad, 0xff],
        eye: [0x3f, 0x9b, 0x6e, 0xff],
        collar: collarRgba(collar),
        bell,
        fish,
        fishDark,
        isCalico: false,
        isSiamese: false,
      };
  }
}

export function poseForState(state: VisualStateCode, tick: number): CatPose {
  switch (state) {
    case "STORE_CLOSED":
    case "OFFLINE":
      return Math.floor(tick / 12) % 2 === 0 ? CatPose.SleepA : CatPose.SleepB;
    case "FISH":
      return Math.floor(tick / 3) % 2 === 0 ? CatPose.FishA : CatPose.FishB;
    case "NEEDS_YOU":
      return Math.floor(tick / 2) % 2 === 0 ? CatPose.Scratch1 : CatPose.Scratch2;
    case "HUNTING":
      return tick % 2 === 0 ? CatPose.HuntA : CatPose.HuntB;
    case "PROWLING": {
      const seq = [
        CatPose.HuntA,
        CatPose.HuntA,
        CatPose.AlertA,
        CatPose.Blink,
        CatPose.AlertB,
        CatPose.HuntA,
      ];
      return seq[Math.floor(tick / 3) % seq.length];
    }
    case "ALL_CLEAR":
    default: {
      const idle = [
        CatPose.SitA,
        CatPose.SitA,
        CatPose.SitA,
        CatPose.SitA,
        CatPose.Blink,
        CatPose.SitA,
        CatPose.SitA,
        CatPose.SitB,
        CatPose.SitB,
        CatPose.SitA,
        CatPose.ContentA,
        CatPose.ContentA,
        CatPose.ContentB,
        CatPose.ContentA,
        CatPose.Groom1,
        CatPose.Groom2,
        CatPose.Groom1,
        CatPose.Groom2,
        CatPose.ContentA,
        CatPose.SitA,
      ];
      return idle[Math.floor(tick / 4) % idle.length];
    }
  }
}

export function isPurringTick(state: VisualStateCode, tick: number): boolean {
  if (state === "STORE_CLOSED") {
    return Math.floor(tick / 8) % 2 === 0;
  }
  if (state !== "ALL_CLEAR") return false;
  const idx = Math.floor((tick / 4) % 20);
  return idx >= 10 && idx <= 18;
}

// Textos decididos por JC el 30/11/2026; deben coincidir con BubbleForState de internal/cara/tray_icon.go.
export function bubbleForState(state: VisualStateCode): string {
  switch (state) {
    case "PROWLING": return "hmm...";
    case "HUNTING": return "¡Veo algo!";
    case "NEEDS_YOU": return "¡Sígueme!";
    case "FISH": return "¡Para ti! 🐟";
    default: return "";
  }
}

/** Tope del globo «¡Veo algo!» si la central no confirma el reporte (sin internet, por ejemplo). */
export const HUNTING_BUBBLE_MAX_MS = 120_000;

/**
 * «¡Veo algo!» solo mientras se recopilan y envían los datos: desde que empieza la caza hasta que la central confirma
 * el reporte (issue asignado) o pasan 2 minutos, lo que ocurra primero.
 */
export function huntingBubbleActive(
  view: { visual_state: string; hunting_reported?: boolean; hunting_since?: string },
  nowMs: number
): boolean {
  if (view.visual_state !== "HUNTING" || view.hunting_reported) return false;
  const since = view.hunting_since ? Date.parse(view.hunting_since) : NaN;
  if (Number.isNaN(since)) return true;
  return nowMs - since < HUNTING_BUBBLE_MAX_MS;
}

function setPx(rgba: Uint8ClampedArray, dim: number, x: number, y: number, col: [number, number, number, number]): void {
  if (x >= 0 && y >= 0 && x < dim && y < dim) {
    const idx = (y * dim + x) * 4;
    rgba[idx] = col[0];
    rgba[idx + 1] = col[1];
    rgba[idx + 2] = col[2];
    rgba[idx + 3] = col[3];
  }
}

function fillRect(rgba: Uint8ClampedArray, dim: number, x0: number, y0: number, w: number, h: number, col: [number, number, number, number]): void {
  for (let y = y0; y < y0 + h; y++) {
    for (let x = x0; x < x0 + w; x++) {
      setPx(rgba, dim, x, y, col);
    }
  }
}

function toGrayscale(px: [number, number, number, number]): [number, number, number, number] {
  if (px[3] === 0) return px;
  const lum = Math.floor((px[0] * 30 + px[1] * 59 + px[2] * 11) / 100);
  const alpha = Math.floor((px[3] * 78) / 100);
  return [lum, lum, lum, alpha];
}

function tintWarm(px: [number, number, number, number]): [number, number, number, number] {
  if (px[3] === 0) return px;
  const r = Math.min(255, px[0] + 26);
  const g = Math.min(255, px[1] + 14);
  const b = Math.max(0, px[2] - 24);
  return [r, g, b, px[3]];
}

function drawSittingCat32(rgba: Uint8ClampedArray, pose: CatPose, pal: CatPalette): void {
  const yOff = (pose === CatPose.HuntA || pose === CatPose.FishB) ? -1 : 0;
  const earPerk = (pose === CatPose.AlertA || pose === CatPose.AlertB || pose === CatPose.HuntA) ? -1 : 0;

  // Cola animada (derecha)
  const tailHigh = [CatPose.SitB, CatPose.AlertB, CatPose.ContentB, CatPose.HuntA, CatPose.FishB].includes(pose);
  const tailTipCol = pal.isCalico || pal.isSiamese ? pal.patch : pal.shade;
  if (tailHigh) {
    fillRect(rgba, 32, 23, 18 + yOff, 4, 8, pal.outline);
    fillRect(rgba, 32, 24, 19 + yOff, 2, 6, pal.fur);
    fillRect(rgba, 32, 24, 17 + yOff, 4, 3, pal.outline);
    fillRect(rgba, 32, 25, 18 + yOff, 2, 2, tailTipCol);
    fillRect(rgba, 32, 21, 24 + yOff, 4, 3, pal.outline);
    fillRect(rgba, 32, 22, 25 + yOff, 2, 1, pal.fur);
  } else {
    fillRect(rgba, 32, 22, 23 + yOff, 6, 4, pal.outline);
    fillRect(rgba, 32, 23, 24 + yOff, 4, 2, pal.fur);
    fillRect(rgba, 32, 26, 21 + yOff, 3, 4, pal.outline);
    fillRect(rgba, 32, 27, 22 + yOff, 1, 2, tailTipCol);
  }

  // Cuerpo sentado
  fillRect(rgba, 32, 7, 17 + yOff, 16, 12, pal.outline);
  fillRect(rgba, 32, 8, 18 + yOff, 14, 10, pal.fur);
  if (pal.isCalico) {
    fillRect(rgba, 32, 8, 19 + yOff, 3, 6, pal.shade);
    fillRect(rgba, 32, 19, 20 + yOff, 3, 6, pal.patch);
  } else {
    fillRect(rgba, 32, 8, 19 + yOff, 2, 8, pal.shade);
    fillRect(rgba, 32, 20, 19 + yOff, 2, 8, pal.shade);
  }
  fillRect(rgba, 32, 11, 19 + yOff, 8, 8, pal.cream);
  const pawCol = pal.isSiamese ? pal.patch : pal.cream;
  for (let x = 8; x <= 21; x++) setPx(rgba, 32, x, 28 + yOff, pal.outline);
  fillRect(rgba, 32, 9, 25 + yOff, 3, 3, pawCol);
  fillRect(rgba, 32, 18, 25 + yOff, 3, 3, pawCol);
  setPx(rgba, 32, 12, 26 + yOff, pal.outline);
  setPx(rgba, 32, 12, 27 + yOff, pal.outline);
  setPx(rgba, 32, 17, 26 + yOff, pal.outline);
  setPx(rgba, 32, 17, 27 + yOff, pal.outline);

  // Collar y cascabel dorado
  for (let x = 8; x <= 21; x++) setPx(rgba, 32, x, 17 + yOff, pal.outline);
  for (let x = 9; x <= 20; x++) setPx(rgba, 32, x, 18 + yOff, pal.collar);
  fillRect(rgba, 32, 14, 18 + yOff, 2, 2, pal.bell);

  // Orejas
  const earFurLeft = pal.isCalico ? pal.shade : (pal.isSiamese ? pal.patch : pal.fur);
  const earFurRight = pal.isCalico || pal.isSiamese ? pal.patch : pal.fur;
  fillRect(rgba, 32, 6, 4 + yOff + earPerk, 5, 5 - earPerk, pal.outline);
  fillRect(rgba, 32, 7, 5 + yOff + earPerk, 3, 4 - earPerk, earFurLeft);
  fillRect(rgba, 32, 8, 6 + yOff + earPerk, 2, 2, pal.pink);
  setPx(rgba, 32, 6, 4 + yOff + earPerk, [0, 0, 0, 0]);
  setPx(rgba, 32, 10, 4 + yOff + earPerk, [0, 0, 0, 0]);
  fillRect(rgba, 32, 19, 4 + yOff + earPerk, 5, 5 - earPerk, pal.outline);
  fillRect(rgba, 32, 20, 5 + yOff + earPerk, 3, 4 - earPerk, earFurRight);
  fillRect(rgba, 32, 20, 6 + yOff + earPerk, 2, 2, pal.pink);
  setPx(rgba, 32, 19, 4 + yOff + earPerk, [0, 0, 0, 0]);
  setPx(rgba, 32, 23, 4 + yOff + earPerk, [0, 0, 0, 0]);

  // Cabeza
  fillRect(rgba, 32, 5, 8 + yOff, 20, 10, pal.outline);
  fillRect(rgba, 32, 6, 9 + yOff, 18, 8, pal.fur);
  setPx(rgba, 32, 5, 8 + yOff, [0, 0, 0, 0]);
  setPx(rgba, 32, 24, 8 + yOff, [0, 0, 0, 0]);
  setPx(rgba, 32, 5, 17 + yOff, [0, 0, 0, 0]);
  setPx(rgba, 32, 24, 17 + yOff, [0, 0, 0, 0]);
  if (pal.isCalico) {
    fillRect(rgba, 32, 6, 9 + yOff, 5, 4, pal.shade);
    fillRect(rgba, 32, 19, 9 + yOff, 5, 4, pal.patch);
  } else if (pal.isSiamese) {
    fillRect(rgba, 32, 10, 12 + yOff, 10, 5, pal.shade);
  } else {
    fillRect(rgba, 32, 12, 9 + yOff, 2, 2, pal.shade);
    fillRect(rgba, 32, 16, 9 + yOff, 2, 2, pal.shade);
  }

  // Bigotes discretos
  for (let x = 3; x <= 5; x++) setPx(rgba, 32, x, 13 + yOff, pal.outline);
  for (let x = 3; x <= 5; x++) setPx(rgba, 32, x, 15 + yOff, pal.outline);
  for (let x = 24; x <= 26; x++) setPx(rgba, 32, x, 13 + yOff, pal.outline);
  for (let x = 24; x <= 26; x++) setPx(rgba, 32, x, 15 + yOff, pal.outline);

  // Hocico crema y nariz rosa
  if (!pal.isSiamese) fillRect(rgba, 32, 11, 14 + yOff, 8, 3, pal.cream);
  fillRect(rgba, 32, 14, 14 + yOff, 2, 1, pal.pink);
  setPx(rgba, 32, 14, 15 + yOff, pal.outline);
  setPx(rgba, 32, 15, 15 + yOff, pal.outline);

  // Ojos según pose
  const happyEyes = [CatPose.ContentA, CatPose.ContentB, CatPose.Groom1, CatPose.Groom2, CatPose.FishA, CatPose.FishB].includes(pose);
  if (pose === CatPose.Blink) {
    for (let x = 9; x <= 11; x++) setPx(rgba, 32, x, 12 + yOff, pal.outline);
    for (let x = 18; x <= 20; x++) setPx(rgba, 32, x, 12 + yOff, pal.outline);
  } else if (happyEyes) {
    setPx(rgba, 32, 9, 13 + yOff, pal.outline);
    setPx(rgba, 32, 10, 12 + yOff, pal.outline);
    setPx(rgba, 32, 11, 13 + yOff, pal.outline);
    setPx(rgba, 32, 18, 13 + yOff, pal.outline);
    setPx(rgba, 32, 19, 12 + yOff, pal.outline);
    setPx(rgba, 32, 20, 13 + yOff, pal.outline);
  } else {
    fillRect(rgba, 32, 9, 11 + yOff, 3, 3, pal.eye);
    setPx(rgba, 32, 10, 12 + yOff, pal.outline);
    setPx(rgba, 32, 9, 11 + yOff, [0xff, 0xff, 0xff, 0xff]);
    fillRect(rgba, 32, 18, 11 + yOff, 3, 3, pal.eye);
    setPx(rgba, 32, 19, 12 + yOff, pal.outline);
    setPx(rgba, 32, 18, 11 + yOff, [0xff, 0xff, 0xff, 0xff]);
  }

  // Acciones especiales
  switch (pose) {
    case CatPose.Groom1:
      fillRect(rgba, 32, 10, 16 + yOff, 4, 4, pal.outline);
      fillRect(rgba, 32, 11, 17 + yOff, 2, 2, pawCol);
      break;
    case CatPose.Groom2:
      fillRect(rgba, 32, 10, 14 + yOff, 4, 4, pal.outline);
      fillRect(rgba, 32, 11, 15 + yOff, 2, 2, pawCol);
      break;
    case CatPose.Scratch1:
      fillRect(rgba, 32, 22, 16 + yOff, 5, 5, pal.outline);
      fillRect(rgba, 32, 23, 17 + yOff, 3, 3, pawCol);
      setPx(rgba, 32, 24, 18 + yOff, pal.pink);
      break;
    case CatPose.Scratch2:
      fillRect(rgba, 32, 22, 11 + yOff, 5, 5, pal.outline);
      fillRect(rgba, 32, 23, 12 + yOff, 3, 3, pawCol);
      setPx(rgba, 32, 24, 13 + yOff, pal.pink);
      break;
    case CatPose.FishA:
    case CatPose.FishB:
      fillRect(rgba, 32, 12, 15 + yOff, 10, 4, pal.fishDark);
      fillRect(rgba, 32, 13, 16 + yOff, 8, 2, pal.fish);
      setPx(rgba, 32, 14, 16 + yOff, pal.outline);
      setPx(rgba, 32, 16, 16 + yOff, [0xff, 0xff, 0xff, 0xff]);
      fillRect(rgba, 32, 22, 14 + yOff, 2, 2, pal.fishDark);
      fillRect(rgba, 32, 22, 18 + yOff, 2, 2, pal.fishDark);
      fillRect(rgba, 32, 21, 16 + yOff, 2, 2, pal.fish);
      break;
  }
}

function drawSleep32(rgba: Uint8ClampedArray, pose: CatPose, pal: CatPalette): void {
  const breath = pose === CatPose.SleepB ? -1 : 0;
  fillRect(rgba, 32, 4, 18 + breath, 24, 10 - breath, pal.outline);
  fillRect(rgba, 32, 5, 19 + breath, 22, 8 - breath, pal.fur);
  setPx(rgba, 32, 4, 18 + breath, [0, 0, 0, 0]);
  setPx(rgba, 32, 27, 18 + breath, [0, 0, 0, 0]);
  setPx(rgba, 32, 4, 27, [0, 0, 0, 0]);
  setPx(rgba, 32, 27, 27, [0, 0, 0, 0]);
  fillRect(rgba, 32, 14, 19 + breath, 3, 3, pal.shade);
  fillRect(rgba, 32, 19, 19 + breath, 3, 3, pal.patch);
  fillRect(rgba, 32, 5, 15 + breath, 3, 3, pal.outline);
  setPx(rgba, 32, 6, 16 + breath, pal.pink);
  fillRect(rgba, 32, 10, 15 + breath, 3, 3, pal.outline);
  setPx(rgba, 32, 11, 16 + breath, pal.pink);
  for (let x = 12; x <= 14; x++) setPx(rgba, 32, x, 20 + breath, pal.collar);
  for (let x = 6; x <= 8; x++) setPx(rgba, 32, x, 22, pal.outline);
  for (let x = 10; x <= 12; x++) setPx(rgba, 32, x, 22, pal.outline);
  setPx(rgba, 32, 9, 23, pal.pink);
  fillRect(rgba, 32, 14, 25, 11, 3, pal.outline);
  fillRect(rgba, 32, 15, 26, 9, 1, pal.cream);
}

export function renderCat32RGBA(pose: CatPose, pal: CatPalette, grayscale: boolean): Uint8ClampedArray {
  const rgba = new Uint8ClampedArray(32 * 32 * 4);
  if (pose === CatPose.SleepA || pose === CatPose.SleepB) {
    drawSleep32(rgba, pose, pal);
  } else {
    drawSittingCat32(rgba, pose, pal);
  }
  if (grayscale) {
    for (let i = 0; i < rgba.length; i += 4) {
      const px: [number, number, number, number] = [rgba[i], rgba[i + 1], rgba[i + 2], rgba[i + 3]];
      const gs = toGrayscale(px);
      rgba[i] = gs[0];
      rgba[i + 1] = gs[1];
      rgba[i + 2] = gs[2];
      rgba[i + 3] = gs[3];
    }
  }
  return rgba;
}

export function drawCatOnCanvas(
  canvas: HTMLCanvasElement,
  state: VisualStateCode,
  coat: string,
  collar: string,
  tick: number,
  displayPx: number
): void {
  const dpr = Math.max(1, window.devicePixelRatio || 1);
  const scale = Math.max(1, Math.round((displayPx * dpr) / 32));
  const outDim = 32 * scale;
  if (canvas.width !== outDim || canvas.height !== outDim) {
    canvas.width = outDim;
    canvas.height = outDim;
  }
  canvas.style.width = `${displayPx}px`;
  canvas.style.height = `${displayPx}px`;
  canvas.style.imageRendering = "pixelated";

  const ctx = canvas.getContext("2d");
  if (!ctx) return;
  ctx.imageSmoothingEnabled = false;

  const pal = buildPalette(coat, collar);
  const pose = poseForState(state, tick);
  // El gato durmiendo conserva siempre su pelaje a color (nunca escala de grises).
  const raw32 = renderCat32RGBA(pose, pal, false);

  // Escalado nearest-neighbor exacto por entero en memoria (100 % nítido a cualquier DPI de Windows)
  const scaled = new Uint8ClampedArray(outDim * outDim * 4);
  for (let y = 0; y < 32; y++) {
    for (let x = 0; x < 32; x++) {
      const sIdx = (y * 32 + x) * 4;
      const r = raw32[sIdx];
      const g = raw32[sIdx + 1];
      const b = raw32[sIdx + 2];
      const a = raw32[sIdx + 3];
      if (a === 0) continue;
      for (let dy = 0; dy < scale; dy++) {
        const rowOff = (y * scale + dy) * outDim;
        for (let dx = 0; dx < scale; dx++) {
          const dIdx = (rowOff + x * scale + dx) * 4;
          scaled[dIdx] = r;
          scaled[dIdx + 1] = g;
          scaled[dIdx + 2] = b;
          scaled[dIdx + 3] = a;
        }
      }
    }
  }
  const imgData = new ImageData(scaled as Uint8ClampedArray<ArrayBuffer>, outDim, outDim);
  ctx.putImageData(imgData, 0, 0);

  // OFFLINE real: ícono clásico de Wi-Fi rojo con símbolo de prohibido encima.
  if (state === "OFFLINE") {
    drawOfflineWifiBadge(ctx, outDim);
  }
}

function drawOfflineWifiBadge(ctx: CanvasRenderingContext2D, dim: number): void {
  const r = Math.max(8, Math.round(dim * 0.22));
  const cx = dim - r - Math.max(2, Math.round(dim * 0.04));
  const cy = r + Math.max(2, Math.round(dim * 0.04));
  ctx.save();
  ctx.imageSmoothingEnabled = true;

  // Fondo circular blanco con borde rojo fuerte (símbolo prohibido)
  ctx.beginPath();
  ctx.arc(cx, cy, r, 0, Math.PI * 2);
  ctx.fillStyle = "#ffffff";
  ctx.fill();
  ctx.lineWidth = Math.max(2, r * 0.2);
  ctx.strokeStyle = "#dc2626";
  ctx.stroke();

  // Arcos Wi-Fi rojos en el centro
  ctx.strokeStyle = "#dc2626";
  ctx.fillStyle = "#dc2626";
  ctx.lineCap = "round";
  ctx.lineWidth = Math.max(1.5, r * 0.14);
  const wy = cy + r * 0.32;
  ctx.beginPath();
  ctx.arc(cx, wy, r * 0.56, Math.PI * 1.22, Math.PI * 1.78);
  ctx.stroke();
  ctx.beginPath();
  ctx.arc(cx, wy, r * 0.32, Math.PI * 1.22, Math.PI * 1.78);
  ctx.stroke();
  ctx.beginPath();
  ctx.arc(cx, wy - r * 0.02, Math.max(1.2, r * 0.1), 0, Math.PI * 2);
  ctx.fill();

  // Barra diagonal de prohibido encima
  const d = r * 0.68;
  ctx.lineWidth = Math.max(2, r * 0.22);
  ctx.strokeStyle = "#dc2626";
  ctx.beginPath();
  ctx.moveTo(cx - d, cy - d);
  ctx.lineTo(cx + d, cy + d);
  ctx.stroke();
  ctx.restore();
}

/**
 * Insignia genérica por id de conector. El CRM del cliente y los conectores propios del realm traen su
 * insignia en la fila (badge_label/bg/fg, desde la política del realm); ver rowBadgeSpec.
 */
export function connectorBadgeSpec(id: string): { label: string; bg: string; fg: string } {
  const slug = id.trim().toLowerCase();
  switch (slug) {
    case "crm": return { label: "CRM", bg: "#64748b", fg: "#fff" };
    case "pedidosya": return { label: "PY", bg: "#e11d48", fg: "#fff" };
    case "rappi": return { label: "RP", bg: "#f97316", fg: "#fff" };
    case "indrive": return { label: "iD", bg: "#16a34a", fg: "#fff" };
    case "alexa": return { label: "AX", bg: "#0284c7", fg: "#fff" };
    default: return { label: "?", bg: "#64748b", fg: "#fff" };
  }
}

/** Insignia de una fila: la que manda el realm si viene; si no, la genérica del conector. */
export function rowBadgeSpec(row: {
  id: string;
  badge_label?: string;
  badge_bg?: string;
  badge_fg?: string;
}): { label: string; bg: string; fg: string } {
  const label = (row.badge_label || "").trim();
  if (!label) return connectorBadgeSpec(row.id);
  return { label, bg: row.badge_bg || "#64748b", fg: row.badge_fg || "#fff" };
}
