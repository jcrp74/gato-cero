// G2 (02/12): vista previa en vivo de tamaño y forma en el asistente inicial, sin guardar hasta confirmar.
import { test } from "node:test";
import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { pathToFileURL } from "node:url";
import path from "node:path";

const caraCalls = [];

// Intercepta ./types y ./sprites para correr overlays.ts directo en Node sin bundler ni Wails runtime.
const overlaysPath = path.resolve("frontend/src/overlays.ts");
const mockTypesUrl = "data:text/javascript," + encodeURIComponent(`
export const ActionAck = null, ReportInput = null, ViewModel = null, WizardInput = null;
export async function callCara(method, ...args) {
  globalThis.__caraCalls.push({ method, args });
  return { ok: true, message: "", view: globalThis.__mockView };
}
`);
const mockSpritesUrl = "data:text/javascript," + encodeURIComponent(`
export const COAT_OPTIONS = [{ id: "naranja", label: "Naranja", swatch: "#f59e0b" }];
export const COLLAR_OPTIONS = [{ id: "rojo", label: "Rojo", swatch: "#ef4444" }];
`);

globalThis.__caraCalls = caraCalls;

registerHooks({
  resolve(specifier, context, nextResolve) {
    if (specifier === "./types") return { url: mockTypesUrl, shortCircuit: true };
    if (specifier === "./sprites") return { url: mockSpritesUrl, shortCircuit: true };
    return nextResolve(specifier, context);
  },
});

function createNode(tag) {
  const listeners = new Map();
  const attrs = new Map();
  const node = {
    tagName: tag.toUpperCase(),
    className: "",
    textContent: "",
    type: "",
    title: "",
    value: "",
    style: {},
    children: [],
    set innerHTML(v) {
      if (v === "") this.children = [];
    },
    appendChild(child) {
      this.children.push(child);
      return child;
    },
    append(...items) {
      for (const it of items) this.children.push(it);
    },
    prepend(child) {
      this.children.unshift(child);
    },
    setAttribute(k, v) {
      attrs.set(k, String(v));
    },
    getAttribute(k) {
      return attrs.has(k) ? attrs.get(k) : null;
    },
    addEventListener(ev, fn) {
      if (!listeners.has(ev)) listeners.set(ev, []);
      listeners.get(ev).push(fn);
    },
    click() {
      for (const fn of listeners.get("click") || []) fn();
    },
  };
  return node;
}

function findAll(root, pred, out = []) {
  if (pred(root)) out.push(root);
  for (const ch of root.children || []) findAll(ch, pred, out);
  return out;
}

globalThis.document = {
  createElement: (tag) => createNode(tag),
};

const { renderOverlay, wizardPreviewSpec } = await import(pathToFileURL(overlaysPath).href);

function setupWizard(saved = { cat_size: "medium", house_shape: "rounded_square" }) {
  caraCalls.length = 0;
  const view = {
    cat_name: "Mishi",
    coat: "naranja",
    collar: "rojo",
    house_shape: saved.house_shape,
    cat_size: saved.cat_size,
    presence_mode: "desktop_mascot",
    wizard_completed: true,
    systems: [],
    recent_events: [],
    fish_history: [],
  };
  globalThis.__mockView = view;

  const st = {
    overlay: "wizard",
    repApp: "pedidosya",
    repChip: "no_orders",
    repNote: "",
    repOffline: false,
    repShowJson: false,
    repPreview: "{}",
    wizStep: 3,
    wizName: view.cat_name,
    wizCoat: view.coat,
    wizCollar: view.collar,
    wizHouse: view.house_shape,
    wizSize: view.cat_size,
    wizMascot: true,
  };

  let drawCount = 0;
  let renderAllCount = 0;
  const host = createNode("div");
  const canvas = createNode("canvas");
  const cb = {
    getView: () => view,
    wizardCatCanvas: canvas,
    applyAck: () => {},
    setEditedCatName: () => {},
    renderAll: () => {
      renderAllCount += 1;
      renderOverlay(host, st, cb);
    },
    drawLiveCanvases: () => {
      drawCount += 1;
    },
  };

  renderOverlay(host, st, cb);
  return { host, st, view, getDrawCount: () => drawCount, getRenderAllCount: () => renderAllCount };
}

test("elegir tamaño y forma cambia la vista previa en el acto sin guardar nada", () => {
  const { host, st, view, getDrawCount } = setupWizard();

  const findPreview = () => findAll(host, (n) => n.getAttribute("data-wizard-preview") === "house")[0];
  const findBtn = (label) => findAll(host, (n) => n.tagName === "BUTTON" && n.textContent === label)[0];

  assert.equal(findPreview().getAttribute("data-house-shape"), "rounded_square");
  assert.equal(findPreview().getAttribute("data-cat-size"), "medium");
  assert.equal(findPreview().getAttribute("data-cat-px"), "62");

  // Cambiar tamaño a Grande
  findBtn("Grande").click();
  assert.equal(st.wizSize, "large");
  assert.equal(findPreview().getAttribute("data-cat-size"), "large");
  assert.equal(findPreview().getAttribute("data-cat-px"), "72");
  assert.equal(getDrawCount(), 1);
  assert.equal(caraCalls.length, 0);

  // Cambiar forma a Círculo
  findBtn("Círculo").click();
  assert.equal(st.wizHouse, "circle");
  assert.equal(findPreview().getAttribute("data-house-shape"), "circle");
  assert.equal(findPreview().className, "corner-house shape-circle");
  assert.equal(getDrawCount(), 2);
  assert.equal(caraCalls.length, 0);

  // Cambiar forma a Invisible y tamaño a Pequeño
  findBtn("Invisible").click();
  findBtn("Pequeño").click();
  assert.equal(findPreview().getAttribute("data-house-shape"), "invisible");
  assert.equal(findPreview().className, "corner-house shape-invisible");
  assert.equal(findPreview().getAttribute("data-cat-size"), "small");
  assert.equal(findPreview().getAttribute("data-cat-px"), "52");
  assert.equal(getDrawCount(), 4);
  assert.equal(caraCalls.length, 0);

  // La configuración guardada en view sigue intacta hasta pulsar «¡Empezar con Gato Cero!»
  assert.equal(view.cat_size, "medium");
  assert.equal(view.house_shape, "rounded_square");
});

test("cancelar el asistente deja la configuración anterior intacta sin guardar", () => {
  const { host, st, view, getRenderAllCount } = setupWizard({ cat_size: "small", house_shape: "circle" });
  const findBtn = (label) => findAll(host, (n) => n.tagName === "BUTTON" && n.textContent === label)[0];

  findBtn("Grande").click();
  findBtn("Invisible").click();
  assert.equal(st.wizSize, "large");
  assert.equal(st.wizHouse, "invisible");

  const cancelBtn = findAll(host, (n) => n.getAttribute("data-action") === "cancel-wizard")[0];
  assert.ok(cancelBtn, "debe existir botón de cancelar asistente");
  cancelBtn.click();

  assert.equal(st.overlay, "none");
  assert.equal(st.wizSize, "small");
  assert.equal(st.wizHouse, "circle");
  assert.equal(view.cat_size, "small");
  assert.equal(view.house_shape, "circle");
  assert.equal(caraCalls.length, 0);
  assert.equal(getRenderAllCount(), 1);
});

test("wizardPreviewSpec normaliza tamaños y formas desconocidas", () => {
  assert.deepEqual(wizardPreviewSpec("small", "circle"), {
    sizePx: 52,
    houseShape: "circle",
    houseClass: "corner-house shape-circle",
  });
  assert.deepEqual(wizardPreviewSpec("large", "invisible"), {
    sizePx: 72,
    houseShape: "invisible",
    houseClass: "corner-house shape-invisible",
  });
  assert.deepEqual(wizardPreviewSpec("otra", "otra"), {
    sizePx: 62,
    houseShape: "rounded_square",
    houseClass: "corner-house shape-rounded_square",
  });
});
