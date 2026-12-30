package products

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

type sizeGuide struct {
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
	Note    string     `json:"note"`
}

func normalizeSizeGuide(guide *sizeGuide) (json.RawMessage, error) {
	if guide == nil {
		return json.RawMessage("null"), nil
	}
	invalid := errors.New("invalid size guide")
	note := strings.TrimSpace(guide.Note)
	if len(guide.Columns) > 8 || len(guide.Rows) > 50 || !validGuideText(note, 2000) {
		return nil, invalid
	}
	result := sizeGuide{Columns: []string{}, Rows: [][]string{}, Note: note}
	for _, name := range guide.Columns {
		name = strings.TrimSpace(name)
		if name == "" || !validGuideText(name, 80) {
			return nil, invalid
		}
		result.Columns = append(result.Columns, name)
	}
	for _, row := range guide.Rows {
		if len(row) != len(result.Columns)+1 {
			return nil, invalid
		}
		values := make([]string, len(row))
		hasMeasurement := false
		for i, value := range row {
			values[i] = strings.TrimSpace(value)
			if !validGuideText(values[i], 80) {
				return nil, invalid
			}
			hasMeasurement = hasMeasurement || (i > 0 && values[i] != "")
		}
		if values[0] == "" || !hasMeasurement {
			return nil, invalid
		}
		result.Rows = append(result.Rows, values)
	}
	if len(result.Rows) == 0 {
		result.Columns = []string{}
		if note == "" {
			return json.RawMessage("null"), nil
		}
	}
	return json.Marshal(result)
}

func validGuideText(value string, limit int) bool {
	return utf8.RuneCountInString(value) <= limit && !strings.ContainsRune(value, 0)
}
