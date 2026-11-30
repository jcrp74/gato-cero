package store

import (
	"encoding/json"
	"os"
	"path/filepath"

	"gato-cero-go/internal/proto"
)

const (
	// FishHistoryFileName es el archivo local donde se guarda el histórico de pescados/soluciones.
	FishHistoryFileName = "fish_history.json"
	// FishHistoryTTLMs es la retención máxima de 30 días en milisegundos.
	FishHistoryTTLMs uint64 = 30 * 24 * 60 * 60 * 1000
	// FishHistoryMaxItems acota el tamaño en disco independientemente del volumen.
	FishHistoryMaxItems = 50
)

// LoadFishHistory carga y poda entradas con más de 30 días desde dataDir/fish_history.json.
func LoadFishHistory(dataDir string, nowMs uint64) []proto.FishHistoryItem {
	path := filepath.Join(dataDir, FishHistoryFileName)
	data, err := os.ReadFile(path) //nolint:gosec // G304: ruta local controlada por configuración
	if err != nil {
		return nil
	}
	var items []proto.FishHistoryItem
	if err := json.Unmarshal(data, &items); err != nil {
		return nil
	}
	return PruneFishHistory(items, nowMs)
}

// PruneFishHistory descarta entradas mayores a 30 días y mantiene como máximo FishHistoryMaxItems
// ordenadas de más reciente a más antigua.
func PruneFishHistory(items []proto.FishHistoryItem, nowMs uint64) []proto.FishHistoryItem {
	if len(items) == 0 {
		return nil
	}
	cutoff := uint64(0)
	if nowMs > FishHistoryTTLMs {
		cutoff = nowMs - FishHistoryTTLMs
	}
	kept := make([]proto.FishHistoryItem, 0, len(items))
	for _, it := range items {
		if it.NoticeID == "" {
			continue
		}
		if cutoff > 0 && it.DeliveredMs > 0 && it.DeliveredMs < cutoff {
			continue
		}
		kept = append(kept, it)
		if len(kept) >= FishHistoryMaxItems {
			break
		}
	}
	return kept
}

// SaveFishHistory escribe atómicamente el histórico podado en dataDir/fish_history.json.
func SaveFishHistory(dataDir string, items []proto.FishHistoryItem, nowMs uint64) error {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	pruned := PruneFishHistory(items, nowMs)
	if pruned == nil {
		pruned = []proto.FishHistoryItem{}
	}
	data, err := json.MarshalIndent(pruned, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := filepath.Join(dataDir, FishHistoryFileName+".tmp")
	finalPath := filepath.Join(dataDir, FishHistoryFileName)
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil { //nolint:gosec // G304: ruta local controlada
		return err
	}
	if err := os.Remove(finalPath); err != nil && !os.IsNotExist(err) {
		_ = os.Remove(tmpPath) //nolint:gosec // G304: ruta local controlada
		return err
	}
	if err := os.Rename(tmpPath, finalPath); err != nil { //nolint:gosec // G304: ruta local controlada
		_ = os.Remove(tmpPath) //nolint:gosec // G304: ruta local controlada
		return err
	}
	return nil
}
