package parser

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// Shot uploads carry the tablet's whole settings dictionary, which
// includes personal and account data that has nothing to do with the
// shot: the owner's name, Bluetooth addresses of the machine and scale,
// the machine serial number, and the Decent account login (email plus an
// encrypted password). RedactPayload blanks those values so a stored copy
// of an upload can be kept for debugging without keeping the secrets.

// IsSensitiveSetting reports whether a de1app settings/machine key holds
// personal or account data rather than shot data.
func IsSensitiveSetting(key string) bool {
	k := strings.ToLower(key)
	switch k {
	case "my_name", "drinker_name", "serial_number":
		return true
	}
	if strings.HasPrefix(k, "decent_login") {
		return true
	}
	for _, frag := range []string{"bluetooth_address", "bluetooth_name", "password", "email", "username", "token", "secret"} {
		if strings.Contains(k, frag) {
			return true
		}
	}
	return false
}

// macAddress matches Bluetooth/MAC addresses, which the app also embeds
// in key names (for example scale_period_<address>).
var macAddress = regexp.MustCompile(`(?i)[0-9a-f]{2}(?::[0-9a-f]{2}){5}`)

const macPlaceholder = "00:00:00:00:00:00"

// RedactPayload returns a copy of raw with sensitive setting values
// blanked and MAC addresses replaced, in both the JSON and the classic
// Tcl .shot formats. Shot data (series, profile, bean/grinder metadata)
// is untouched, and the result is idempotent. JSON documents are
// re-encoded; anything else is rewritten line by line.
func RedactPayload(raw []byte) []byte {
	trimmed := bytes.TrimLeft(raw, " \t\r\n\uFEFF")
	if bytes.HasPrefix(trimmed, []byte("{")) {
		if out, ok := redactJSON(trimmed); ok {
			return out
		}
	}
	s := macAddress.ReplaceAllString(string(raw), macPlaceholder)
	return []byte(redactTclLines(s))
}

func redactJSON(raw []byte) ([]byte, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, false
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(redactValue(doc)); err != nil {
		return nil, false
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), true
}

func redactValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			key := macAddress.ReplaceAllString(k, macPlaceholder)
			switch val.(type) {
			case map[string]any, []any:
				out[key] = redactValue(val)
			default:
				if IsSensitiveSetting(k) {
					out[key] = ""
				} else {
					out[key] = redactValue(val)
				}
			}
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = redactValue(val)
		}
		return out
	case string:
		return macAddress.ReplaceAllString(t, macPlaceholder)
	default:
		return v
	}
}

// redactTclLines blanks "key value" lines of the Tcl settings/machine
// blocks, including braced values that continue over several lines.
func redactTclLines(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		body, cr := strings.CutSuffix(line, "\r")
		trimmed := strings.TrimLeft(body, " \t")
		indent := body[:len(body)-len(trimmed)]
		key, rest, ok := strings.Cut(trimmed, " ")
		if !ok || !IsSensitiveSetting(key) || strings.TrimSpace(rest) == "{}" {
			out = append(out, line)
			continue
		}
		// Skip continuation lines of a multi-line braced value.
		depth := strings.Count(rest, "{") - strings.Count(rest, "}")
		for depth > 0 && i+1 < len(lines) {
			i++
			depth += strings.Count(lines[i], "{") - strings.Count(lines[i], "}")
		}
		redacted := indent + key + " {}"
		if cr {
			redacted += "\r"
		}
		out = append(out, redacted)
	}
	return strings.Join(out, "\n")
}
