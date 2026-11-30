//go:build !windows

package cara

// TriggerNativeDictation es un no-op fuera de Windows.
func TriggerNativeDictation() bool {
	return false
}
