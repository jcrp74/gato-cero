// Ventana #corner (112x108) — Mascota arrastrable libremente por toda la pantalla a 8 fps (#6608).
import { ActionAck, callCara, subscribePulse, ViewModel } from "./types";
import { bubbleForState, drawCatOnCanvas, isPurringTick } from "./sprites";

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

  const ctaBtn = document.createElement("button");
  ctaBtn.type = "button";
  ctaBtn.className = "corner-cta";
  ctaBtn.textContent = "¡Vamos!";
  ctaBtn.style.display = "none";
  wrap.appendChild(ctaBtn);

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

    let text = bubbleForState(view.visual_state);
    if (!text && view.visual_state === "FISH") {
      text = "🐟 Te traje algo";
    } else if (!text && view.visual_state === "STORE_CLOSED" && isPurringTick(view.visual_state, tick)) {
      text = "prrr… zZ";
    } else if (!text && isPurringTick(view.visual_state, tick)) {
      text = "prrr…";
    }
    bubble.textContent = text;
    bubble.style.display = text ? "block" : "none";
    ctaBtn.textContent = `¡Vamos a ${view.focus_app_name || "tu app"}!`;
    ctaBtn.style.display = view.needs_human ? "block" : "none";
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

  ctaBtn.addEventListener("click", async (ev) => {
    ev.stopPropagation();
    if (view?.focus_app_id) {
      const ack = await callCara<ActionAck>("FocusExistingTab", view.focus_app_id);
      view = ack.view;
      syncThemeAndLayout();
    }
  });

  return () => {
    window.clearInterval(timerId);
    offPulse();
  };
}
