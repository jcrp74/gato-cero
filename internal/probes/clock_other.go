//go:build !windows

package probes

import "time"

// localHourMinuteOS devuelve la hora y minuto actuales en UTC como fallback
// para plataformas no-Windows (pruebas, compilación cruzada).
func localHourMinuteOS() (uint8, uint8) {
	now := time.Now().UTC()
	return uint8(now.Hour()), uint8(now.Minute()) //nolint:gosec // G115: rango verificado (0-23, 0-59)
}
