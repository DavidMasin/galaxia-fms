package pretend

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// Compare says in lines what is different between two OpenAPI files, whatever the order and the spaces in them.
func Compare(before, now []byte) ([]string, error) {
	var a, b any
	if err := json.Unmarshal(before, &a); err != nil {
		return nil, fmt.Errorf("the saved file is no JSON: %w", err)
	}
	if err := json.Unmarshal(now, &b); err != nil {
		return nil, fmt.Errorf("DogLog's file is no JSON: %w", err)
	}
	return differences(a, b, ""), nil
}

func differences(a, b any, place string) []string {
	var lines []string
	switch was := a.(type) {
	case map[string]any:
		is, ok := b.(map[string]any)
		if !ok {
			break
		}
		names := maps.Clone(was)
		maps.Copy(names, is)
		for _, name := range slices.Sorted(maps.Keys(names)) {
			old, had := was[name]
			new, has := is[name]
			at := place + "/" + name
			switch {
			case !had:
				lines = append(lines, "new:     "+at+" = "+short(new))
			case !has:
				lines = append(lines, "gone:    "+at)
			default:
				lines = append(lines, differences(old, new, at)...)
			}
		}
		return lines
	case []any:
		is, ok := b.([]any)
		if !ok {
			break
		}
		for i := range max(len(was), len(is)) {
			at := fmt.Sprintf("%s/%d", place, i)
			if kind := changeType(was, is, i); kind != "" {
				at = place + "/" + kind
			}
			switch {
			case i >= len(was):
				lines = append(lines, "new:     "+at+" = "+short(is[i]))
			case i >= len(is):
				lines = append(lines, "gone:    "+at)
			default:
				lines = append(lines, differences(was[i], is[i], at)...)
			}
		}
		return lines
	}
	if one, other := short(a), short(b); one != other {
		lines = append(lines, "changed: "+place+": "+one+" is now "+other)
	}
	return lines
}

// changeType names a change of the API by its type instead of its number in the list.
func changeType(was, is []any, i int) string {
	list := was
	if i >= len(was) {
		list = is
	}
	var kind struct {
		Properties struct {
			Type struct {
				Enum []string `json:"enum"`
			} `json:"type"`
		} `json:"properties"`
	}
	raw, _ := json.Marshal(list[i])
	if json.Unmarshal(raw, &kind) != nil || len(kind.Properties.Type.Enum) == 0 {
		return ""
	}
	return kind.Properties.Type.Enum[0]
}

func short(value any) string {
	raw, _ := json.Marshal(value)
	if runes := []rune(string(raw)); len(runes) > 160 {
		return string(runes[:160]) + "..."
	}
	return string(raw)
}
