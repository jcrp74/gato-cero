package core

import (
	"gato-cero-go/internal/proto"
	"gato-cero-go/internal/store"
)

const maxDeferredNotices = 32

func (ci *coreInner) recordFishHistory(n proto.FishNotice, nowMs uint64) {
	if n.NoticeID == "" {
		return
	}
	for i := range ci.fishHistory {
		if ci.fishHistory[i].NoticeID == n.NoticeID {
			return
		}
	}
	item := proto.FishHistoryItem{
		NoticeID:    n.NoticeID,
		IssueID:     n.IssueID,
		Title:       n.Title,
		BodyEs:      n.BodyEs,
		DeliveredAt: n.CreatedAt,
		DeliveredMs: nowMs,
		Feedback:    "pending",
	}
	ci.fishHistory = append([]proto.FishHistoryItem{item}, ci.fishHistory...)
	ci.fishHistory = store.PruneFishHistory(ci.fishHistory, nowMs)
	_ = store.SaveFishHistory(ci.config.DataDir, ci.fishHistory, nowMs)
}

func (ci *coreInner) rateFishHistory(noticeID string, helpful bool, nowMs uint64) {
	if noticeID == "" {
		return
	}
	status := "still_broken"
	if helpful {
		status = "helpful"
	}
	changed := false
	for i := range ci.fishHistory {
		if ci.fishHistory[i].NoticeID == noticeID {
			ci.fishHistory[i].Feedback = status
			ci.fishHistory[i].RatedAt = proto.FormatUTCISO8601(nowMs)
			ci.fishHistory[i].RemindedOnce = true
			changed = true
			break
		}
	}
	if changed {
		_ = store.SaveFishHistory(ci.config.DataDir, ci.fishHistory, nowMs)
	}
}

func (ci *coreInner) markFishReminded(noticeID string, nowMs uint64) {
	if noticeID == "" {
		return
	}
	for i := range ci.fishHistory {
		if ci.fishHistory[i].NoticeID == noticeID && !ci.fishHistory[i].RemindedOnce {
			ci.fishHistory[i].RemindedOnce = true
			_ = store.SaveFishHistory(ci.config.DataDir, ci.fishHistory, nowMs)
			return
		}
	}
}

// pendingFishReminder devuelve un único recordatorio suave al cierre de jornada
// (cuando el usuario marca "Hoy cerré la tienda" o entra en horas tranquilas).
func (ci *coreInner) pendingFishReminder() *proto.FishHistoryItem {
	if !ci.prefs.StoreClosedToday && !ci.isQuietNow() {
		return nil
	}
	for i := range ci.fishHistory {
		if ci.fishHistory[i].Feedback == "pending" && !ci.fishHistory[i].RemindedOnce {
			cp := ci.fishHistory[i]
			return &cp
		}
	}
	return nil
}

func (ci *coreInner) shouldDeferClientNotice(kind proto.NoticeKind, ignoreHours bool) bool {
	if ignoreHours || ci.config.IgnorePeakHoursDemo || kind == proto.NoticeKindMaintenance {
		return false
	}
	if ci.prefs.PeakHoursRespect && ci.isPeakNow() {
		return true
	}
	return ci.isQuietNow()
}

func (ci *coreInner) deliverOrQueueNotice(
	noticeID string,
	issueID *uint64,
	title, bodyEs string,
	kind proto.NoticeKind,
	guideSteps []string,
	ignoreHours bool,
) proto.FishNotice {
	nowMs := ci.nowMs()
	deferNotice := ci.shouldDeferClientNotice(kind, ignoreHours)
	notice := proto.FishNotice{
		NoticeID:            noticeID,
		IssueID:             issueID,
		Title:               title,
		BodyEs:              bodyEs,
		Kind:                kind,
		GuideSteps:          guideSteps,
		CreatedAt:           proto.FormatUTCISO8601(nowMs),
		DeferredByPeakHours: deferNotice,
	}
	if issueID != nil && *issueID > 0 && ci.activeIssue != nil && ci.activeIssue.IssueID == *issueID {
		ci.activeIssue.Status = "deployed"
	}
	if !deferNotice {
		ci.activeNotice = &notice
		ci.recordFishHistory(notice, nowMs)
		return notice
	}
	if ci.activeNotice == nil {
		ci.activeNotice = &notice
		return notice
	}
	for i := range ci.pendingNotices {
		if ci.pendingNotices[i].NoticeID == noticeID {
			ci.pendingNotices[i] = notice
			return notice
		}
	}
	ci.pendingNotices = append(ci.pendingNotices, notice)
	if len(ci.pendingNotices) > maxDeferredNotices {
		ci.pendingNotices = ci.pendingNotices[len(ci.pendingNotices)-maxDeferredNotices:]
	}
	return notice
}

func (ci *coreInner) deferredNoticesCount() int {
	count := len(ci.pendingNotices)
	if ci.activeNotice != nil && ci.activeNotice.DeferredByPeakHours {
		count++
	}
	return count
}

func (ci *coreInner) promoteReadyNotices() {
	if ci.shouldDeferClientNotice(proto.NoticeKindFishDelivered, false) {
		return
	}
	if ci.activeNotice != nil && ci.activeNotice.DeferredByPeakHours {
		ci.activeNotice.DeferredByPeakHours = false
		ci.recordFishHistory(*ci.activeNotice, ci.nowMs())
		return
	}
	if ci.activeNotice == nil && len(ci.pendingNotices) > 0 {
		next := ci.pendingNotices[0]
		ci.pendingNotices = ci.pendingNotices[1:]
		next.DeferredByPeakHours = false
		ci.activeNotice = &next
		ci.recordFishHistory(next, ci.nowMs())
	}
}
