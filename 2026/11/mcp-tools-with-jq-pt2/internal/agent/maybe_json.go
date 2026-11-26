package agent

import (
	"encoding/json"
	"slices"

	"github.com/kellegous/poop"
)

type MaybeJSON struct {
	Content []byte
	IsJSON  bool
}

func maybeJSONFromString(content string) MaybeJSON {
	return maybeJSONFromBytes([]byte(content))
}

func maybeJSONFromBytes(content []byte) MaybeJSON {
	return MaybeJSON{
		Content: content,
		IsJSON:  json.Valid(content),
	}
}

func (m MaybeJSON) MarshalJSON() ([]byte, error) {
	if m.IsJSON {
		return m.Content, nil
	}
	return json.Marshal(string(m.Content))
}

func (s *MaybeJSON) UnmarshalJSON(data []byte) error {
	if !json.Valid(data) {
		return poop.Newf("invalid JSON: %s", data)
	}

	s.Content = slices.Clone(data)
	s.IsJSON = true
	return nil
}

func (m *MaybeJSON) Format() string {
	if m.IsJSON {
		b, err := json.MarshalIndent(json.RawMessage(m.Content), "", "  ")
		if err == nil {
			return string(b)
		}
	}
	return string(m.Content)
}
