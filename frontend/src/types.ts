// Contrato tipado cerrado de gato-cara (Wails v3.1.0 + @wailsio/runtime 3.1.0).
// Cumple estrictamente #6587 (structs planos), #6608 (target explícito),
// #6619 (eventos < 4 KB) y cero llamadas fetch externas.
import { Call, Events, Window } from "@wailsio/runtime";

export type Target = "corner" | "card";

export type VisualStateCode =
  | "ALL_CLEAR"
  | "PROWLING"
  | "HUNTING"
  | "NEEDS_YOU"
  | "STORE_CLOSED"
  | "OFFLINE"
  | "FISH";

export interface PulseEvent {
  target: Target;
  seq: number;
  visual_state: VisualStateCode;
  headline_es: string;
  bubble_text: string;
  connected: boolean;
  has_notice: boolean;
  needs_human: boolean;
  presence_mode: string;
  toast: string;
}

export interface SystemRow {
  id: string;
  name: string;
  state_code: string;
  pill_text: string;
  detail_text: string;
  disabled_today: boolean;
  can_toggle_pause: boolean;
  needs_human: boolean;
  badge_label?: string;
  badge_bg?: string;
  badge_fg?: string;
  store_control_ready?: boolean;
  store_action_status?: string;
  store_action_detail?: string;
  store_verified_state?: string;
  store_reopens_at?: string;
  store_state_stale?: boolean;
}

export interface SentRow {
  event_id: string;
  timestamp: string;
  summary: string;
  delivered: boolean;
  json_preview: string;
}

export interface FishHistoryRow {
  notice_id: string;
  issue_id: number;
  title: string;
  body_es: string;
  delivered_at: string;
  feedback: "pending" | "helpful" | "still_broken" | string;
  rated_at: string;
}

export interface SimTabRow {
  app_id: string;
  title: string;
  focused: boolean;
  auth_wall: boolean;
}

export interface ViewModel {
  node_label: string;
  agent_version: string;
  cat_name: string;
  global_state: string;
  visual_state: VisualStateCode;
  hunting_origin?: string;
  hunting_reported?: boolean;
  hunting_since?: string;
  headline_es: string;
  detail_es: string;
  bubble_text: string;
  footer_summary_es: string;
  toast_text: string;
  connected_to_core: boolean;
  core_pid: number;
  queued_events: number;
  portal_navigations: number;
  store_closed_today: boolean;
  paused_connectors_count: number;
  needs_human: boolean;
  focus_app_id: string;
  focus_app_name: string;
  has_active_notice: boolean;
  notice_id: string;
  notice_issue_id: number;
  notice_title: string;
  notice_body: string;
  notice_guide_steps: string[];
  notice_link_url?: string;
  pending_update_version?: string;
  pending_reminder_id?: string;
  pending_reminder_title?: string;
  pending_reminder_body?: string;
  presence_mode: string;
  coat: string;
  collar: string;
  house_shape: string;
  cat_size: string;
  panel_mask: string;
  theme: string;
  sound_enabled: boolean;
  wizard_completed: boolean;
  peak_hours_active: boolean;
  quiet_hours_active: boolean;
  deferred_notices_count: number;
  peak_hours_respect?: boolean;
  has_custom_corner: boolean;
  corner_x: number;
  corner_y: number;
  demo_mode: boolean;
  allow_store_control?: boolean;
  clock_warning?: string;
  systems: SystemRow[];
  recent_events: SentRow[];
  fish_history?: FishHistoryRow[];
  sim_tabs: SimTabRow[];
}

export interface ReportInput {
  app_id: string;
  chip: string;
  note: string;
  simulate_offline: boolean;
}

export interface StyleInput {
  cat_name: string;
  presence_mode: string;
  coat: string;
  collar: string;
  house_shape: string;
  cat_size: string;
  panel_mask: string;
  theme: string;
  sound_enabled: boolean;
  peak_hours_respect: boolean;
  corner_x?: number | null;
  corner_y?: number | null;
}

export interface WizardInput {
  cat_name: string;
  coat: string;
  collar: string;
  house_shape: string;
  cat_size: string;
  mascot_active: boolean;
}

export interface ActionAck {
  ok: boolean;
  message: string;
  view: ViewModel;
}

// Regla #6608: cada ventana descarta inmediatamente eventos destinados a la otra.
export function isForMe(payload: { target?: string } | null | undefined, me: Target): boolean {
  return Boolean(payload && payload.target === me);
}

// Invoca un método enlazado de main.CaraService mediante @wailsio/runtime 3.1.0.
export async function callCara<T>(method: string, ...args: unknown[]): Promise<T> {
  return (await Call.ByName(`main.CaraService.${method}`, ...args)) as T;
}

// Suscribe a pulsos ligeros (< 4 KB) filtrados estrictamente para la ventana actual (#6608).
export function subscribePulse(me: Target, onPulse: (ev: PulseEvent) => void): () => void {
  return Events.On("gato:pulse", (wailsEv: { data?: unknown }) => {
    const raw = Array.isArray(wailsEv?.data) ? wailsEv.data[0] : wailsEv?.data;
    const pulse = raw as PulseEvent | undefined;
    if (isForMe(pulse, me) && pulse) {
      onPulse(pulse);
    }
  });
}

export async function hideCurrentWindow(): Promise<void> {
  await Window.Hide();
}
