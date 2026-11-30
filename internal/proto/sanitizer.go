package proto

// Sanitizador de lista blanca (C4: guardián de datos en origen). Puerto de oracle/gato-proto/src/sanitizer.rs.

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Valores posibles (maxURLPathChars y siguientes).
const (
	maxURLPathChars = 40
	maxTextChars    = 160
	maxJSONDepth    = 16
	maxJSONKeys     = 64
	maxKeyChars     = 40
	redactedToken   = "[REDACTED]"
)

func truncateChars(s string, maxChars int) string {
	if utf8.RuneCountInString(s) <= maxChars {
		return s
	}
	r := []rune(s)
	return string(r[:maxChars])
}

func isSensitivePathSegment(seg string) bool {
	if seg == "" {
		return false
	}
	if strings.Contains(seg, "@") {
		return true
	}
	digits, alpha, hyphens, hexOnly := 0, 0, 0, true
	for i := 0; i < len(seg); i++ {
		b := seg[i]
		isDigit := b >= '0' && b <= '9'
		isAlpha := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
		isHex := isDigit || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
		switch {
		case isDigit:
			digits++
		case isAlpha:
			alpha++
		}
		if b == '-' {
			hyphens++
		} else if !isHex {
			hexOnly = false
		}
	}
	if digits >= 6 {
		return true
	}
	if len(seg) == 36 && hyphens == 4 && hexOnly {
		return true
	}
	if len(seg) >= 16 {
		return true
	}
	return len(seg) >= 10 && digits >= 3 && alpha >= 2
}

// SanitizeURLPath quita esquema, host, query y fragmento, enmascara IDs como ":id" y corta a 40 caracteres.
func SanitizeURLPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "/"
	}
	noQuery, _, _ := strings.Cut(trimmed, "#")
	noQuery, _, _ = strings.Cut(noQuery, "?")

	pathPart := noQuery
	if i := strings.Index(noQuery, "://"); i >= 0 {
		after := noQuery[i+3:]
		if s := strings.IndexByte(after, '/'); s >= 0 {
			pathPart = after[s:]
		} else {
			pathPart = "/"
		}
	} else if after, ok := strings.CutPrefix(noQuery, "//"); ok {
		if s := strings.IndexByte(after, '/'); s >= 0 {
			pathPart = after[s:]
		} else {
			pathPart = "/"
		}
	} else if !strings.HasPrefix(noQuery, "/") {
		if s := strings.IndexByte(noQuery, '/'); s >= 0 {
			if first := noQuery[:s]; strings.ContainsAny(first, ".:") {
				pathPart = noQuery[s:]
			}
		} else if strings.Contains(noQuery, ".") && !strings.HasPrefix(noQuery, ".") {
			pathPart = "/"
		}
	}

	var clean []string
	for _, seg := range strings.Split(pathPart, "/") {
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		if isSensitivePathSegment(seg) {
			clean = append(clean, ":id")
		} else {
			clean = append(clean, seg)
		}
	}
	if len(clean) == 0 {
		return "/"
	}

	var sb strings.Builder
	n := 0
	for _, seg := range clean {
		needed := 1 + utf8.RuneCountInString(seg)
		if n+needed <= maxURLPathChars {
			sb.WriteByte('/')
			sb.WriteString(seg)
			n += needed
			continue
		}
		if n == 0 {
			sb.WriteByte('/')
			sb.WriteString(truncateChars(seg, maxURLPathChars-1))
		} else if rem := maxURLPathChars - n; rem > 1 {
			sb.WriteByte('/')
			sb.WriteString(truncateChars(seg, rem-1))
		}
		break
	}
	return truncateChars(sb.String(), maxURLPathChars)
}

func sanitizeJSONKey(key string) string {
	if isSensitivePathSegment(key) {
		return ":id"
	}
	return truncateChars(key, maxKeyChars)
}

func skeleton(v any, depth int) any {
	if depth >= maxJSONDepth {
		return "truncated"
	}
	switch t := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case json.Number, float64:
		return "number"
	case string:
		return "string"
	case []any:
		if len(t) == 0 {
			return []any{}
		}
		rep := t[0]
		for _, item := range t {
			if item != nil {
				rep = item
				break
			}
		}
		return []any{skeleton(rep, depth+1)}
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if len(keys) > maxJSONKeys {
			keys = keys[:maxJSONKeys]
		}
		out := make(map[string]any, len(keys))
		for _, k := range keys {
			out[sanitizeJSONKey(k)] = skeleton(t[k], depth+1)
		}
		return out
	default:
		return "null"
	}
}

// SanitizeJSONSkeleton conserva solo claves y tipos JSON; ningún valor real.
// Una entrada inválida produce el esqueleto "string" en vez de filtrar su contenido.
func SanitizeJSONSkeleton(raw json.RawMessage) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return json.RawMessage(`"string"`)
	}
	out, err := json.Marshal(skeleton(v, 0))
	if err != nil {
		return json.RawMessage(`"string"`)
	}
	return out
}

func isASCIIDigitRune(r rune) bool {
	return r >= '0' && r <= '9'
}

func isASCIIHexDigitByte(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func looksLikeURL(token string) bool {
	lower := strings.ToLower(token)
	return strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "ftp://") ||
		strings.HasPrefix(lower, "ws://") ||
		strings.HasPrefix(lower, "wss://") ||
		strings.HasPrefix(lower, "www.") ||
		strings.Contains(lower, "://")
}

func looksLikeEmail(token string) bool {
	stripped := strings.TrimFunc(token, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) &&
			r != '@' && r != '.' && r != '_' && r != '+' && r != '-'
	})
	at := strings.IndexByte(stripped, '@')
	if at < 0 {
		return false
	}
	local := stripped[:at]
	domain := stripped[at+1:]
	return local != "" &&
		strings.Contains(domain, ".") &&
		!strings.HasPrefix(domain, ".") &&
		!strings.HasSuffix(domain, ".")
}

func looksLikeSecretToken(token string) bool {
	clean := strings.Trim(token, ",.;:!?()[]{}\"'")
	if clean == "" {
		return false
	}
	lower := strings.ToLower(clean)
	if strings.HasPrefix(lower, "eyj") ||
		strings.HasPrefix(lower, "ghp_") ||
		strings.HasPrefix(lower, "gho_") ||
		strings.HasPrefix(lower, "github_pat_") ||
		strings.HasPrefix(lower, "sk_") ||
		strings.HasPrefix(lower, "pk_") ||
		strings.HasPrefix(lower, "tok_") ||
		strings.HasPrefix(lower, "bearer_") ||
		strings.HasPrefix(lower, "xoxb-") ||
		strings.HasPrefix(lower, "aiza") {
		return len(clean) >= 10
	}
	if eq := strings.IndexByte(clean, '='); eq >= 0 {
		k := strings.ToLower(clean[:eq])
		if strings.Contains(k, "token") ||
			strings.Contains(k, "secret") ||
			strings.Contains(k, "key") ||
			strings.Contains(k, "pass") ||
			strings.Contains(k, "auth") ||
			strings.Contains(k, "session") ||
			strings.Contains(k, "store_id") ||
			strings.Contains(k, "cookie") {
			return true
		}
	}
	digits, hex, hyphens, hexOrHyphen := 0, 0, 0, true
	for i := 0; i < len(clean); i++ {
		b := clean[i]
		if b >= '0' && b <= '9' {
			digits++
		}
		if isASCIIHexDigitByte(b) {
			hex++
		} else if b == '-' {
			hyphens++
		} else {
			hexOrHyphen = false
		}
	}
	if len(clean) >= 16 && hex == len(clean) {
		return true
	}
	if len(clean) >= 20 && digits >= 3 {
		return true
	}
	return len(clean) == 36 && hyphens == 4 && hexOrHyphen
}

func redactDigitSequences(input string) string {
	chars := []rune(input)
	n := len(chars)
	var out strings.Builder
	out.Grow(len(input))

	for i := 0; i < n; {
		startsNumber := isASCIIDigitRune(chars[i]) ||
			(chars[i] == '+' && i+1 < n && isASCIIDigitRune(chars[i+1])) ||
			(chars[i] == '(' && i+1 < n && isASCIIDigitRune(chars[i+1]))

		if startsNumber {
			j := i
			digitCount := 0
			lastDigitPos := i

			for j < n {
				c := chars[j]
				if isASCIIDigitRune(c) {
					digitCount++
					lastDigitPos = j
					j++
				} else if c == ' ' || c == '-' || c == '.' || c == '(' || c == ')' || c == '+' {
					nextHasDigit := (j+1 < n && isASCIIDigitRune(chars[j+1])) ||
						(j+2 < n && (chars[j+1] == ' ' || chars[j+1] == '(' || chars[j+1] == ')' || chars[j+1] == '-') && isASCIIDigitRune(chars[j+2]))
					if nextHasDigit {
						j++
					} else {
						break
					}
				} else {
					break
				}
			}

			if digitCount >= 7 {
				out.WriteString(redactedToken)
				i = lastDigitPos + 1
				continue
			}
		}

		out.WriteRune(chars[i])
		i++
	}

	return out.String()
}

// SanitizeText limpia texto libre (p. ej. user_note): redacta correos, URLs, tokens, teléfonos (>=7 dígitos)
// y DNI/RUC (8-11 dígitos) con "[REDACTED]", normaliza espacios/controles y trunca a <= 160 caracteres.
func SanitizeText(input string) string {
	var norm strings.Builder
	norm.Grow(len(input))
	for _, r := range input {
		if unicode.IsControl(r) {
			norm.WriteByte(' ')
		} else {
			norm.WriteRune(r)
		}
	}

	rawTokens := strings.Fields(norm.String())
	tokensOut := make([]string, 0, len(rawTokens))
	prevWasBearer := false
	for _, rawTok := range rawTokens {
		lower := strings.ToLower(rawTok)
		if prevWasBearer {
			prevWasBearer = false
			tokensOut = append(tokensOut, redactedToken)
			continue
		}
		if lower == "bearer" || lower == "token:" || lower == "apikey:" || lower == "password:" {
			prevWasBearer = true
			tokensOut = append(tokensOut, rawTok)
			continue
		}
		if looksLikeURL(rawTok) || looksLikeEmail(rawTok) || looksLikeSecretToken(rawTok) {
			tokensOut = append(tokensOut, redactedToken)
		} else {
			tokensOut = append(tokensOut, rawTok)
		}
	}

	joined := strings.Join(tokensOut, " ")
	digitsRedacted := redactDigitSequences(joined)
	return truncateChars(strings.TrimSpace(digitsRedacted), maxTextChars)
}

func sanitizeIdentifier(raw string, maxLen int) string {
	var b strings.Builder
	count := 0
	for _, r := range raw {
		isASCIIAlnum := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if isASCIIAlnum || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
			count++
			if count >= maxLen {
				break
			}
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}

// SanitizeEvent aplica el pase completo de lista blanca C4 a un TelemetryEvent, garantizando cero PII.
func SanitizeEvent(ev TelemetryEvent) TelemetryEvent {
	ev.SchemaVersion = TelemetrySchemaVersion
	ev.NodeID = sanitizeIdentifier(ev.NodeID, 64)
	ev.AgentVersion = sanitizeIdentifier(ev.AgentVersion, 32)

	if ev.Incident != nil {
		inc := *ev.Incident
		sanitized := IncidentPayload{
			Code: inc.Code,
			App:  strings.ToLower(sanitizeIdentifier(inc.App, 32)),
		}
		if inc.ExtensionVersion != nil {
			v := sanitizeIdentifier(*inc.ExtensionVersion, 32)
			sanitized.ExtensionVersion = &v
		}
		if inc.UserNote != nil {
			n := SanitizeText(*inc.UserNote)
			sanitized.UserNote = &n
		}
		if inc.URLPath != nil {
			p := SanitizeURLPath(*inc.URLPath)
			sanitized.URLPath = &p
		}
		if inc.CaptureShape != nil {
			s := SanitizeJSONSkeleton(*inc.CaptureShape)
			sanitized.CaptureShape = &s
		}
		ev.Incident = &sanitized
	}

	return ev
}
