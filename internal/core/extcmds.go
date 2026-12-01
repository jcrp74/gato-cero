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
	cmd         proto.CommandV1
	enqueuedMs  uint64
	delivered   bool
	deliveredMs uint64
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
		cmd:        proto.CommandV1{Schema: proto.CommandSchemaV1, CmdID: cmdID, Action: proto.CommandActionFocusTab, AppID: appID},
		enqueuedMs: nowMs,
	}
	ci.focusToastCmdID = cmdID
	ci.lastFocusToast = ptrOf(focusSearchingToast(AppDisplayNameFor(ci.policy, appID)))
	return cmdID
}

// sweepExtCmds vence órdenes viejas y pone el toast honesto si un focus no se confirmó en 10 s.
func (ci *coreInner) sweepExtCmds(nowMs uint64) {
	for id, c := range ci.extCmds {
		age := coreSaturatingSub(nowMs, c.enqueuedMs)
		if !c.failShown && age >= extCmdResultWaitMs {
			c.failShown = true
			if id == ci.focusToastCmdID {
				ci.lastFocusToast = ptrOf(focusFailToast(AppDisplayNameFor(ci.policy, c.cmd.AppID)))
			}
		}
		switch {
		case !c.delivered && age >= extCmdTTLMs:
			delete(ci.extCmds, id)
		case c.delivered && coreSaturatingSub(nowMs, c.deliveredMs) >= extCmdTTLMs:
			delete(ci.extCmds, id)
		}
	}
}

// takeExtCmds entrega (una sola vez) las órdenes pendientes y vigentes, en orden de llegada.
func (ci *coreInner) takeExtCmds(nowMs uint64) []proto.CommandV1 {
	ci.sweepExtCmds(nowMs)
	pending := make([]*extCmd, 0, len(ci.extCmds))
	for _, c := range ci.extCmds {
		if !c.delivered {
			pending = append(pending, c)
		}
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
		c.deliveredMs = nowMs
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
