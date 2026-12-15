//go:build windows

package main

import (
	"gato-cero-go/internal/cara"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// CaraService expone el puente Wails v3.1.0 para gato-cara.
// Todos los métodos exportados solo usan tipos simples serializables (#6587).
type CaraService struct {
	ctrl           *cara.Controller
	app            *application.App
	cornerWin      *application.WebviewWindow
	cardWin        *application.WebviewWindow
	syncVisibility func(cara.ViewModel)
}

// NewCaraService crea el servicio enlazado a Wails.
func NewCaraService(ctrl *cara.Controller, app *application.App, cornerWin, cardWin *application.WebviewWindow, syncVisibility func(cara.ViewModel)) *CaraService {
	return &CaraService{ctrl: ctrl, app: app, cornerWin: cornerWin, cardWin: cardWin, syncVisibility: syncVisibility}
}

// GetViewModel devuelve el estado actual sin IPC.
func (s *CaraService) GetViewModel() cara.ViewModel {
	return s.ctrl.GetViewModel()
}

// ToggleCard alterna la visibilidad de la ventana card.
func (s *CaraService) ToggleCard() cara.ActionAck {
	if s.cardWin.IsVisible() {
		return s.HideCard()
	}
	return s.OpenCard()
}

// OpenCard muestra la ventana card y sincroniza la visibilidad.
func (s *CaraService) OpenCard() cara.ActionAck {
	s.cardWin.Show()
	vm := s.ctrl.GetViewModel()
	s.syncVisibility(vm)
	s.emitPulses()
	return cara.ActionAck{Ok: true, Message: "ok", View: vm}
}

// HideCard oculta la ventana card y sincroniza la visibilidad.
func (s *CaraService) HideCard() cara.ActionAck {
	s.cardWin.Hide()
	vm := s.ctrl.GetViewModel()
	s.syncVisibility(vm)
	s.emitPulses()
	return cara.ActionAck{Ok: true, Message: "ok", View: vm}
}

// ResetPositions limpia coordenadas personalizadas y reposiciona corner y card según WorkAreaBottomRight (#6592).
func (s *CaraService) ResetPositions() cara.ActionAck {
	ack := s.ctrl.ResetCornerPosition()
	x, y := cara.WorkAreaBottomRight(cara.CornerWidth, cara.CornerHeight, 16)
	s.cornerWin.SetPosition(x, y)
	x, y = cara.WorkAreaBottomRight(cara.CardWidth, cara.CardHeight, 24)
	s.cardWin.SetPosition(x, y)
	s.emitPulses()
	return ack
}

// MoveCorner actualiza en vivo la posición de #corner durante el arrastre libre.
func (s *CaraService) MoveCorner(x, y int) cara.ActionAck {
	s.cornerWin.SetPosition(x, y)
	return cara.ActionAck{Ok: true, Message: "ok", View: s.ctrl.GetViewModel()}
}

// SaveCornerPosition persiste la posición final de #corner tras arrastrar al gato.
func (s *CaraService) SaveCornerPosition(x, y int) cara.ActionAck {
	s.cornerWin.SetPosition(x, y)
	ack := s.ctrl.SaveCornerPosition(x, y)
	s.emitPulses()
	return ack
}

// ReopenWizard vuelve a mostrar el asistente de bienvenida de 3 pasos.
func (s *CaraService) ReopenWizard() cara.ActionAck {
	ack := s.ctrl.ReopenWizard()
	s.cardWin.Show()
	s.emitPulses()
	return ack
}

// FocusExistingTab solicita enfoque en una pestaña existente.
func (s *CaraService) FocusExistingTab(appID string) cara.ActionAck {
	return s.ctrl.FocusExistingTab(appID)
}

// SnoozeNeedsHuman pospone la alerta NeedsHuman 60 segundos.
func (s *CaraService) SnoozeNeedsHuman() cara.ActionAck {
	ack := s.ctrl.SnoozeNeedsHuman()
	s.emitPulses()
	return ack
}

// ToggleStoreClosed activa/desactiva la bandera "tienda cerrada hoy".
func (s *CaraService) ToggleStoreClosed(closed bool) cara.ActionAck {
	ack := s.ctrl.ToggleStoreClosed(closed)
	s.emitPulses()
	return ack
}

// ToggleAppDisabled habilita/deshabilita un conector para hoy.
func (s *CaraService) ToggleAppDisabled(appID string, disabled bool) cara.ActionAck {
	ack := s.ctrl.ToggleAppDisabled(appID, disabled)
	s.emitPulses()
	return ack
}

// SetPortalStoreState solicita cerrar/reabrir/consultar una tienda real tras confirmación local.
func (s *CaraService) SetPortalStoreState(appID, action, duration string, humanConfirmed bool) cara.ActionAck {
	ack := s.ctrl.SetPortalStoreState(appID, action, duration, humanConfirmed)
	s.emitPulses()
	return ack
}

// SubmitReport envía un reporte manual y reproduce el sonido "meow".
func (s *CaraService) SubmitReport(in cara.ReportInput) cara.ActionAck {
	ack := s.ctrl.SubmitReport(in)
	s.emitPulses()
	return ack
}

// PreviewReportJSON genera una vista previa JSON sanitizada sin enviar.
func (s *CaraService) PreviewReportJSON(in cara.ReportInput) string {
	return s.ctrl.PreviewReportJSON(in)
}

// FeedbackFish envía feedback sobre un aviso de pescado.
func (s *CaraService) FeedbackFish(noticeID string, issueID uint64, helpful bool, comment string) cara.ActionAck {
	ack := s.ctrl.FeedbackFish(noticeID, issueID, helpful, comment)
	s.emitPulses()
	return ack
}

// DismissNotice descarta el aviso activo.
func (s *CaraService) DismissNotice(noticeID string) cara.ActionAck {
	ack := s.ctrl.DismissNotice(noticeID)
	s.emitPulses()
	return ack
}

// OpenNoticeLink abre el enlace «Qué cambió» del aviso activo (solo por clic).
func (s *CaraService) OpenNoticeLink(noticeID string) cara.ActionAck {
	return s.ctrl.OpenNoticeLink(noticeID)
}

// InstallPendingUpdate instala la actualización pendiente (1 clic).
func (s *CaraService) InstallPendingUpdate() cara.ActionAck {
	ack := s.ctrl.InstallPendingUpdate()
	s.emitPulses()
	return ack
}

// UpdateStyle aplica preferencias visuales.
func (s *CaraService) UpdateStyle(in cara.StyleInput) cara.ActionAck {
	ack := s.ctrl.UpdateStyle(in)
	s.emitPulses()
	return ack
}

// CompleteWizard finaliza el asistente inicial.
func (s *CaraService) CompleteWizard(in cara.WizardInput) cara.ActionAck {
	ack := s.ctrl.CompleteWizard(in)
	s.emitPulses()
	return ack
}

// TriggerDemoScene ejecuta una escena de demo.
func (s *CaraService) TriggerDemoScene(sceneSlug string) cara.ActionAck {
	ack := s.ctrl.TriggerDemoScene(sceneSlug)
	s.emitPulses()
	return ack
}

// StartDictation abre el dictado nativo de Windows 11 (Win + H) sobre el campo activo.
func (s *CaraService) StartDictation() bool {
	return cara.TriggerNativeDictation()
}

// emitPulses envía eventos de pulso a corner y card (#6608, #6619).
func (s *CaraService) emitPulses() {
	cornerPulse, cardPulse := s.ctrl.BuildPulseEvents()
	s.app.Event.Emit(cara.EventNamePulse, cornerPulse)
	s.app.Event.Emit(cara.EventNamePulse, cardPulse)
}
