package core

import (
	"sort"

	"gato-cero-go/internal/proto"
)

// Órdenes gato-cmd-v1 del núcleo hacia la extensión de Chrome (vía gato-nm-host con puerto
// persistente). Hoy solo se encola focus_tab: «¡Vamos a X!» enfoca la pestaña ya abierta.
const (
	// extCmdTTLMs: una orden no entregada en 60 s vence y nunca se entrega.
	extCmdTTLMs uint64 = 60_000
	// extCmdResultWaitMs: si en 10 s no llega un resultado ok, el toast dice la verdad.
	extCmdResultWaitMs uint64 = 10_000
)

// extCmd es una orden encolada para la extensión y su seguimiento.
type extCmd struct {
	cmd             proto.CommandV1
	enqueuedMs      uint64
	enqueuedMonoMs  uint64
	delivered       bool
	deliveredMs     uint64
	deliveredMonoMs uint64
	targetOriginKey string
	// failShown: ya se mostró el toast de fallo por tiempo (no repetirlo).
	failShown bool
}

func focusSearchingToast(app string) string { return "Buscando tu pestaña de " + app + "…" }
func focusOkToast(app string) string {
	return "¡Vamos a " + app + "! Solo enfoco tu pestaña; yo no toco nada."
}
func focusFailToast(app string) string {
	return "No pude llevarte a " + app + ": abre su pestaña en Chrome."
}

// enqueueFocusTab encola un focus_tab para appID (una pendiente por app: la nueva reemplaza
// a la vieja) y deja el toast «Buscando…». Devuelve el cmd_id.
func (ci *coreInner) enqueueFocusTab(appID string, nowMs uint64) string {
	if ci.extCmds == nil {
		ci.extCmds = map[string]*extCmd{}
	}
	for id, c := range ci.extCmds {
		if c.cmd.AppID == appID {
			delete(ci.extCmds, id)
		}
	}
	cmdID := "cmd-" + ci.ulid.Generate(nowMs)
	ci.extCmds[cmdID] = &extCmd{
		cmd:            proto.CommandV1{Schema: proto.CommandSchemaV1, CmdID: cmdID, Action: proto.CommandActionFocusTab, AppID: appID},
		enqueuedMs:     nowMs,
		enqueuedMonoMs: ci.monoMs(),
	}
	ci.focusToastCmdID = cmdID
	ci.lastFocusToast = ptrOf(focusSearchingToast(AppDisplayNameFor(ci.policy, appID)))
	return cmdID
}

// sweepExtCmds vence órdenes viejas y pone el toast honesto si un focus no se confirmó en 10 s.
func (ci *coreInner) sweepExtCmds(nowMs uint64) {
	ci.sweepExtCmdsDual(nowMs, ci.monoMs())
}

func (ci *coreInner) sweepExtCmdsDual(nowWallMs, nowMonoMs uint64) {
	for id, c := range ci.extCmds {
		if isStoreControlAction(c.cmd.Action) {
			wallAge := coreSaturatingSub(nowWallMs, c.enqueuedMs)
			monoAge := coreSaturatingSub(nowMonoMs, c.enqueuedMonoMs)
			expiredWall := c.cmd.ExpiresAtMs > 0 && nowWallMs > c.cmd.ExpiresAtMs
			expiredMono := monoAge >= storeCmdTTLMs
			if !c.failShown && (wallAge >= storeCmdWaitMs || monoAge >= storeCmdWaitMs || expiredWall || expiredMono) {
				c.failShown = true
				if st := ci.ensureStoreState(c.cmd.AppID); st != nil && st.InFlightCmdID == id {
					st.InFlightCmdID = ""
					st.Status = "unverified_error"
					st.ErrorCode = "EXT_NO_RESPONSE"
					st.Detail = "La extensión no respondió a tiempo; revisa el estado real en " + AppDisplayNameFor(ci.policy, c.cmd.AppID) + "."
					st.UpdatedWallMs = nowWallMs
					ci.lastFocusToast = ptrOf(st.Detail)
				}
			}
			if !c.delivered && (expiredWall || expiredMono || wallAge >= storeCmdTTLMs) {
				delete(ci.extCmds, id)
				continue
			}
			if c.delivered && (coreSaturatingSub(nowWallMs, c.deliveredMs) >= storeCmdTTLMs || coreSaturatingSub(nowMonoMs, c.deliveredMonoMs) >= storeCmdTTLMs) {
				delete(ci.extCmds, id)
			}
			continue
		}

		age := coreSaturatingSub(nowWallMs, c.enqueuedMs)
		if !c.failShown && age >= extCmdResultWaitMs {
			c.failShown = true
			if id == ci.focusToastCmdID {
				ci.lastFocusToast = ptrOf(focusFailToast(AppDisplayNameFor(ci.policy, c.cmd.AppID)))
			}
		}
		switch {
		case !c.delivered && age >= extCmdTTLMs:
			delete(ci.extCmds, id)
		case c.delivered && coreSaturatingSub(nowWallMs, c.deliveredMs) >= extCmdTTLMs:
			delete(ci.extCmds, id)
		}
	}
}

// takeExtCmds entrega (una sola vez) las órdenes pendientes y vigentes, en orden de llegada.
func (ci *coreInner) takeExtCmds(nowMs uint64) []proto.CommandV1 {
	return ci.takeExtCmdsFor("", nowMs, ci.monoMs())
}

func (ci *coreInner) takeExtCmdsFor(originKey string, nowWallMs, nowMonoMs uint64) []proto.CommandV1 {
	ci.detectWakeOrClockJump(nowWallMs, nowMonoMs)
	ci.sweepExtCmdsDual(nowWallMs, nowMonoMs)
	pending := make([]*extCmd, 0, len(ci.extCmds))
	for _, c := range ci.extCmds {
		if c.delivered {
			continue
		}
		if c.targetOriginKey != "" && originKey != "" && c.targetOriginKey != originKey {
			continue
		}
		if c.targetOriginKey != "" && originKey == "" {
			continue
		}
		pending = append(pending, c)
	}
	sort.Slice(pending, func(i, j int) bool {
		if pending[i].enqueuedMs != pending[j].enqueuedMs {
			return pending[i].enqueuedMs < pending[j].enqueuedMs
		}
		return pending[i].cmd.CmdID < pending[j].cmd.CmdID
	})
	out := make([]proto.CommandV1, 0, len(pending))
	for _, c := range pending {
		c.delivered = true
		c.deliveredMs = nowWallMs
		c.deliveredMonoMs = nowMonoMs
		out = append(out, c.cmd)
	}
	return out
}

// applyCommandResult registra el resultado de una orden; si es el focus vigente, actualiza el toast.
// Devuelve false si el cmd_id no corresponde a ninguna orden conocida (vencida o reemplazada).
func (ci *coreInner) applyCommandResult(cr proto.CommandResultPayload) bool {
	c, ok := ci.extCmds[cr.CmdID]
	if !ok {
		return false
	}
	delete(ci.extCmds, cr.CmdID)
	if isStoreControlAction(c.cmd.Action) {
		ci.applyStoreCommandResult(c, cr, ci.nowMs())
		return true
	}
	if cr.CmdID == ci.focusToastCmdID && c.cmd.Action == proto.CommandActionFocusTab {
		app := AppDisplayNameFor(ci.policy, c.cmd.AppID)
		if cr.Ok {
			ci.lastFocusToast = ptrOf(focusOkToast(app))
		} else {
			ci.lastFocusToast = ptrOf(focusFailToast(app))
		}
	}
	return true
}
