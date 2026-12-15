// Coordinador modular de la ventana #card (408x644) — Wails v3.1.0.
// Cumple #6587 (structs planos), #6608 (target explícito), #6619 (< 4 KB) y cero fetch externo.
import { ActionAck, callCara, hideCurrentWindow, StyleInput, subscribePulse, ViewModel } from "./types";
import { bubbleForState, drawCatOnCanvas, isPurringTick, huntingBubbleActive } from "./sprites";
import { el, OverlayState, refreshReportPreview, renderOverlay, wizardPreviewSpec } from "./overlays";
import {
  DEMO_SCENES,
  renderDemoTab,
  renderHomeTab,
  renderSentTab,
  renderSettingsTab,
  TabId,
  TabsContext,
} from "./tabs";

function effectiveDark(theme: string): boolean {
  if (theme === "dark") return true;
  if (theme === "light") return false;
  return window.matchMedia?.("(prefers-color-scheme: dark)").matches ?? false;
}

function makeEarSVG(side: "left" | "right"): SVGSVGElement {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", "0 0 32 16");
  svg.setAttribute("class", `card-ear ${side}`);
  const fill = document.createElementNS(ns, "path");
  fill.setAttribute("d", "M 1 16 Q 6 3.2 14 1.3 Q 16 0.7 18 1.3 Q 26 3.2 31 16 Z");
  fill.setAttribute("fill", "var(--bg-surface)");
  const stroke = document.createElementNS(ns, "path");
  stroke.setAttribute("d", "M 1 15.5 Q 6 3.2 14 1.3 Q 16 0.7 18 1.3 Q 26 3.2 31 15.5");
  stroke.setAttribute("fill", "none");
  stroke.setAttribute("stroke", "var(--border-col)");
  stroke.setAttribute("stroke-width", "1.2");
  const inner = document.createElementNS(ns, "path");
  inner.setAttribute("d", "M 8.5 14 Q 12 6.5 15 4.8 Q 16 4.3 17 4.8 Q 20 6.5 23.5 14 Z");
  inner.setAttribute("fill", "rgba(243, 160, 173, 0.45)");
  svg.append(fill, stroke, inner);
  return svg;
}

export async function mountCard(root: HTMLElement): Promise<() => void> {
  root.innerHTML = "";

  let view: ViewModel = await callCara<ViewModel>("GetViewModel");
  let activeTab: TabId = "home";
  let pauseDrawerOpen = false;
  let storePrompt: { appId: string; mode: "close" | "open"; duration: string } | null = null;
  let activeDemoScene = "healthy_reset";
  let demoTourTimer: number | null = null;
  const expandedSent = new Set<string>();
  let copiedEventId = "";
  let toastTimer: number | null = null;
  let tick = 0;
  let editedCatName = view.cat_name;

  const overlayState: OverlayState = {
    overlay: view.wizard_completed ? "none" : "wizard",
    repApp: "pedidosya",
    repChip: "no_orders",
    repNote: "",
    repOffline: false,
    repShowJson: false,
    repPreview: "{}",
    wizStep: 1,
    wizName: view.cat_name || "Mishi",
    wizCoat: view.coat || "naranja",
    wizCollar: view.collar || "rojo",
    wizHouse: view.house_shape || "rounded_square",
    wizSize: view.cat_size || "medium",
    wizMascot: true,
  };

  const outer = el("div", "card-outer");
  const earsRow = el("div", "card-ears-row");
  earsRow.append(makeEarSVG("left"), makeEarSVG("right"));
  outer.appendChild(earsRow);

  const frame = el("div", "card-frame mask-cat_ears");
  outer.appendChild(frame);

  const header = el("div", "card-header");
  const avatarBox = el("div", "header-avatar-box");
  const headerAvatarCanvas = document.createElement("canvas");
  avatarBox.appendChild(headerAvatarCanvas);

  const titleCol = el("div", "header-title-col");
  const catNameEl = el("div", "header-cat-name");
  const stationEl = el("div", "header-station");
  titleCol.append(catNameEl, stationEl);

  const hdrActions = el("div", "header-actions");
  const btnReport = el("button", "hdr-report-btn", "▲ Reportar");
  btnReport.type = "button";
  const btnHelp = el("button", "hdr-icon-btn", "?");
  btnHelp.type = "button";
  btnHelp.title = "Guía rápida y asistente";
  const btnResetPos = el("button", "hdr-icon-btn", "⌂");
  btnResetPos.type = "button";
  btnResetPos.title = "Restaurar posición por defecto";
  const btnClose = el("button", "hdr-icon-btn", "✕");
  btnClose.type = "button";
  btnClose.title = "Ocultar ventana (sigue activo en bandeja)";
  hdrActions.append(btnReport, btnHelp, btnResetPos, btnClose);
  header.append(avatarBox, titleCol, hdrActions);
  frame.appendChild(header);

  const tabBar = el("div", "tab-bar");
  const tabScroll = el("div", "tab-scroll");
  const overlayHost = el("div", "card-overlay");
  overlayHost.style.display = "none";
  const toastEl = el("div", "toast-bar");
  toastEl.style.display = "none";
  frame.append(tabBar, tabScroll, overlayHost, toastEl);
  root.appendChild(outer);

  const stageCatCanvas = document.createElement("canvas");
  const demoCatCanvas = document.createElement("canvas");
  const wizardCatCanvas = document.createElement("canvas");
  let stageBubbleEl: HTMLDivElement | null = null;
  let stageAmbientEl: HTMLDivElement | null = null;

  const showToast = (msg: string) => {
    if (!msg) return;
    toastEl.textContent = msg;
    toastEl.style.display = "block";
    if (toastTimer) window.clearTimeout(toastTimer);
    toastTimer = window.setTimeout(() => {
      toastEl.style.display = "none";
    }, 3400);
  };

  const stopDemoTour = () => {
    if (demoTourTimer !== null) {
      window.clearInterval(demoTourTimer);
      demoTourTimer = null;
    }
  };

  const applyAck = (ack: ActionAck, toastOverride?: string) => {
    view = ack.view;
    if (toastOverride) showToast(toastOverride);
    else if (view.toast_text) showToast(view.toast_text);
    renderAll();
  };

  const buildStylePayload = (patch: Partial<StyleInput>): StyleInput => ({
    cat_name: view.cat_name,
    presence_mode: view.presence_mode,
    coat: view.coat,
    collar: view.collar,
    house_shape: view.house_shape,
    cat_size: view.cat_size,
    panel_mask: view.panel_mask,
    theme: view.theme,
    sound_enabled: view.sound_enabled,
    peak_hours_respect: view.peak_hours_respect ?? true,
    ...patch,
  });

  const drawLiveCanvases = () => {
    const coat = overlayState.overlay === "wizard" ? overlayState.wizCoat : view.coat || "naranja";
    const collar = overlayState.overlay === "wizard" ? overlayState.wizCollar : view.collar || "rojo";
    drawCatOnCanvas(headerAvatarCanvas, "ALL_CLEAR", view.coat || "naranja", view.collar || "rojo", 0, 28);

    if (overlayState.overlay === "wizard") {
      const { sizePx } = wizardPreviewSpec(overlayState.wizSize, overlayState.wizHouse);
      drawCatOnCanvas(wizardCatCanvas, "ALL_CLEAR", coat, collar, tick, sizePx);
      return;
    }
    if (activeTab === "home") {
      drawCatOnCanvas(stageCatCanvas, view.visual_state, coat, collar, tick, 96);
      if (stageBubbleEl) {
        const b = view.visual_state === "HUNTING" && !huntingBubbleActive(view, Date.now()) ? "" : bubbleForState(view.visual_state);
        stageBubbleEl.textContent = b;
        stageBubbleEl.style.display = b ? "block" : "none";
      }
      if (stageAmbientEl) {
        if (view.visual_state === "STORE_CLOSED" && isPurringTick(view.visual_state, tick)) {
          stageAmbientEl.textContent = "prrr… zZ";
          stageAmbientEl.style.display = "block";
        } else if (view.visual_state === "OFFLINE") {
          stageAmbientEl.textContent = "Sin internet";
          stageAmbientEl.style.display = "block";
        } else if (isPurringTick(view.visual_state, tick)) {
          stageAmbientEl.textContent = "prrr…";
          stageAmbientEl.style.display = "block";
        } else {
          stageAmbientEl.style.display = "none";
        }
      }
    } else if (activeTab === "demo") {
      drawCatOnCanvas(demoCatCanvas, view.visual_state, coat, collar, tick, 64);
    }
  };

  const tabsCtx: TabsContext = {
    getView: () => view,
    stageCatCanvas,
    demoCatCanvas,
    setStageRefs: (b, a) => {
      stageBubbleEl = b;
      stageAmbientEl = a;
    },
    get pauseDrawerOpen() {
      return pauseDrawerOpen;
    },
    setPauseDrawerOpen: (v) => {
      pauseDrawerOpen = v;
      if (!v) storePrompt = null;
    },
    get storePrompt() {
      return storePrompt;
    },
    setStorePrompt: (p) => {
      storePrompt = p;
    },
    expandedSent,
    get copiedEventId() {
      return copiedEventId;
    },
    setCopiedEventId: (id) => {
      copiedEventId = id;
    },
    get editedCatName() {
      return editedCatName;
    },
    setEditedCatName: (name) => {
      editedCatName = name;
    },
    get activeDemoScene() {
      return activeDemoScene;
    },
    setActiveDemoScene: (id) => {
      activeDemoScene = id;
    },
    isTourRunning: () => demoTourTimer !== null,
    toggleDemoTour: async () => {
      if (demoTourTimer !== null) {
        stopDemoTour();
        renderAll();
        return;
      }
      let idx = 0;
      const stepTour = async () => {
        const sc = DEMO_SCENES[idx % DEMO_SCENES.length];
        idx += 1;
        activeDemoScene = sc.id;
        const ack = await callCara<ActionAck>("TriggerDemoScene", sc.id);
        applyAck(ack);
      };
      await stepTour();
      demoTourTimer = window.setInterval(() => {
        void stepTour();
      }, 2400);
      renderAll();
    },
    stopDemoTour,
    buildStylePayload,
    openWizardFromSettings: async () => {
      await callCara<ActionAck>("ReopenWizard");
      overlayState.wizStep = 1;
      overlayState.wizName = view.cat_name || "Mishi";
      overlayState.wizCoat = view.coat || "naranja";
      overlayState.wizCollar = view.collar || "rojo";
      overlayState.wizHouse = view.house_shape || "rounded_square";
      overlayState.wizSize = view.cat_size || "medium";
      overlayState.wizMascot = view.presence_mode === "desktop_mascot";
      overlayState.overlay = "wizard";
      renderAll();
    },
    applyAck,
    renderAll: () => renderAll(),
  };

  const renderTabsBar = () => {
    tabBar.innerHTML = "";
    const defs: { id: TabId; label: string }[] = [
      { id: "home", label: "Inicio" },
      { id: "settings", label: "Ajustes" },
    ];
    if (view.demo_mode) defs.push({ id: "demo", label: "Demo" });
    else if (activeTab === "demo") activeTab = "home";

    for (const d of defs) {
      const b = el("button", `tab-btn${activeTab === d.id ? " active" : ""}`, d.label);
      b.type = "button";
      b.addEventListener("click", () => {
        activeTab = d.id;
        overlayState.overlay = "none";
        renderAll();
      });
      tabBar.appendChild(b);
    }
  };

  function renderAll(): void {
    document.documentElement.setAttribute("data-theme", effectiveDark(view.theme) ? "dark" : "light");
    const showEars = (view.panel_mask || "cat_ears") === "cat_ears";
    earsRow.style.display = showEars ? "block" : "none";
    outer.className = showEars ? "card-outer" : "card-outer no-ears";
    frame.className = `card-frame mask-${view.panel_mask || "cat_ears"}`;
    catNameEl.textContent = view.cat_name || "Mishi";
    stationEl.textContent = `Estación · ${view.node_label || "Gato Cero"}`;

    renderTabsBar();
    tabScroll.innerHTML = "";
    if (activeTab === "home") renderHomeTab(tabScroll, tabsCtx);
    else if (activeTab === "sent") renderSentTab(tabScroll, tabsCtx);
    else if (activeTab === "settings") renderSettingsTab(tabScroll, tabsCtx);
    else if (activeTab === "demo") renderDemoTab(tabScroll, tabsCtx);

    renderOverlay(overlayHost, overlayState, {
      getView: () => view,
      wizardCatCanvas,
      applyAck,
      setEditedCatName: (n) => {
        editedCatName = n;
      },
      renderAll,
      drawLiveCanvases,
    });
    drawLiveCanvases();
  }

  btnReport.addEventListener("click", async () => {
    overlayState.overlay = overlayState.overlay === "report" ? "none" : "report";
    if (overlayState.overlay === "report" && overlayState.repShowJson) {
      await refreshReportPreview(overlayState);
    }
    renderAll();
  });
  btnHelp.addEventListener("click", () => {
    overlayState.overlay = overlayState.overlay === "help" ? "none" : "help";
    renderAll();
  });
  btnResetPos.addEventListener("click", async () => {
    const ack = await callCara<ActionAck>("ResetPositions");
    applyAck(ack, "Posición de ventanas restaurada.");
  });
  btnClose.addEventListener("click", async () => {
    try {
      await callCara<ActionAck>("HideCard");
    } catch {
      await hideCurrentWindow();
    }
  });

  renderAll();

  const animTimer = window.setInterval(() => {
    tick += 1;
    drawLiveCanvases();
  }, 125);

  const offPulse = subscribePulse("card", async () => {
    const activeEl = document.activeElement;
    const isTyping = activeEl instanceof HTMLInputElement || activeEl instanceof HTMLTextAreaElement;
    try {
      const fresh = await callCara<ViewModel>("GetViewModel");
      const changed =
        fresh.visual_state !== view.visual_state ||
        fresh.headline_es !== view.headline_es ||
        fresh.store_closed_today !== view.store_closed_today ||
        fresh.paused_connectors_count !== view.paused_connectors_count ||
        fresh.has_active_notice !== view.has_active_notice ||
        fresh.notice_id !== view.notice_id ||
        fresh.pending_update_version !== view.pending_update_version ||
        fresh.deferred_notices_count !== view.deferred_notices_count ||
        fresh.quiet_hours_active !== view.quiet_hours_active ||
        fresh.presence_mode !== view.presence_mode ||
        fresh.coat !== view.coat ||
        fresh.collar !== view.collar ||
        fresh.theme !== view.theme ||
        fresh.recent_events.length !== view.recent_events.length;
      view = fresh;
      if (!isTyping && changed) renderAll();
    } catch {
      // Ignorar fallos transitorios
    }
  });

  return () => {
    stopDemoTour();
    window.clearInterval(animTimer);
    offPulse();
  };
}
