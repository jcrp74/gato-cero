// Ventana #corner (112x108) — Mascota arrastrable libremente por toda la pantalla a 8 fps (#6608).
import { ActionAck, callCara, subscribePulse, ViewModel } from "./types";
import { bubbleForState, drawCatOnCanvas, huntingBubbleActive, isPurringTick } from "./sprites";

// Ícono rojo de «sin internet» para el globo (en lugar del «zZ» de dormir).
const OFFLINE_ICON_SVG =
  '<svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true" focusable="false">' +
  '<path d="M2 8.5a15 15 0 0 1 20 0M5.5 12a10 10 0 0 1 13 0M9 15.5a5 5 0 0 1 6 0" fill="none" stroke="#dc2626" stroke-width="2.2" stroke-linecap="round"/>' +
  '<circle cx="12" cy="19" r="1.6" fill="#dc2626"/>' +
  '<path d="M3 3l18 18" stroke="#dc2626" stroke-width="2.4" stroke-linecap="round"/></svg>';

function effectiveDark(theme: string): boolean {
  if (theme === "dark") return true;
  if (theme === "light") return false;
  return window.matchMedia?.("(prefers-color-scheme: dark)").matches ?? false;
}

function dotColorForState(state: string): string {
  switch (state) {
    case "NEEDS_YOU": return "#ef4444";
    case "HUNTING": return "#f97316";
    case "PROWLING": return "#f59e0b";
    case "STORE_CLOSED": return "#6366f1";
    case "OFFLINE": return "#dc2626";
    case "FISH": return "#06b6d4";
    default: return "#22c55e";
  }
}

export async function mountCorner(root: HTMLElement): Promise<() => void> {
  root.innerHTML = "";
  const wrap = document.createElement("div");
  wrap.className = "corner-root";

  const house = document.createElement("div");
  house.className = "corner-house shape-rounded_square state-ALL_CLEAR";
  house.title = "Clic para abrir · Arrastra para mover por tu pantalla";

  const dot = document.createElement("div");
  dot.className = "corner-dot";
  house.appendChild(dot);

  const catCanvas = document.createElement("canvas");
  catCanvas.className = "corner-cat-canvas";
  house.appendChild(catCanvas);

  const bubble = document.createElement("div");
  bubble.className = "corner-bubble";
  bubble.style.display = "none";
  wrap.appendChild(bubble);

  wrap.appendChild(house);
  root.appendChild(wrap);

  let view: ViewModel | null = null;
  let tick = 0;
  let dragging = false;

  const syncThemeAndLayout = () => {
    if (!view) return;
    document.documentElement.setAttribute("data-theme", effectiveDark(view.theme) ? "dark" : "light");

    const shape = view.house_shape === "circle" || view.house_shape === "invisible"
      ? view.house_shape
      : "rounded_square";
    house.className = `corner-house shape-${shape} state-${view.visual_state}${dragging ? " dragging" : ""}`;
    house.title = `${view.cat_name || "Gato Cero"} · ${view.headline_es || "Todo al día"} (clic o arrastra)`;

    dot.style.backgroundColor = dotColorForState(view.visual_state);
    dot.style.display = shape === "invisible" ? "none" : "block";

    const sizePx = view.cat_size === "small" ? 56 : view.cat_size === "large" ? 80 : 68;
    drawCatOnCanvas(catCanvas, view.visual_state, view.coat || "naranja", view.collar || "rojo", tick, sizePx);

    // Sin internet: ícono rojo en el globo. Te necesita y Te traje algo: la explicación sale en la tarjeta, después del clic.
    if (view.visual_state === "OFFLINE") {
      bubble.innerHTML = OFFLINE_ICON_SVG;
      bubble.className = "corner-bubble corner-bubble-icon";
      bubble.title = "Sin internet";
      bubble.style.display = "block";
      return;
    }
    bubble.className = "corner-bubble";
    bubble.removeAttribute("title");
    let text = bubbleForState(view.visual_state);
    if (view.visual_state === "HUNTING" && !huntingBubbleActive(view, Date.now())) {
      text = "";
    } else if (!text && view.visual_state === "STORE_CLOSED" && isPurringTick(view.visual_state, tick)) {
      text = "prrr… zZ";
    } else if (!text && isPurringTick(view.visual_state, tick)) {
      text = "prrr…";
    }
    bubble.textContent = text;
    bubble.style.display = text ? "block" : "none";
  };

  try {
    view = await callCara<ViewModel>("GetViewModel");
    syncThemeAndLayout();
  } catch {
    // El pulso siguiente sincronizará al iniciar.
  }

  const timerId = window.setInterval(() => {
    tick += 1;
    syncThemeAndLayout();
  }, 125);

  const offPulse = subscribePulse("corner", async () => {
    try {
      view = await callCara<ViewModel>("GetViewModel");
      syncThemeAndLayout();
    } catch {
      // Ignorar fallos transitorios de IPC
    }
  });

  // Arrastre libre por pantalla vs clic limpio (< 5 px)
  let pointerActive = false;
  let startScreenX = 0;
  let startScreenY = 0;
  let originX = 0;
  let originY = 0;
  let movedEnough = false;
  let rafPending = false;
  let nextX = 0;
  let nextY = 0;

  house.addEventListener("pointerdown", (ev: PointerEvent) => {
    if (ev.button !== 0) return;
    pointerActive = true;
    movedEnough = false;
    startScreenX = ev.screenX;
    startScreenY = ev.screenY;
    originX = view?.has_custom_corner ? view.corner_x : window.screenX;
    originY = view?.has_custom_corner ? view.corner_y : window.screenY;
    nextX = originX;
    nextY = originY;
    house.setPointerCapture(ev.pointerId);
  });

  house.addEventListener("pointermove", (ev: PointerEvent) => {
    if (!pointerActive) return;
    const dx = ev.screenX - startScreenX;
    const dy = ev.screenY - startScreenY;
    if (!movedEnough && Math.hypot(dx, dy) >= 5) {
      movedEnough = true;
      dragging = true;
      house.classList.add("dragging");
    }
    if (!movedEnough) return;
    nextX = Math.max(0, Math.round(originX + dx));
    nextY = Math.max(0, Math.round(originY + dy));
    if (!rafPending) {
      rafPending = true;
      window.requestAnimationFrame(() => {
        rafPending = false;
        if (pointerActive && movedEnough) {
          void callCara<ActionAck>("MoveCorner", nextX, nextY);
        }
      });
    }
  });

  const endDrag = async (ev: PointerEvent, cancelled: boolean) => {
    if (!pointerActive) return;
    pointerActive = false;
    dragging = false;
    house.classList.remove("dragging");
    if (house.hasPointerCapture(ev.pointerId)) {
      house.releasePointerCapture(ev.pointerId);
    }
    if (cancelled) return;
    if (movedEnough) {
      const ack = await callCara<ActionAck>("SaveCornerPosition", nextX, nextY);
      view = ack.view;
      syncThemeAndLayout();
    } else {
      await callCara<ActionAck>("ToggleCard");
    }
  };

  house.addEventListener("pointerup", (ev) => {
    void endDrag(ev, false);
  });
  house.addEventListener("pointercancel", (ev) => {
    void endDrag(ev, true);
  });

  return () => {
    window.clearInterval(timerId);
    offPulse();
  };
}
