package cara

import (
	_ "embed"
	"sync"

	"gato-cero-go/internal/probes"
	"gato-cero-go/internal/proto"
)

//go:embed sfx/purr.wav
var embeddedPurr []byte

//go:embed sfx/meow.wav
var embeddedMeow []byte

//go:embed sfx/chatter.wav
var embeddedChatter []byte

// Cooldowns exactos en milisegundos.
const (
	CooldownPurrMs    uint64 = 8000
	CooldownMeowMs    uint64 = 10000
	CooldownChatterMs uint64 = 25000
)

// TransitionSoundFor decide qué sonido orgánico corresponde al transicionar entre estados visuales.
// Idéntico a `transition_sound_for` de `ui_models.rs`.
func TransitionSoundFor(prev, next proto.VisualState, suppressHunt bool) (CatSound, bool) {
	if prev == next {
		return 0, false
	}
	switch next {
	case proto.VisualStateFish:
		return SoundPurr, true
	case proto.VisualStateHealthy:
		if prev == proto.VisualStateHunting || prev == proto.VisualStateNeedsHuman || prev == proto.VisualStateOffline {
			return SoundPurr, true
		}
		return 0, false
	case proto.VisualStateNeedsHuman:
		return SoundMeow, true
	case proto.VisualStateRecovering, proto.VisualStateHunting:
		if !suppressHunt {
			return SoundChatter, true
		}
		return 0, false
	default:
		return 0, false
	}
}

// SoundEngine es un motor de audio thread-safe que reproduce sonidos orgánicos del gato.
// Usa `probes.Clock` para cooldowns y `playWAVMemoryOS` para la reproducción real.
type SoundEngine struct {
	clk      probes.Clock
	mu       sync.Mutex
	lastPlay map[CatSound]uint64
	counts   map[CatSound]int
}

// NewSoundEngine crea un nuevo motor de audio.
// Si `clk` es nil, usa `probes.SystemClock{}`.
func NewSoundEngine(clk probes.Clock) *SoundEngine {
	if clk == nil {
		clk = probes.SystemClock{}
	}
	return &SoundEngine{
		clk:      clk,
		lastPlay: make(map[CatSound]uint64),
		counts:   make(map[CatSound]int),
	}
}

// Play reproduce `sound` si `enabled == true` y se respeta el cooldown.
func (e *SoundEngine) Play(sound CatSound, enabled bool) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.playLocked(sound, enabled, false)
}

// PlayImmediate reproduce `sound` ignorando el cooldown si `enabled == true`.
func (e *SoundEngine) PlayImmediate(sound CatSound, enabled bool) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.playLocked(sound, enabled, true)
}

// Stop detiene cualquier reproducción en curso.
func (e *SoundEngine) Stop() {
	stopWAVPlaybackOS()
}

// PlayCount devuelve cuántas veces se ha reproducido un sonido (para tests).
func (e *SoundEngine) PlayCount(sound CatSound) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.counts[sound]
}

func (e *SoundEngine) playLocked(sound CatSound, enabled bool, immediate bool) bool {
	if !enabled {
		return false
	}
	now := e.clk.NowMs()
	last, hasPlayed := e.lastPlay[sound]
	cooldown := cooldownFor(sound)

	if !immediate && hasPlayed && now < last+cooldown {
		return false
	}

	wav := e.wavFor(sound)
	if !playWAVMemoryOS(wav) {
		return false
	}

	e.lastPlay[sound] = now
	e.counts[sound]++
	return true
}

func cooldownFor(sound CatSound) uint64 {
	switch sound {
	case SoundPurr:
		return CooldownPurrMs
	case SoundMeow:
		return CooldownMeowMs
	case SoundChatter:
		return CooldownChatterMs
	default:
		return 0
	}
}

func (e *SoundEngine) wavFor(sound CatSound) []byte {
	switch sound {
	case SoundPurr:
		return embeddedPurr
	case SoundMeow:
		return embeddedMeow
	case SoundChatter:
		return embeddedChatter
	default:
		return nil
	}
}
