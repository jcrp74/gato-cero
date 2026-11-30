package store

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"gato-cero-go/internal/proto"
)

// ringRecord representa un registro serializado en el archivo del ring buffer.
type ringRecord struct {
	Delivered bool                 `json:"delivered"`
	SummaryEs string               `json:"summary_es"`
	Event     proto.TelemetryEvent `json:"event"`
}

// ringEntry empaqueta un registro con su tamaño en bytes en disco.
type ringEntry struct {
	record    ringRecord
	lineBytes int
}

// DiskRingBuffer implementa RingStore: buffer FIFO persistente acotado en disco (C2, C4, C8).
type DiskRingBuffer struct {
	mu           sync.Mutex
	path         string
	maxBytes     int
	entries      []ringEntry
	logicalBytes int
	diskBytes    int
	lastSeq      uint64
}

// Compile-time assertion que *DiskRingBuffer satisface RingStore.
var _ RingStore = (*DiskRingBuffer)(nil)

// OpenRingBuffer abre o crea un ring buffer acotado en `path` con tope `maxBytes`.
// Si `maxBytes < MinRingMaxBytes` se usa `MinRingMaxBytes`. Crea el directorio padre con 0o700.
func OpenRingBuffer(path string, maxBytes int) (*DiskRingBuffer, error) {
	if maxBytes < MinRingMaxBytes {
		maxBytes = MinRingMaxBytes
	}

	cleanPath := filepath.Clean(path) //nolint:gosec // G304: ruta local controlada por configuración
	if parent := filepath.Dir(cleanPath); parent != "." {
		if err := os.MkdirAll(parent, 0o700); err != nil {
			return nil, fmt.Errorf("store: crear directorio padre: %w", err)
		}
	}

	buf := &DiskRingBuffer{
		path:     cleanPath,
		maxBytes: maxBytes,
	}

	if _, err := os.Stat(cleanPath); err == nil {
		if err := buf.reloadFromDisk(); err != nil {
			return nil, fmt.Errorf("store: recargar ring buffer: %w", err)
		}
	} else {
		f, err := os.OpenFile(cleanPath, os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // G302: permisos 0o600
		if err != nil {
			return nil, fmt.Errorf("store: crear archivo ring: %w", err)
		}
		_ = f.Close()
	}

	return buf, nil
}

// Path devuelve la ruta del archivo del ring buffer.
func (b *DiskRingBuffer) Path() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.path
}

// MaxBytes devuelve el tope duro en bytes configurado.
func (b *DiskRingBuffer) MaxBytes() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.maxBytes
}

// LastSeq devuelve el último número de secuencia asignado.
func (b *DiskRingBuffer) LastSeq() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.lastSeq
}

// NextSeq asigna y devuelve el siguiente número de secuencia estrictamente monótono.
func (b *DiskRingBuffer) NextSeq() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lastSeq++
	return b.lastSeq
}

// DiskBytes devuelve el tamaño actual del archivo en disco en bytes (siempre <= MaxBytes).
func (b *DiskRingBuffer) DiskBytes() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	info, err := os.Stat(b.path)
	if err != nil {
		return b.diskBytes
	}
	return int(info.Size()) //nolint:gosec // G115: tamaño de archivo acotado por maxBytes
}

// Len devuelve la cantidad de entradas retenidas en el ring.
func (b *DiskRingBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.entries)
}

// PendingCount devuelve la cantidad de eventos aún no entregados.
func (b *DiskRingBuffer) PendingCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	count := 0
	for i := range b.entries {
		if !b.entries[i].record.Delivered {
			count++
		}
	}
	return count
}

// Push sanitiza (C4) y agrega un evento al ring buffer, desalojando lo necesario
// para que el tamaño en disco JAMÁS supere maxBytes (C2).
func (b *DiskRingBuffer) Push(ev proto.TelemetryEvent, summaryEs string) (proto.TelemetryEvent, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	sanitized := proto.SanitizeEvent(ev)
	if sanitized.Seq > b.lastSeq {
		b.lastSeq = sanitized.Seq
	}

	record := ringRecord{
		Delivered: false,
		SummaryEs: summaryEs,
		Event:     sanitized,
	}

	line, err := json.Marshal(&record)
	if err != nil {
		return proto.TelemetryEvent{}, fmt.Errorf("store: serializar registro: %w", err)
	}
	line = append(line, '\n')
	lineLen := len(line)

	if lineLen > b.maxBytes {
		return proto.TelemetryEvent{}, fmt.Errorf(
			"store: registro individual (%d bytes) excede maxBytes (%d)", lineLen, b.maxBytes,
		)
	}

	// Evict: prefer oldest delivered first, then oldest FIFO.
	evictedAny := false
	for b.logicalBytes+lineLen > b.maxBytes && len(b.entries) > 0 {
		evicted := false
		for i := range b.entries {
			if b.entries[i].record.Delivered {
				b.logicalBytes -= b.entries[i].lineBytes
				b.entries = append(b.entries[:i], b.entries[i+1:]...)
				evicted = true
				evictedAny = true
				break
			}
		}
		if !evicted {
			b.logicalBytes -= b.entries[0].lineBytes
			b.entries = b.entries[1:]
			evictedAny = true
		}
	}

	b.entries = append(b.entries, ringEntry{record: record, lineBytes: lineLen})
	b.logicalBytes += lineLen

	if evictedAny || b.diskBytes+lineLen > b.maxBytes {
		if err := b.compactToDisk(); err != nil {
			return proto.TelemetryEvent{}, fmt.Errorf("store: compactar en disco: %w", err)
		}
	} else {
		if err := b.appendToDisk(line); err != nil {
			return proto.TelemetryEvent{}, fmt.Errorf("store: escribir en disco: %w", err)
		}
		b.diskBytes += lineLen
	}

	return sanitized, nil
}

// PendingFIFO devuelve los eventos no entregados en orden estricto FIFO conservando EventID y Seq (C8).
func (b *DiskRingBuffer) PendingFIFO() []proto.TelemetryEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]proto.TelemetryEvent, 0)
	for i := range b.entries {
		if !b.entries[i].record.Delivered {
			out = append(out, b.entries[i].record.Event)
		}
	}
	return out
}

// MarkDelivered marca un evento como entregado por EventID y persiste el cambio en disco.
func (b *DiskRingBuffer) MarkDelivered(eventID string) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	changed := false
	for i := range b.entries {
		if b.entries[i].record.Event.EventID == eventID && !b.entries[i].record.Delivered {
			b.entries[i].record.Delivered = true
			newLine, err := json.Marshal(&b.entries[i].record)
			if err == nil {
				newLine = append(newLine, '\n')
				b.logicalBytes -= b.entries[i].lineBytes
				b.entries[i].lineBytes = len(newLine)
				b.logicalBytes += len(newLine)
			}
			changed = true
			break
		}
	}

	if changed {
		if err := b.compactToDisk(); err != nil {
			return false, fmt.Errorf("store: compactar tras MarkDelivered: %w", err)
		}
	}
	return changed, nil
}

// RecentSent devuelve hasta `limit` entradas más recientes (nueva primero) para transparencia pasiva.
func (b *DiskRingBuffer) RecentSent(limit int) []proto.SentHistoryItem {
	b.mu.Lock()
	defer b.mu.Unlock()

	n := len(b.entries)
	if limit > n {
		limit = n
	}
	out := make([]proto.SentHistoryItem, 0, limit)
	for i := n - 1; i >= 0 && len(out) < limit; i-- {
		e := &b.entries[i]
		sanitizedJSON, err := json.Marshal(e.record.Event)
		if err != nil {
			sanitizedJSON = json.RawMessage("null")
		}
		out = append(out, proto.SentHistoryItem{
			EventID:       e.record.Event.EventID,
			Seq:           e.record.Event.Seq,
			Timestamp:     e.record.Event.Timestamp,
			SummaryEs:     e.record.SummaryEs,
			Delivered:     e.record.Delivered,
			SanitizedJSON: sanitizedJSON,
		})
	}
	return out
}

// appendToDisk escribe una línea en modo append al archivo del ring.
func (b *DiskRingBuffer) appendToDisk(line []byte) error {
	f, err := os.OpenFile(b.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // G302: permisos 0o600
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	if _, err := f.Write(line); err != nil {
		return err
	}
	return f.Sync()
}

// compactToDisk reescribe el archivo completo con las entradas actuales, garantizando el tope maxBytes.
func (b *DiskRingBuffer) compactToDisk() error {
	var lines [][]byte
	total := 0
	for i := range b.entries {
		line, err := json.Marshal(&b.entries[i].record)
		if err != nil {
			return fmt.Errorf("store: serializar entrada %d: %w", i, err)
		}
		line = append(line, '\n')
		total += len(line)
		lines = append(lines, line)
	}

	// Enforce cap: drop oldest entries if total exceeds maxBytes.
	for total > b.maxBytes && len(b.entries) > 0 {
		b.entries = b.entries[1:]
		dropped := lines[0]
		lines = lines[1:]
		total -= len(dropped)
	}

	tmpPath := b.path + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // G302: permisos 0o600
	if err != nil {
		return err
	}
	for _, line := range lines {
		if _, err := f.Write(line); err != nil {
			_ = f.Close()
			_ = os.Remove(tmpPath)
			return err
		}
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	_ = f.Close()

	// Windows rename does not overwrite existing files; remove target first.
	_ = os.Remove(b.path)
	if err := os.Rename(tmpPath, b.path); err != nil {
		return err
	}

	b.logicalBytes = total
	b.diskBytes = total
	return nil
}

// reloadFromDisk lee el archivo existente y reconstruye el estado en memoria.
func (b *DiskRingBuffer) reloadFromDisk() error {
	f, err := os.Open(b.path) //nolint:gosec // G304: ruta local controlada por configuración
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	b.entries = nil
	b.logicalBytes = 0

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 256*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		trimmed := trimSpaceBytes(line)
		if len(trimmed) == 0 {
			continue
		}
		var record ringRecord
		if err := json.Unmarshal(trimmed, &record); err != nil {
			continue
		}
		record.Event = proto.SanitizeEvent(record.Event)
		if record.Event.Seq > b.lastSeq {
			b.lastSeq = record.Event.Seq
		}
		lineLen := len(trimmed) + 1
		b.entries = append(b.entries, ringEntry{record: record, lineBytes: lineLen})
		b.logicalBytes += lineLen
	}

	// Enforce strict cap even if file was externally tampered with or cap lowered.
	needsCompact := false
	for b.logicalBytes > b.maxBytes && len(b.entries) > 0 {
		b.logicalBytes -= b.entries[0].lineBytes
		b.entries = b.entries[1:]
		needsCompact = true
	}

	info, statErr := os.Stat(b.path)
	currentSize := 0
	if statErr == nil && info != nil {
		currentSize = int(info.Size()) //nolint:gosec // G115: tamaño de archivo acotado
	}

	if needsCompact || currentSize > b.maxBytes {
		return b.compactToDisk()
	}
	b.diskBytes = currentSize
	return nil
}

// trimSpaceBytes elimina espacios en blanco de los extremos de un slice de bytes.
func trimSpaceBytes(b []byte) []byte {
	start := 0
	end := len(b)
	for start < end && (b[start] == ' ' || b[start] == '\t' || b[start] == '\r' || b[start] == '\n') {
		start++
	}
	for end > start && (b[end-1] == ' ' || b[end-1] == '\t' || b[end-1] == '\r' || b[end-1] == '\n') {
		end--
	}
	return b[start:end]
}
