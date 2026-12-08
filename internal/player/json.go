package player

import "encoding/json"

// jsonUnmarshal is a tiny helper that unmarshals raw event data and reports
// whether it succeeded. Malformed payloads are ignored rather than fatal.
func jsonUnmarshal(data []byte, v any) bool {
	if len(data) == 0 {
		return false
	}
	return json.Unmarshal(data, v) == nil
}
