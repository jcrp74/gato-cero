// Overlays modulares de #card: Asistente inicial (3 pasos), Reporte manual C4 y Guía rápida.
import { ActionAck, callCara, ReportInput, ViewModel, WizardInput } from "./types";

export type OverlayId = "none" | "report" | "help" | "wizard";

export const COAT_OPTIONS = [
  { id: "naranja", label: "Naranja", swatch: "#f0a35e" },
  { id: "tuxedo", label: "Tuxedo", swatch: "#2f3440" },
  { id: "siames", label: "Siamés", swatch: "#ebdcc8" },
  { id: "gris", label: "Gris", swatch: "#99a4b2" },
  { id: "calico", label: "Calico", swatch: "#e48b42" },
];

export const COLLAR_OPTIONS = [
  { id: "rojo", label: "Rojo", swatch: "#d63b45" },
  { id: "azul", label: "Azul", swatch: "#2b7ad8" },
  { id: "verde", label: "Verde", swatch: "#269b62" },
  { id: "dorado", label: "Dorado", swatch: "#e0a120" },
  { id: "morado", label: "Morado", swatch: "#844bc7" },
];

export function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  className?: string,
  text?: string
): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

export interface OverlayState {
  overlay: OverlayId;
  repApp: string;
  repChip: string;
  repNote: string;
  repOffline: boolean;
  repShowJson: boolean;
  repPreview: string;
  wizStep: number;
  wizName: string;
  wizCoat: string;
  wizCollar: string;
  wizHouse: string;
  wizSize: string;
  wizMascot: boolean;
}

export interface OverlayCallbacks {
  getView: () => ViewModel;
  wizardCatCanvas: HTMLCanvasElement;
  applyAck: (ack: ActionAck, toastOverride?: string) => void;
  setEditedCatName: (name: string) => void;
  renderAll: () => void;
  drawLiveCanvases: () => void;
}

export async function refreshReportPreview(st: OverlayState): Promise<void> {
  const input: ReportInput = {
    app_id: st.repApp,
    chip: st.repChip,
    note: st.repNote,
    simulate_offline: st.repOffline,
  };
  st.repPreview = await callCara<string>("PreviewReportJSON", input);
}

export interface WizardPreviewSpec {
  sizePx: number;
  houseShape: "rounded_square" | "circle" | "invisible";
  houseClass: string;
}

export function wizardPreviewSpec(size: string, house: string): WizardPreviewSpec {
  const sizePx = size === "small" ? 52 : size === "large" ? 72 : 62;
  const houseShape = house === "circle" || house === "invisible" ? house : "rounded_square";
  return { sizePx, houseShape, houseClass: `corner-house shape-${houseShape}` };
}

export function resetWizardDraft(st: OverlayState, view: ViewModel): void {
  st.wizStep = 1;
  st.wizName = view.cat_name || "Mishi";
  st.wizCoat = view.coat || "naranja";
  st.wizCollar = view.collar || "rojo";
  st.wizHouse = view.house_shape || "rounded_square";
  st.wizSize = view.cat_size || "medium";
  st.wizMascot = view.presence_mode === "desktop_mascot";
}

export function renderOverlay(host: HTMLElement, st: OverlayState, cb: OverlayCallbacks): void {
  if (st.overlay === "none") {
    host.style.display = "none";
    host.innerHTML = "";
    return;
  }
  host.style.display = "flex";
  host.innerHTML = "";

  if (st.overlay === "help") {
    host.append(
      el("h2", "headline-title", "Guía rápida de Gato Cero"),
      el(
        "div",
        "info-card headline-sub",
        "• Inicio: estado en vivo del gato, avisos cuando una sesión vence y controles rápidos del día.\n• Enviado: historial transparente de diagnósticos sanitizados (cero datos personales).\n• Ajustes: personaliza nombre, pelaje, collar, casita, tamaño, tema y sonido; puedes arrastrar al gatito libremente por tu escritorio."
      )
    );
    const wizBtn = el("button", "btn-primary", "Volver a abrir el asistente de bienvenida (3 pasos)");
    wizBtn.type = "button";
    wizBtn.addEventListener("click", () => {
      st.wizStep = 1;
      st.overlay = "wizard";
      cb.renderAll();
    });
    const closeHelp = el("button", "btn-secondary", "← Volver al panel");
    closeHelp.type = "button";
    closeHelp.addEventListener("click", () => {
      st.overlay = "none";
      cb.renderAll();
    });
    host.append(wizBtn, closeHelp);
    return;
  }

  if (st.overlay === "report") {
    const topRow = el("div", "row-gap");
    topRow.style.alignItems = "center";
    const backB = el("button", "btn-secondary", "← Volver");
    backB.type = "button";
    backB.addEventListener("click", () => {
      st.overlay = "none";
      cb.renderAll();
    });
    topRow.append(backB, el("h2", "headline-title", "Reportar problema"));
    host.appendChild(topRow);

    host.appendChild(el("div", "field-label", "1. ¿En qué plataforma ocurre?"));
    const appRow = el("div", "seg-row");
    for (const a of [
      { id: "pedidosya", label: "PedidosYa" },
      { id: "rappi", label: "Rappi" },
      { id: "indrive", label: "inDrive" },
      { id: "alexa", label: "Alexa" },
    ]) {
      const b = el("button", `seg-btn${st.repApp === a.id ? " selected" : ""}`, a.label);
      b.type = "button";
      b.addEventListener("click", async () => {
        st.repApp = a.id;
        if (st.repShowJson) await refreshReportPreview(st);
        renderOverlay(host, st, cb);
      });
      appRow.appendChild(b);
    }
    host.appendChild(appRow);

    host.appendChild(el("div", "field-label", "2. ¿Qué notas en pantalla?"));
    const chipGrid = el("div", "chip-grid");
    for (const ch of [
      { id: "no_orders", label: "No entran pedidos" },
      { id: "slow", label: "Va lento" },
      { id: "screen_changed", label: "Cambió la pantalla" },
      { id: "other", label: "Otra cosa" },
    ]) {
      const b = el("button", `chip-pill${st.repChip === ch.id ? " selected" : ""}`, ch.label);
      b.type = "button";
      b.addEventListener("click", async () => {
        st.repChip = ch.id;
        if (st.repShowJson) await refreshReportPreview(st);
        renderOverlay(host, st, cb);
      });
      chipGrid.appendChild(b);
    }
    host.appendChild(chipGrid);

    const noteHead = el("div", "row-gap");
    noteHead.style.justifyContent = "space-between";
    noteHead.style.alignItems = "center";
    noteHead.appendChild(el("div", "field-label", "3. Nota breve (opcional — sanitizada C4)"));
    const micBtn = el("button", "dictate-btn", "🎤 Dictar (Win+H)");
    micBtn.type = "button";
    micBtn.title = "Abre el dictado nativo de Windows 11 sobre este campo";
    noteHead.appendChild(micBtn);
    host.appendChild(noteHead);

    const noteArea = el("textarea", "area-input") as HTMLTextAreaElement;
    noteArea.rows = 3;
    noteArea.placeholder = "Habla con 🎤 o escribe brevemente qué notas en pantalla…";
    noteArea.value = st.repNote;
    noteArea.addEventListener("input", async () => {
      st.repNote = noteArea.value;
      if (st.repShowJson) {
        await refreshReportPreview(st);
        const pre = host.querySelector("pre");
        if (pre) pre.textContent = st.repPreview;
      }
    });
    const micHint = el("div", "headline-sub", "");
    micHint.style.fontSize = "10.5px";
    micHint.style.display = "none";
    micBtn.addEventListener("click", async () => {
      noteArea.focus();
      try {
        const ok = await callCara<boolean>("StartDictation");
        micHint.textContent = ok
          ? "Dictado de Windows abierto: habla ahora (o pulsa Win + H si no aparece)."
          : "Pulsa Win + H en Windows 11 para dictar por voz.";
      } catch {
        micHint.textContent = "Pulsa Win + H en Windows 11 para dictar por voz.";
      }
      micHint.style.display = "block";
    });
    host.append(noteArea, micHint);

    const previewBtn = el(
      "button",
      "btn-secondary",
      st.repShowJson ? "Ocultar vista previa JSON sanitizada" : "Ver JSON exacto que saldrá (C4)"
    );
    previewBtn.type = "button";
    previewBtn.addEventListener("click", async () => {
      st.repShowJson = !st.repShowJson;
      if (st.repShowJson) await refreshReportPreview(st);
      renderOverlay(host, st, cb);
    });
    host.appendChild(previewBtn);

    if (st.repShowJson) {
      host.appendChild(el("pre", "json-pre", st.repPreview));
    }

    const sendBtn = el("button", "btn-primary", "Enviar aviso a soporte técnico");
    sendBtn.type = "button";
    sendBtn.addEventListener("click", async () => {
      const ack = await callCara<ActionAck>("SubmitReport", {
        app_id: st.repApp,
        chip: st.repChip,
        note: st.repNote,
        simulate_offline: st.repOffline,
      });
      st.repNote = "";
      st.overlay = "none";
      cb.applyAck(ack, "Aviso enviado y sanitizado ✓ Soporte ya lo recibió.");
    });
    host.appendChild(sendBtn);

    // Histórico de Pescados / Issues resueltos (últimos 30 días, calificación diferida)
    const view = cb.getView();
    const fishHist = view.fish_history || [];
    const fishDet = document.createElement("details");
    fishDet.className = "collapse-card";
    if (fishHist.some((f) => f.feedback === "pending")) fishDet.open = true;
    const fishSum = document.createElement("summary");
    fishSum.textContent = `🐟 Soluciones y novedades (30 días · ${fishHist.length})`;
    fishDet.appendChild(fishSum);
    const fishBody = el("div", "collapse-body");
    if (fishHist.length === 0) {
      fishBody.appendChild(el("div", "headline-sub", "Cuando soporte despliegue mejoras verificadas aparecerán aquí durante 30 días para que las califiques tras probarlas."));
    } else {
      for (const fh of fishHist) {
        const item = el("div", "fish-hist-item");
        const statusText =
          fh.feedback === "helpful"
            ? "Funcionó ✓"
            : fh.feedback === "still_broken"
              ? "Reabierto"
              : "Sin calificar";
        const statusCls =
          fh.feedback === "helpful"
            ? "st-ALL_CLEAR"
            : fh.feedback === "still_broken"
              ? "st-HUNTING"
              : "st-PROWLING";
        const head = el("div", "row-gap");
        head.style.justifyContent = "space-between";
        head.append(el("div", "sys-name", fh.title), el("span", `sys-pill ${statusCls}`, statusText));
        item.append(head, el("div", "headline-sub", fh.body_es));
        if (fh.feedback === "pending") {
          const rateRow = el("div", "row-gap");
          const okBtn = el("button", "btn-ok", "👍 Funcionó");
          okBtn.type = "button";
          okBtn.addEventListener("click", async () => {
            const ack = await callCara<ActionAck>("FeedbackFish", fh.notice_id, fh.issue_id, true, "");
            cb.applyAck(ack, "¡Gracias! Mejora confirmada ✓");
          });
          const koBtn = el("button", "btn-ko", "👎 Sigue igual");
          koBtn.type = "button";
          koBtn.addEventListener("click", async () => {
            const ack = await callCara<ActionAck>("FeedbackFish", fh.notice_id, fh.issue_id, false, "El cliente indicó que el problema continúa tras probarlo");
            cb.applyAck(ack, "Reabrimos el caso para soporte.");
          });
          rateRow.append(okBtn, koBtn);
          item.appendChild(rateRow);
        }
        fishBody.appendChild(item);
      }
    }
    fishDet.appendChild(fishBody);
    host.appendChild(fishDet);

    // Logs técnicos sanitizados (antes pestaña Enviado, ahora dentro de Reportar)
    const logs = view.recent_events || [];
    const logsDet = document.createElement("details");
    logsDet.className = "collapse-card";
    const logsSum = document.createElement("summary");
    logsSum.textContent = `📋 Actividad enviada (${logs.length})`;
    logsDet.appendChild(logsSum);
    const logsBody = el("div", "collapse-body");
    if (logs.length === 0) {
      logsBody.appendChild(el("div", "headline-sub", "Todavía no se ha enviado ningún reporte técnico."));
    } else {
      for (const ev of logs.slice(0, 15)) {
        const evDet = document.createElement("details");
        evDet.className = "log-mini";
        const evSum = document.createElement("summary");
        evSum.textContent = `${ev.delivered ? "✓" : "⏳"} ${ev.summary}`;
        evDet.append(evSum, el("pre", "json-pre", ev.json_preview));
        logsBody.appendChild(evDet);
      }
    }
    logsDet.appendChild(logsBody);
    host.appendChild(logsDet);
    return;
  }

  // Wizard de bienvenida de 3 pasos
  const wizTop = el("div", "row-gap");
  wizTop.style.justifyContent = "space-between";
  wizTop.style.alignItems = "center";
  wizTop.appendChild(el("div", "c3-tag", `Paso ${st.wizStep} de 3 · Configuración inicial`));
  const cancelBtn = el("button", "hdr-icon-btn", "✕");
  cancelBtn.type = "button";
  cancelBtn.title = "Cancelar asistente sin guardar cambios";
  cancelBtn.setAttribute("data-action", "cancel-wizard");
  cancelBtn.addEventListener("click", () => {
    resetWizardDraft(st, cb.getView());
    st.overlay = "none";
    cb.renderAll();
  });
  wizTop.appendChild(cancelBtn);
  host.appendChild(wizTop);

  const previewSpec = wizardPreviewSpec(st.wizSize, st.wizHouse);
  const stage = el("div", "demo-preview");
  stage.style.justifyContent = "center";
  stage.style.flexDirection = "column";
  const housePreview = el("div", previewSpec.houseClass);
  housePreview.style.cursor = "default";
  housePreview.setAttribute("data-wizard-preview", "house");
  housePreview.setAttribute("data-house-shape", previewSpec.houseShape);
  housePreview.setAttribute("data-cat-size", st.wizSize);
  housePreview.setAttribute("data-cat-px", String(previewSpec.sizePx));
  housePreview.appendChild(cb.wizardCatCanvas);
  stage.appendChild(housePreview);
  host.appendChild(stage);

  if (st.wizStep === 1) {
    host.append(
      el("h2", "headline-title", "Bienvenido a Gato Cero"),
      el(
        "p",
        "headline-sub",
        "Tu compañero cazabugs vigila tus conectores (PedidosYa, Rappi, inDrive, Alexa) y tu plataforma en segundo plano sin tocar ni navegar tus portales. Solo te avisa si vence una sesión o cuando llega una mejora verificada."
      )
    );
    const next1 = el("button", "btn-primary", "Personalizar mi gato →");
    next1.type = "button";
    next1.addEventListener("click", () => {
      st.wizStep = 2;
      renderOverlay(host, st, cb);
      cb.drawLiveCanvases();
    });
    host.appendChild(next1);
  } else if (st.wizStep === 2) {
    host.appendChild(el("div", "field-label", "Nombre de tu gato"));
    const inp = el("input", "text-input") as HTMLInputElement;
    inp.value = st.wizName;
    inp.addEventListener("input", () => {
      st.wizName = inp.value;
    });
    host.appendChild(inp);

    host.appendChild(el("div", "field-label", "Pelaje"));
    const cg = el("div", "swatch-grid");
    for (const c of COAT_OPTIONS) {
      const b = el("button", `swatch-btn${st.wizCoat === c.id ? " selected" : ""}`, c.label);
      b.type = "button";
      const d = el("span", "swatch-dot");
      d.style.background = c.swatch;
      b.prepend(d);
      b.addEventListener("click", () => {
        st.wizCoat = c.id;
        renderOverlay(host, st, cb);
        cb.drawLiveCanvases();
      });
      cg.appendChild(b);
    }
    host.appendChild(cg);

    host.appendChild(el("div", "field-label", "Collar"));
    const lg = el("div", "swatch-grid");
    for (const c of COLLAR_OPTIONS) {
      const b = el("button", `swatch-btn${st.wizCollar === c.id ? " selected" : ""}`, c.label);
      b.type = "button";
      const d = el("span", "swatch-dot");
      d.style.background = c.swatch;
      b.prepend(d);
      b.addEventListener("click", () => {
        st.wizCollar = c.id;
        renderOverlay(host, st, cb);
        cb.drawLiveCanvases();
      });
      lg.appendChild(b);
    }
    host.appendChild(lg);

    const nav = el("div", "row-gap");
    const back2 = el("button", "btn-secondary", "← Atrás");
    back2.type = "button";
    back2.addEventListener("click", () => {
      st.wizStep = 1;
      renderOverlay(host, st, cb);
      cb.drawLiveCanvases();
    });
    const next2 = el("button", "btn-primary", "Siguiente →");
    next2.type = "button";
    next2.style.flex = "1";
    next2.addEventListener("click", () => {
      st.wizStep = 3;
      renderOverlay(host, st, cb);
      cb.drawLiveCanvases();
    });
    nav.append(back2, next2);
    host.appendChild(nav);
  } else {
    host.appendChild(el("div", "field-label", "¿Dónde prefieres ver a tu gato?"));
    const mRow = el("div", "seg-row");
    for (const m of [
      { ok: true, label: "Mascota arrastrable" },
      { ok: false, label: "Solo en bandeja" },
    ]) {
      const b = el("button", `seg-btn${st.wizMascot === m.ok ? " selected" : ""}`, m.label);
      b.type = "button";
      b.addEventListener("click", () => {
        st.wizMascot = m.ok;
        renderOverlay(host, st, cb);
      });
      mRow.appendChild(b);
    }
    host.appendChild(mRow);

    host.appendChild(el("div", "field-label", "Tamaño del gato"));
    const szRow = el("div", "seg-row");
    for (const sz of [
      { id: "small", label: "Pequeño" },
      { id: "medium", label: "Mediano" },
      { id: "large", label: "Grande" },
    ]) {
      const b = el("button", `seg-btn${st.wizSize === sz.id ? " selected" : ""}`, sz.label);
      b.type = "button";
      b.addEventListener("click", () => {
        st.wizSize = sz.id;
        renderOverlay(host, st, cb);
        cb.drawLiveCanvases();
      });
      szRow.appendChild(b);
    }
    host.appendChild(szRow);

    host.appendChild(el("div", "field-label", "Forma de su casita"));
    const hRow = el("div", "seg-row");
    for (const h of [
      { id: "rounded_square", label: "Cuadrado" },
      { id: "circle", label: "Círculo" },
      { id: "invisible", label: "Invisible" },
    ]) {
      const b = el("button", `seg-btn${st.wizHouse === h.id ? " selected" : ""}`, h.label);
      b.type = "button";
      b.addEventListener("click", () => {
        st.wizHouse = h.id;
        renderOverlay(host, st, cb);
        cb.drawLiveCanvases();
      });
      hRow.appendChild(b);
    }
    host.appendChild(hRow);

    // Sección extensible de funciones/permisos del sistema (hoy: Dictado Win+H; futuro: Phone Link, etc.)
    const capsCard = el("div", "wizard-caps-card");
    capsCard.appendChild(el("div", "field-label", "Funciones automáticas de Windows"));
    const voiceRow = el("div", "row-gap");
    voiceRow.style.justifyContent = "space-between";
    voiceRow.style.alignItems = "center";
    const voiceInfo = el("div");
    voiceInfo.append(
      el("div", "sys-name", "🎤 Dictado por voz (Win + H)"),
      el("div", "headline-sub", "Para dictar reportes rápidos sin escribir.")
    );
    const testVoiceBtn = el("button", "btn-secondary", "Probar");
    testVoiceBtn.type = "button";
    testVoiceBtn.addEventListener("click", async () => {
      try {
        await callCara<boolean>("StartDictation");
      } catch {
        // fallback silencioso
      }
    });
    voiceRow.append(voiceInfo, testVoiceBtn);
    capsCard.appendChild(voiceRow);
    host.appendChild(capsCard);

    // Bloque tipográfico protagonista (sin apariencia de píldora/botón)
    const heroSlogan = el("div", "wizard-hero-slogan");
    heroSlogan.append(
      el("div", "slogan-line", "Bugs → cero complicación."),
      el("div", "slogan-line accent", "No-bugs → cero notificaciones.")
    );
    host.appendChild(heroSlogan);

    const nav = el("div", "row-gap");
    const back3 = el("button", "btn-secondary", "← Atrás");
    back3.type = "button";
    back3.addEventListener("click", () => {
      st.wizStep = 2;
      renderOverlay(host, st, cb);
      cb.drawLiveCanvases();
    });
    const finish = el("button", "btn-primary", "¡Empezar con Gato Cero! ✓");
    finish.type = "button";
    finish.style.flex = "1";
    finish.addEventListener("click", async () => {
      const payload: WizardInput = {
        cat_name: st.wizName.trim() || "Mishi",
        coat: st.wizCoat,
        collar: st.wizCollar,
        house_shape: st.wizHouse,
        cat_size: st.wizSize,
        mascot_active: st.wizMascot,
      };
      cb.setEditedCatName(payload.cat_name);
      const ack = await callCara<ActionAck>("CompleteWizard", payload);
      st.overlay = "none";
      cb.applyAck(ack, `¡Listo! ${payload.cat_name} ya está cuidando tu estación.`);
    });
    nav.append(back3, finish);
    host.appendChild(nav);
  }
}
