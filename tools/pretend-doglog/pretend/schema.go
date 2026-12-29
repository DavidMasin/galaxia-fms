package pretend

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
)

// The checks come from DogLog's own description and not from the types of our client, so that a mistake in those is
// refused here as the real Cloud would refuse it.

type schema struct {
	Ref                  string            `json:"$ref"`
	Type                 any               `json:"type"`
	Properties           map[string]schema `json:"properties"`
	Required             []string          `json:"required"`
	AdditionalProperties *bool             `json:"additionalProperties"`
	Enum                 []any             `json:"enum"`
	OneOf                []schema          `json:"oneOf"`
	Items                *schema           `json:"items"`
	MaxItems             *int              `json:"maxItems"`
	Minimum              *float64          `json:"minimum"`
	Maximum              *float64          `json:"maximum"`
}

type description struct {
	Components struct {
		Schemas map[string]schema `json:"schemas"`
	} `json:"components"`
	Paths map[string]map[string]struct {
		RequestBody struct {
			Content map[string]struct {
				Schema schema `json:"schema"`
			} `json:"content"`
		} `json:"requestBody"`
	} `json:"paths"`
}

func readDescription(openAPI string) (*description, error) {
	var d description
	if err := json.Unmarshal([]byte(openAPI), &d); err != nil {
		return nil, err
	}
	return &d, nil
}

func (d *description) changesBody() schema {
	return d.Paths["/v1/changes"]["post"].RequestBody.Content["application/json"].Schema
}

// check gives "" or what is wrong, beginning with the place, such as "changes.3.offset: must be number".
func (d *description) check(s schema, value any, place string) string {
	if s.Ref != "" {
		return d.check(d.Components.Schemas[s.Ref[strings.LastIndex(s.Ref, "/")+1:]], value, place)
	}
	if len(s.OneOf) > 0 {
		return d.checkOneOf(s.OneOf, value, place)
	}
	wrong := func(format string, args ...any) string {
		if place == "" {
			return fmt.Sprintf(format, args...)
		}
		return place + ": " + fmt.Sprintf(format, args...)
	}
	if name, ok := s.Type.(string); ok && !isType(name, value) {
		return wrong("must be %s", name)
	}
	if len(s.Enum) > 0 && !slices.Contains(s.Enum, value) {
		return wrong("must be one of %v", s.Enum)
	}
	switch v := value.(type) {
	case float64:
		if s.Minimum != nil && v < *s.Minimum || s.Maximum != nil && v > *s.Maximum {
			return wrong("is out of range")
		}
	case []any:
		if s.MaxItems != nil && len(v) > *s.MaxItems {
			return wrong("must not have more than %d items", *s.MaxItems)
		}
		if s.Items != nil {
			for i, one := range v {
				if message := d.check(*s.Items, one, fmt.Sprintf("%s.%d", place, i)); message != "" {
					return message
				}
			}
		}
	case map[string]any:
		for _, name := range s.Required {
			if _, ok := v[name]; !ok {
				return strings.TrimPrefix(place+"."+name, ".") + ": is required"
			}
		}
		names := make([]string, 0, len(v))
		for name := range v {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			property, ok := s.Properties[name]
			if !ok {
				if s.AdditionalProperties != nil && !*s.AdditionalProperties {
					// The place of an unknown field ends with its name. (http.ts, defaultHook)
					return "Fields the API has no use for: " + strings.TrimPrefix(place+"."+name, ".")
				}
				continue
			}
			if message := d.check(property, v[name], strings.TrimPrefix(place+"."+name, ".")); message != "" {
				return message
			}
		}
	}
	return ""
}

// checkOneOf goes by the field "type", which every change has.
func (d *description) checkOneOf(kinds []schema, value any, place string) string {
	object, ok := value.(map[string]any)
	if !ok {
		return place + ": must be object"
	}
	for _, kind := range kinds {
		if slices.Contains(kind.Properties["type"].Enum, object["type"]) {
			return d.check(kind, value, place)
		}
	}
	return place + ".type: is no change that the API knows"
}

func isType(name string, value any) bool {
	switch v := value.(type) {
	case string:
		return name == "string"
	case bool:
		return name == "boolean"
	case float64:
		return name == "number" || name == "integer" && v == math.Trunc(v)
	case []any:
		return name == "array"
	case map[string]any:
		return name == "object"
	}
	return name == "null"
}
