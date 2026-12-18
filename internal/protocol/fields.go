package protocol

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
)

// Fields decodes one object into the provided destinations. Each named
// field must use the exact spelling and may appear at most once. Unlisted
// fields are ignored. Decoding consumes the map.
type Fields map[string]any

func (fields Fields) UnmarshalJSON(data []byte) error {
	return fields.decode(json.NewDecoder(bytes.NewReader(data)))
}

func (fields Fields) decode(dec *json.Decoder) error {
	if token, err := dec.Token(); err != nil || token != json.Delim('{') {
		return errors.New("youdu: expected JSON object")
	}
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := token.(string)
		if !ok {
			return errors.New("youdu: expected JSON field name")
		}
		var skip json.RawMessage
		var dst any = &skip
		for name, target := range fields {
			if !strings.EqualFold(key, name) {
				continue
			}
			if key != name || target == nil {
				return errors.New("youdu: ambiguous JSON field")
			}
			dst, fields[name] = target, nil
			break
		}
		if err := dec.Decode(dst); err != nil {
			return err
		}
	}
	if end, err := dec.Token(); err != nil || end != json.Delim('}') {
		return errors.New("youdu: incomplete JSON object")
	}
	return nil
}
