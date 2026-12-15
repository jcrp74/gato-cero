// Pestañas modulares de #card: Inicio, Enviado (sin desborde CSS), Ajustes y Demo.
import { ActionAck, callCara, StyleInput, SystemRow, ViewModel } from "./types";
import { rowBadgeSpec } from "./sprites";
import { COAT_OPTIONS, COLLAR_OPTIONS, el } from "./overlays";

export type TabId = "home" | "sent" | "settings" | "demo";

export const DEMO_SCENES = [
  { id: "healthy_reset", title: "Todos los latidos saludables (ALL_CLEAR)", sub: "Reposo tranquilo, parpadeo lento y ronroneo" },
  { id: "recovering", title: "Atento / Agazapado (PROWLING)", sub: "Incertidumbre / No-Bug pasivo → 0 ruido ni alertas" },
  { id: "worker_asleep", title: "Worker dormido (No-Bug)", sub: "Control negativo MV3 en reposo → 0 alertas" },
  { id: "network_flap_short_15s", title: "Microcorte 15 s (No-Bug)", sub: "Corte breve < 20 s absorbido → 0 alertas" },
  { id: "store_closed", title: "Tienda cerrada (STORE_CLOSED)", sub: "Durmiendo a color y ronroneando, 0 alertas" },
  { id: "capture_rot", title: "Error encontrado (HUNTING)", sub: "Servicio afectado · recopilación C4 para desarrolladores" },
  { id: "auth_wall", title: "Sesión vencida (NEEDS_YOU)", sub: "Maúlla suave + «Vamos a …!» (C3: 0 navegaciones)" },
  { id: "network_flap_long_5m", title: "Sin internet 5 min (OFFLINE)", sub: "Durmiendo a color sin ronroneo + ícono Wi-Fi rojo" },
  { id: "deploy_verified_fish", title: "Te traje algo (FISH 🐟)", sub: "Solución = Novedad → se guarda 30 días para calificar tras probar" },
];

export interface StorePromptState {
  appId: string;
  mode: "close" | "open";
  duration: string;
}

export interface TabsContext {
  getView: () => ViewModel;
  stageCatCanvas: HTMLCanvasElement;
  demoCatCanvas: HTMLCanvasElement;
  setStageRefs: (bubble: HTMLDivElement, ambient: HTMLDivElement) => void;
  pauseDrawerOpen: boolean;
  setPauseDrawerOpen: (v: boolean) => void;
  storePrompt: StorePromptState | null;
  setStorePrompt: (p: StorePromptState | null) => void;
  expandedSent: Set<string>;
  copiedEventId: string;
  setCopiedEventId: (id: string) => void;
  editedCatName: string;
  setEditedCatName: (name: string) => void;
  activeDemoScene: string;
  setActiveDemoScene: (id: string) => void;
  isTourRunning: () => boolean;
  toggleDemoTour: () => Promise<void>;
  stopDemoTour: () => void;
  buildStylePayload: (patch: Partial<StyleInput>) => StyleInput;
  openWizardFromSettings: () => Promise<void>;
  applyAck: (ack: ActionAck, toastOverride?: string) => void;
  renderAll: () => void;
}

function renderSystemCard(s: SystemRow): HTMLElement {
  const card = el("div", "sys-card");
  const left = el("div", "sys-left");
  const spec = rowBadgeSpec(s);
  const badge = el("div", "sys-badge", spec.label);
  badge.style.background = spec.bg;
  badge.style.color = spec.fg;

  const meta = el("div", "sys-meta");
  meta.append(el("div", "sys-name", s.name), el("div", "sys-detail", s.detail_text));
  left.append(badge, meta);

  const pillCls = s.disabled_today ? "st-PAUSED" : `st-${s.state_code}`;
  const pill = el("span", `sys-pill ${pillCls}`, s.pill_text);
  card.append(left, pill);
  return card;
}

export function renderHomeTab(tabScroll: HTMLElement, ctx: TabsContext): void {
  const view = ctx.getView();
  const frag = document.createDocumentFragment();

  const stage = el("div", `stage-box state-${view.visual_state}`);
  stage.appendChild(el("div", "stage-floor"));
  if (view.visual_state === "ALL_CLEAR" || view.visual_state === "STORE_CLOSED" || view.visual_state === "OFFLINE") {
    stage.appendChild(el("div", "stage-cushion"));
  }
  const catWrap = el("div", "stage-cat-wrap");
  catWrap.appendChild(ctx.stageCatCanvas);
  stage.appendChild(catWrap);

  const bubbleEl = el("div", "stage-bubble");
  const ambientEl = el("div", "stage-ambient");
  ctx.setStageRefs(bubbleEl, ambientEl);
  stage.append(bubbleEl, ambientEl);
  frag.appendChild(stage);

  const body = el("div", "pad-section");
  const headWrap = el("div");
  headWrap.append(
    el("h2", "headline-title", view.headline_es || "Todos los latidos saludables"),
    el("p", "headline-sub", view.detail_es || "Todas las conexiones activas leyendo con normalidad.")
  );
  body.appendChild(headWrap);

  if (view.quiet_hours_active || view.deferred_notices_count > 0) {
    const qNote = el(
      "div",
      "info-card headline-sub",
      view.deferred_notices_count > 0
        ? `Modo silencioso al cliente: ${view.deferred_notices_count} aviso(s) guardado(s) para el horario de atención.`
        : "Modo nocturno silencioso activo (vigilancia técnica 24/7 sin sonidos ni interrupciones)."
    );
    qNote.style.fontSize = "11px";
    body.appendChild(qNote);
  }

  if (view.pending_update_version) {
    const uc = el("div", "info-card");
    uc.append(
      el("div", "fish-title", "Hay una actualización pendiente"),
      el(
        "div",
        "headline-sub",
        `Versión ${view.pending_update_version}. Se instala sola entre las 00:00 y las 10:00. ` +
          "Si la instalas ahora, el gato se cierra y vuelve a abrirse en unos segundos; la vigilancia sigue igual."
      )
    );
    const upB = el("button", "btn-primary", "Instalar ahora");
    upB.type = "button";
    upB.addEventListener("click", async () => {
      upB.disabled = true;
      const ack = await callCara<ActionAck>("InstallPendingUpdate");
      ctx.applyAck(ack, "Instalando… el gato vuelve en unos segundos.");
    });
    uc.appendChild(upB);
    body.appendChild(uc);
  }

  if (view.has_active_notice) {
    const fc = el("div", "fish-card");
    fc.append(
      el("div", "fish-title", `¡Para ti! 🐟 · ${view.notice_title}`),
      el("div", "fish-body", view.notice_body)
    );
    (view.notice_guide_steps || []).forEach((step, idx) => {
      fc.appendChild(el("div", "fish-step", `${idx + 1}. ${step}`));
    });
    if (view.notice_link_url) {
      const linkB = el("button", "btn-primary", "Ver qué cambió (abre el navegador)");
      linkB.type = "button";
      linkB.title = view.notice_link_url;
      linkB.addEventListener("click", async () => {
        const ack = await callCara<ActionAck>("OpenNoticeLink", view.notice_id);
        ctx.applyAck(ack, "Abrimos la lista de cambios en tu navegador.");
      });
      fc.appendChild(linkB);
    }
    const actions = el("div", "row-gap");
    const laterB = el("button", "btn-primary", "Lo pruebo y califico luego");
    laterB.type = "button";
    laterB.style.flex = "1";
    laterB.addEventListener("click", async () => {
      const ack = await callCara<ActionAck>("DismissNotice", view.notice_id);
      ctx.applyAck(ack, "Guardado en Soluciones (30 días) para que opines cuando lo pruebes.");
    });
    const okB = el("button", "btn-ok", "👍");
    okB.type = "button";
    okB.title = "Ya lo probé y funcionó";
    okB.addEventListener("click", async () => {
      const ack = await callCara<ActionAck>("FeedbackFish", view.notice_id, view.notice_issue_id, true, "");
      ctx.applyAck(ack, "¡Gracias! Marcamos la mejora como verificada ✓");
    });
    const koB = el("button", "btn-ko", "👎");
    koB.type = "button";
    koB.title = "Sigue fallando";
    koB.addEventListener("click", async () => {
      const ack = await callCara<ActionAck>(
        "FeedbackFish",
        view.notice_id,
        view.notice_issue_id,
        false,
        "El operador indicó que el problema persiste"
      );
      ctx.applyAck(ack, "Reabrimos el caso para soporte técnico en tiempo real.");
    });
    actions.append(laterB, okB, koB);
    fc.appendChild(actions);
    body.appendChild(fc);
  } else if (view.pending_reminder_id) {
    const rem = el("div", "fish-card");
    rem.append(
      el("div", "fish-title", `🌙 Cierre de jornada · ¿Funcionó «${view.pending_reminder_title || "la mejora"}»?`),
      el("div", "fish-body", view.pending_reminder_body || "Tu opinión ayuda a cerrar o reabrir el caso.")
    );
    const rAct = el("div", "row-gap");
    const rOk = el("button", "btn-ok", "👍 Funcionó");
    rOk.type = "button";
    rOk.addEventListener("click", async () => {
      const ack = await callCara<ActionAck>("FeedbackFish", view.pending_reminder_id!, 0, true, "");
      ctx.applyAck(ack, "¡Gracias! Mejora confirmada ✓");
    });
    const rKo = el("button", "btn-ko", "👎 Sigue igual");
    rKo.type = "button";
    rKo.addEventListener("click", async () => {
      const ack = await callCara<ActionAck>("FeedbackFish", view.pending_reminder_id!, 0, false, "Reportado al cierre de jornada");
      ctx.applyAck(ack, "Reabrimos el caso para soporte.");
    });
    const rSkip = el("button", "btn-secondary", "Luego");
    rSkip.type = "button";
    rSkip.addEventListener("click", async () => {
      const ack = await callCara<ActionAck>("DismissNotice", view.pending_reminder_id!);
      ctx.applyAck(ack);
    });
    rAct.append(rOk, rKo, rSkip);
    rem.appendChild(rAct);
    body.appendChild(rem);
  }

  if (view.needs_human) {
    // JC (30/11): el gato solo dice «¡Sígueme!»; aquí, después del clic, se explica qué pasó, adónde lleva y por qué.
    const app = view.focus_app_name || "tu app";
    const nh = el("div", "needs-human-box");
    nh.append(
      el("div", "needs-title", `${app} te necesita`),
      el("div", "needs-line", `Qué pasó: ${app} cerró tu sesión y por eso dejé de ver tus pedidos.`),
      el("div", "needs-line", `Adónde te llevo: a la pestaña de ${app} que ya tienes abierta en Chrome. No abro páginas nuevas ni toco nada.`),
      el("div", "needs-line", `Por qué: para que vuelvas a iniciar sesión y sigan entrando los pedidos.`)
    );
    const row = el("div", "row-gap");
    const goBtn = el("button", "btn-danger-lg", `Ir a la pestaña de ${app}`);
    goBtn.type = "button";
    goBtn.style.flex = "1";
    goBtn.addEventListener("click", async () => {
      const ack = await callCara<ActionAck>("FocusExistingTab", view.focus_app_id || "pedidosya");
      ctx.applyAck(ack);
    });
    const snoozeBtn = el("button", "btn-secondary", "Ahora no");
    snoozeBtn.type = "button";
    snoozeBtn.style.height = "36px";
    snoozeBtn.addEventListener("click", async () => {
      const ack = await callCara<ActionAck>("SnoozeNeedsHuman");
      ctx.applyAck(ack, "Aviso pospuesto unos minutos.");
    });
    row.append(goBtn, snoozeBtn);
    nh.append(row);
    body.appendChild(nh);
  }

  // Conectores colapsables (abierto automático si hay alguna novedad o fallo)
  const hasIssue = view.systems.some(
    (s) => !s.disabled_today && s.state_code !== "ALL_CLEAR" && s.state_code !== "HEALTHY"
  );
  const sysDet = document.createElement("details");
  sysDet.className = "collapse-card";
  if (hasIssue) sysDet.open = true;
  const sysSum = document.createElement("summary");
  const activeCount = view.systems.filter((s) => !s.disabled_today).length;
  sysSum.textContent = `Conectores (${activeCount}/${view.systems.length} activos)`;
  sysDet.appendChild(sysSum);
  const sysList = el("div", "sys-list collapse-body");
  for (const s of view.systems) {
    sysList.appendChild(renderSystemCard(s));
  }
  sysDet.appendChild(sysList);
  body.appendChild(sysDet);

  const quickRow = el("div", "row-gap");
  const btnClosed = el(
    "button",
    `btn-secondary${view.store_closed_today ? " active-green" : ""}`,
    view.store_closed_today ? "Tienda cerrada hoy ✓" : "Hoy cerré la tienda"
  );
  btnClosed.type = "button";
  btnClosed.style.flex = "1";
  btnClosed.addEventListener("click", async () => {
    const ack = await callCara<ActionAck>("ToggleStoreClosed", !view.store_closed_today);
    ctx.applyAck(ack);
  });

  const pauseLabel =
    (view.paused_connectors_count > 0 ? `Pausados (${view.paused_connectors_count})` : "Pausar conectores") +
    (ctx.pauseDrawerOpen ? " ▾" : " ▸");
  const btnPauseDrawer = el(
    "button",
    `btn-secondary${view.paused_connectors_count > 0 ? " active-accent" : ""}`,
    pauseLabel
  );
  btnPauseDrawer.type = "button";
  btnPauseDrawer.style.flex = "1";
  btnPauseDrawer.addEventListener("click", () => {
    ctx.setPauseDrawerOpen(!ctx.pauseDrawerOpen);
    ctx.renderAll();
  });
  quickRow.append(btnClosed, btnPauseDrawer);
  body.appendChild(quickRow);

  if (ctx.pauseDrawerOpen) {
    const drawer = el("div", "pause-drawer");
    const cap = el("div", "headline-sub", "Silenciar conectores solo por hoy (0 falsas alarmas):");
    cap.style.fontSize = "10px";
    drawer.appendChild(cap);
    if (view.clock_warning) {
      const cw = el("div", "headline-sub", "⚠ Reloj del equipo desajustado: verifica el estado de la tienda en el portal.");
      cw.style.fontSize = "10px";
      cw.style.color = "var(--danger, #b3261e)";
      drawer.appendChild(cw);
    }
    for (const s of view.systems) {
      if (!s.can_toggle_pause) continue;
      const prow = el("div", `pause-row${s.disabled_today ? " is-paused" : ""}`);
      const badge = rowBadgeSpec(s);
      const left = el("div", "sys-left");
      const mini = el("span", "sys-badge", badge.label);
      mini.style.width = "20px";
      mini.style.height = "20px";
      mini.style.fontSize = "9px";
      mini.style.background = badge.bg;
      mini.style.color = badge.fg;
      const nm = el("span", "sys-name", s.name);
      nm.style.fontSize = "11px";
      left.append(mini, nm);

      const tag = el("span", undefined, s.disabled_today ? "Pausado ✓" : "Pausar hoy");
      tag.style.fontSize = "10px";
      tag.style.fontWeight = "700";
      tag.style.color = s.disabled_today ? "var(--accent)" : "var(--txt-muted)";
      prow.append(left, tag);
      prow.addEventListener("click", async () => {
        const nextDisabled = !s.disabled_today;
        const ack = await callCara<ActionAck>("ToggleAppDisabled", s.id, nextDisabled);
        const canControlStore = Boolean(ack.view.allow_store_control && (s.id === "rappi" || s.id === "pedidosya"));
        const updated = ack.view.systems.find((x) => x.id === s.id);
        if (canControlStore && updated?.store_control_ready) {
          if (nextDisabled && updated.store_verified_state !== "closed") {
            ctx.setStorePrompt({ appId: s.id, mode: "close", duration: "rest_of_day" });
          } else if (!nextDisabled && updated.store_verified_state === "closed") {
            ctx.setStorePrompt({ appId: s.id, mode: "open", duration: "" });
          } else {
            ctx.setStorePrompt(null);
          }
        } else {
          ctx.setStorePrompt(null);
        }
        ctx.applyAck(ack);
      });
      drawer.appendChild(prow);

      if (s.store_action_status && s.store_action_status !== "idle") {
        const stLine = el("div", "headline-sub", s.store_action_detail || "");
        stLine.style.fontSize = "10px";
        stLine.style.padding = "2px 6px 4px";
        if (s.store_action_status === "unverified_error" || s.store_state_stale) {
          stLine.style.color = "var(--danger, #b3261e)";
        }
        drawer.appendChild(stLine);
        if (s.store_action_status === "unverified_error" || s.store_state_stale) {
          const goBtn = el("button", "btn-secondary", `Ir a la pestaña de ${s.name}`);
          goBtn.type = "button";
          goBtn.style.fontSize = "10px";
          goBtn.style.marginBottom = "4px";
          goBtn.addEventListener("click", async () => {
            const ack = await callCara<ActionAck>("FocusExistingTab", s.id);
            ctx.applyAck(ack);
          });
          drawer.appendChild(goBtn);
        } else if (s.store_verified_state === "closed" && s.store_action_status === "verified_closed") {
          const reopenQuick = el("button", "btn-secondary", `Reabrir tienda en ${s.name}…`);
          reopenQuick.type = "button";
          reopenQuick.style.fontSize = "10px";
          reopenQuick.style.marginBottom = "4px";
          reopenQuick.addEventListener("click", () => {
            ctx.setStorePrompt({ appId: s.id, mode: "open", duration: "" });
            ctx.renderAll();
          });
          drawer.appendChild(reopenQuick);
        }
      }

      if (ctx.storePrompt && ctx.storePrompt.appId === s.id) {
        const prompt = ctx.storePrompt;
        const box = el("div", "info-card");
        box.style.margin = "4px 0 6px";
        box.style.padding = "8px";
        const inFlight = s.store_action_status === "in_flight";
        if (prompt.mode === "close") {
          const title = el("div", "fish-title", `¿Cerrar también la tienda real en ${s.name}?`);
          title.style.fontSize = "11px";
          box.appendChild(title);
          const durRow = el("div", "row-gap");
          durRow.style.margin = "6px 0";
          const durs: { id: string; label: string }[] = [
            { id: "rest_of_day", label: "Hasta mañana" },
            { id: "60m", label: "1 hora" },
            { id: "120m", label: "2 horas" },
          ];
          for (const d of durs) {
            const db = el("button", `btn-secondary${prompt.duration === d.id ? " active-accent" : ""}`, d.label);
            db.type = "button";
            db.style.fontSize = "10px";
            db.style.flex = "1";
            db.disabled = inFlight;
            db.addEventListener("click", () => {
              ctx.setStorePrompt({ appId: s.id, mode: "close", duration: d.id });
              ctx.renderAll();
            });
            durRow.appendChild(db);
          }
          box.appendChild(durRow);
          const actRow = el("div", "row-gap");
          const yesBtn = el("button", "btn-danger-lg", inFlight ? `Confirmando con ${s.name}…` : `Sí, cerrar tienda en ${s.name}`);
          yesBtn.type = "button";
          yesBtn.style.flex = "1";
          yesBtn.style.fontSize = "11px";
          yesBtn.disabled = inFlight;
          yesBtn.addEventListener("click", async () => {
            const ack = await callCara<ActionAck>("SetPortalStoreState", s.id, "close_store", prompt.duration, true);
            ctx.setStorePrompt(null);
            ctx.applyAck(ack);
          });
          const noBtn = el("button", "btn-secondary", "Solo silenciar");
          noBtn.type = "button";
          noBtn.style.fontSize = "10px";
          noBtn.disabled = inFlight;
          noBtn.addEventListener("click", () => {
            ctx.setStorePrompt(null);
            ctx.renderAll();
          });
          actRow.append(yesBtn, noBtn);
          box.appendChild(actRow);
        } else {
          const title = el("div", "fish-title", `¿Reabrir la tienda real en ${s.name}?`);
          title.style.fontSize = "11px";
          box.appendChild(title);
          const actRow = el("div", "row-gap");
          actRow.style.marginTop = "6px";
          const yesBtn = el("button", "btn-primary", inFlight ? `Confirmando con ${s.name}…` : `Sí, reabrir tienda en ${s.name}`);
          yesBtn.type = "button";
          yesBtn.style.flex = "1";
          yesBtn.style.fontSize = "11px";
          yesBtn.disabled = inFlight;
          yesBtn.addEventListener("click", async () => {
            const ack = await callCara<ActionAck>("SetPortalStoreState", s.id, "open_store", "", true);
            ctx.setStorePrompt(null);
            ctx.applyAck(ack);
          });
          const noBtn = el("button", "btn-secondary", "Dejar cerrada");
          noBtn.type = "button";
          noBtn.style.fontSize = "10px";
          noBtn.disabled = inFlight;
          noBtn.addEventListener("click", () => {
            ctx.setStorePrompt(null);
            ctx.renderAll();
          });
          actRow.append(yesBtn, noBtn);
          box.appendChild(actRow);
        }
        drawer.appendChild(box);
      }
    }
    body.appendChild(drawer);
    window.requestAnimationFrame(() => {
      drawer.scrollIntoView({ behavior: "smooth", block: "nearest" });
    });
  }

  const footer = el("div", "footer-line");
  footer.append(
    el("span", undefined, view.footer_summary_es || "Sin reportes recientes"),
    el("span", "c3-tag", `${view.portal_navigations} navegaciones (C3)`)
  );
  body.appendChild(footer);

  frag.appendChild(body);
  tabScroll.appendChild(frag);
}

export function renderSentTab(tabScroll: HTMLElement, ctx: TabsContext): void {
  const view = ctx.getView();
  const body = el("div", "pad-section");
  body.append(
    el("h2", "headline-title", "Qué ha enviado el gato"),
    el(
      "p",
      "headline-sub",
      "Transparencia total de solo lectura: todo sale sanitizado en origen (C4, sin nombres, correos ni teléfonos)."
    )
  );

  if (!view.recent_events || view.recent_events.length === 0) {
    body.appendChild(
      el(
        "div",
        "info-card headline-sub",
        "Aún no han salido reportes en esta sesión. Cuando el gato detecte una anomalía real o envíes un aviso, aparecerá aquí."
      )
    );
    tabScroll.appendChild(body);
    return;
  }

  for (const ev of view.recent_events) {
    const isExp = ctx.expandedSent.has(ev.event_id);
    const card = el("div", `sent-card${isExp ? " expanded" : ""}`);
    const top = el("div", "sent-top");

    const toggleArea = el("div", "sent-left");
    const sumTitle = el("div", "sent-title", `${isExp ? "▾" : "▸"} ${ev.summary}`);
    const subMeta = el("div", "sent-meta", `${ev.timestamp} · ${ev.event_id}`);
    toggleArea.append(sumTitle, subMeta);
    toggleArea.addEventListener("click", () => {
      if (isExp) ctx.expandedSent.delete(ev.event_id);
      else ctx.expandedSent.add(ev.event_id);
      ctx.renderAll();
    });

    const rightCol = el("div", "sent-right");
    const stPill = el(
      "span",
      `sys-pill ${ev.delivered ? "st-HEALTHY" : "st-RECOVERING"}`,
      ev.delivered ? "Enviado" : "En cola"
    );
    const copyBtn = el(
      "button",
      "btn-secondary",
      ctx.copiedEventId === ev.event_id ? "✓ Copiado" : "Copiar JSON"
    );
    copyBtn.type = "button";
    copyBtn.style.height = "22px";
    copyBtn.style.fontSize = "10px";
    copyBtn.style.padding = "0 8px";
    copyBtn.addEventListener("click", async () => {
      await navigator.clipboard?.writeText(ev.json_preview);
      ctx.setCopiedEventId(ev.event_id);
      ctx.renderAll();
      window.setTimeout(() => {
        if (ctx.copiedEventId === ev.event_id) {
          ctx.setCopiedEventId("");
          ctx.renderAll();
        }
      }, 1800);
    });
    rightCol.append(stPill, copyBtn);
    top.append(toggleArea, rightCol);
    card.appendChild(top);

    if (isExp) {
      card.appendChild(el("pre", "json-pre", ev.json_preview));
    }
    body.appendChild(card);
  }
  tabScroll.appendChild(body);
}

export function renderSettingsTab(tabScroll: HTMLElement, ctx: TabsContext): void {
  const view = ctx.getView();
  const body = el("div", "pad-section");
  const isMascot = view.presence_mode === "desktop_mascot";

  const modeCard = el("div", "info-card");
  const modeRow = el("div", "row-gap");
  modeRow.style.justifyContent = "space-between";
  modeRow.style.alignItems = "center";
  const modeText = el("div");
  modeText.append(
    el("div", "sys-name", isMascot ? "Mascota activa en escritorio (arrastrable)" : "Solo bandeja del sistema"),
    el(
      "div",
      "headline-sub",
      isMascot
        ? "Puedes arrastrar al gatito libremente por toda la pantalla"
        : "Discreto en la bandeja cuando todo marcha bien"
    )
  );
  const modeSw = el("button", `toggle-switch${isMascot ? " on" : ""}`);
  modeSw.type = "button";
  modeSw.addEventListener("click", async () => {
    const nextMode = isMascot ? "tray_only" : "desktop_mascot";
    const ack = await callCara<ActionAck>("UpdateStyle", ctx.buildStylePayload({ presence_mode: nextMode }));
    ctx.applyAck(ack);
  });
  modeRow.append(modeText, modeSw);
  modeCard.appendChild(modeRow);
  body.appendChild(modeCard);

  // Acordeón 1: Apariencia del gato (colapsable)
  const lookDet = document.createElement("details");
  lookDet.className = "collapse-card";
  const lookSum = document.createElement("summary");
  lookSum.textContent = `🎨 Apariencia (${view.cat_name || "Mishi"} · ${view.coat || "naranja"})`;
  lookDet.appendChild(lookSum);
  const lookBody = el("div", "collapse-body");

  const nameBlock = el("div");
  nameBlock.appendChild(el("div", "field-label", "Nombre del gato"));
  const nameRow = el("div", "row-gap");
  const nameInput = el("input", "text-input") as HTMLInputElement;
  nameInput.type = "text";
  nameInput.value = ctx.editedCatName;
  nameInput.placeholder = "Ej.: Mishi";
  nameInput.addEventListener("input", () => {
    ctx.setEditedCatName(nameInput.value);
  });
  const saveNameBtn = el("button", "btn-primary", "Guardar");
  saveNameBtn.type = "button";
  saveNameBtn.addEventListener("click", async () => {
    const clean = ctx.editedCatName.trim() || "Mishi";
    ctx.setEditedCatName(clean);
    const ack = await callCara<ActionAck>("UpdateStyle", ctx.buildStylePayload({ cat_name: clean }));
    ctx.applyAck(ack, `Nombre actualizado a ${clean}`);
  });
  nameRow.append(nameInput, saveNameBtn);
  nameBlock.appendChild(nameRow);
  lookBody.appendChild(nameBlock);

  const coatBlock = el("div");
  coatBlock.appendChild(el("div", "field-label", "Pelaje (recoloración en vivo)"));
  const coatGrid = el("div", "swatch-grid");
  for (const c of COAT_OPTIONS) {
    const b = el("button", `swatch-btn${view.coat === c.id ? " selected" : ""}`);
    b.type = "button";
    const dot = el("span", "swatch-dot");
    dot.style.background = c.swatch;
    b.append(dot, el("span", undefined, c.label));
    b.addEventListener("click", async () => {
      const ack = await callCara<ActionAck>("UpdateStyle", ctx.buildStylePayload({ coat: c.id }));
      ctx.applyAck(ack);
    });
    coatGrid.appendChild(b);
  }
  coatBlock.appendChild(coatGrid);
  lookBody.appendChild(coatBlock);

  const colBlock = el("div");
  colBlock.appendChild(el("div", "field-label", "Collar"));
  const colGrid = el("div", "swatch-grid");
  for (const c of COLLAR_OPTIONS) {
    const b = el("button", `swatch-btn${view.collar === c.id ? " selected" : ""}`);
    b.type = "button";
    const dot = el("span", "swatch-dot");
    dot.style.background = c.swatch;
    b.append(dot, el("span", undefined, c.label));
    b.addEventListener("click", async () => {
      const ack = await callCara<ActionAck>("UpdateStyle", ctx.buildStylePayload({ collar: c.id }));
      ctx.applyAck(ack);
    });
    colGrid.appendChild(b);
  }
  colBlock.appendChild(colGrid);
  lookBody.appendChild(colBlock);

  const addSegGroup = (
    parent: HTMLElement,
    title: string,
    current: string,
    items: { id: string; label: string }[],
    key: keyof StyleInput
  ) => {
    const grp = el("div");
    grp.appendChild(el("div", "field-label", title));
    const row = el("div", "seg-row");
    for (const it of items) {
      const b = el("button", `seg-btn${current === it.id ? " selected" : ""}`, it.label);
      b.type = "button";
      b.addEventListener("click", async () => {
        const ack = await callCara<ActionAck>("UpdateStyle", ctx.buildStylePayload({ [key]: it.id }));
        ctx.applyAck(ack);
      });
      row.appendChild(b);
    }
    grp.appendChild(row);
    parent.appendChild(grp);
  };

  addSegGroup(
    lookBody,
    "Tamaño en esquina",
    view.cat_size || "medium",
    [
      { id: "small", label: "Pequeño" },
      { id: "medium", label: "Mediano" },
      { id: "large", label: "Grande" },
    ],
    "cat_size"
  );
  addSegGroup(
    lookBody,
    "Forma de la casa",
    view.house_shape || "rounded_square",
    [
      { id: "rounded_square", label: "Cuadrado" },
      { id: "circle", label: "Círculo" },
      { id: "invisible", label: "Invisible" },
    ],
    "house_shape"
  );
  addSegGroup(
    lookBody,
    "Marco del panel",
    view.panel_mask || "cat_ears",
    [
      { id: "cat_ears", label: "Orejitas" },
      { id: "crystal", label: "Cristal" },
      { id: "vanilla", label: "Clásico" },
    ],
    "panel_mask"
  );
  addSegGroup(
    lookBody,
    "Tema visual",
    view.theme || "system",
    [
      { id: "system", label: "Sistema" },
      { id: "light", label: "Claro" },
      { id: "dark", label: "Oscuro" },
    ],
    "theme"
  );
  lookDet.appendChild(lookBody);
  body.appendChild(lookDet);

  // Acordeón 2: Avisos y comportamiento (colapsable)
  const behDet = document.createElement("details");
  behDet.className = "collapse-card";
  const behSum = document.createElement("summary");
  behSum.textContent = "🔔 Sonido y comportamiento";
  behDet.appendChild(behSum);
  const behBody = el("div", "collapse-body");

  const sndRow = el("div", "row-gap");
  sndRow.style.justifyContent = "space-between";
  sndRow.style.alignItems = "center";
  sndRow.appendChild(el("span", "sys-name", "Sonido orgánico suave al avisar"));
  const sndSw = el("button", `toggle-switch${view.sound_enabled ? " on" : ""}`);
  sndSw.type = "button";
  sndSw.addEventListener("click", async () => {
    const ack = await callCara<ActionAck>("UpdateStyle", ctx.buildStylePayload({ sound_enabled: !view.sound_enabled }));
    ctx.applyAck(ack);
  });
  sndRow.appendChild(sndSw);
  behBody.appendChild(sndRow);

  const utilRow = el("div", "row-gap");
  const repeatWizBtn = el("button", "btn-secondary", "Repetir asistente inicial");
  repeatWizBtn.type = "button";
  repeatWizBtn.style.flex = "1";
  repeatWizBtn.addEventListener("click", async () => {
    await ctx.openWizardFromSettings();
  });
  const resetPosBtn = el("button", "btn-secondary", "Restaurar posición");
  resetPosBtn.type = "button";
  resetPosBtn.style.flex = "1";
  resetPosBtn.addEventListener("click", async () => {
    const ack = await callCara<ActionAck>("ResetPositions");
    ctx.applyAck(ack, "Posición del gato restaurada a la esquina.");
  });
  utilRow.append(repeatWizBtn, resetPosBtn);
  behBody.appendChild(utilRow);
  behDet.appendChild(behBody);
  body.appendChild(behDet);

  // Acordeón 3: Sistema / Acerca de (colapsable)
  const sysAboutDet = document.createElement("details");
  sysAboutDet.className = "collapse-card";
  const sysAboutSum = document.createElement("summary");
  sysAboutSum.textContent = `⚙️ Sistema (v${view.agent_version || "0.1.0"})`;
  sysAboutDet.appendChild(sysAboutSum);
  const about = el("div", "collapse-body");
  about.append(
    el(
      "div",
      "headline-sub",
      `Versión ${view.agent_version || "0.1.0"} · ${
        view.connected_to_core ? `gato-core activo (PID ${view.core_pid})` : "Modo autónomo local"
      }`
    ),
    el("div", "c3-tag", `Navegaciones automáticas provocadas: ${view.portal_navigations} (Invariante C3)`),
    el("div", "headline-sub", `Cola local pendiente: ${view.queued_events} · Go 1.27.4 + Wails v3.1.0`)
  );
  sysAboutDet.appendChild(about);
  body.appendChild(sysAboutDet);

  tabScroll.appendChild(body);
}

export function renderDemoTab(tabScroll: HTMLElement, ctx: TabsContext): void {
  const view = ctx.getView();
  const body = el("div", "pad-section");

  const prev = el("div", "demo-preview");
  const cbox = el("div", "demo-cat-box");
  cbox.appendChild(ctx.demoCatCanvas);
  const pmeta = el("div", "sys-meta");
  const stPill = el(
    "span",
    `sys-pill st-${view.visual_state === "FISH" ? "ALL_CLEAR" : view.visual_state}`,
    view.visual_state
  );
  pmeta.append(stPill, el("div", "sys-name", view.headline_es), el("div", "headline-sub", view.detail_es));
  prev.append(cbox, pmeta);
  body.appendChild(prev);

  const running = ctx.isTourRunning();
  const tourBtn = el(
    "button",
    running ? "btn-danger-lg" : "btn-primary",
    running ? "⏹ Detener recorrido automático" : "▶ Probar todos los estados del gato"
  );
  tourBtn.type = "button";
  tourBtn.style.width = "100%";
  tourBtn.addEventListener("click", async () => {
    await ctx.toggleDemoTour();
  });
  body.appendChild(tourBtn);

  const simCard = el("div", "info-card");
  const simHead = el("div", "footer-line");
  simHead.append(
    el("span", "sys-name", "Chrome simulado (FocusExistingTab)"),
    el("span", "c3-tag", `Navegaciones: ${view.portal_navigations}`)
  );
  const simRow = el("div", "row-gap");
  simRow.style.marginTop = "6px";
  for (const t of view.sim_tabs || []) {
    simRow.appendChild(
      el(
        "div",
        `sim-tab-pill${t.focused ? " focused" : ""}${t.auth_wall ? " auth-wall" : ""}`,
        `${t.auth_wall ? "🔒 " : ""}${t.title}`
      )
    );
  }
  simCard.append(simHead, simRow);
  body.appendChild(simCard);

  for (const sc of DEMO_SCENES) {
    const b = el("button", `scene-btn${ctx.activeDemoScene === sc.id ? " active" : ""}`);
    b.type = "button";
    b.append(el("div", "scene-title", sc.title), el("div", "scene-sub", sc.sub));
    b.addEventListener("click", async () => {
      ctx.stopDemoTour();
      ctx.setActiveDemoScene(sc.id);
      const ack = await callCara<ActionAck>("TriggerDemoScene", sc.id);
      ctx.applyAck(ack);
    });
    body.appendChild(b);
  }

  tabScroll.appendChild(body);
}
