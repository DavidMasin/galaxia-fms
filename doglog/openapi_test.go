package doglog

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type apiSchema struct {
	Ref        string               `json:"$ref"`
	Type       any                  `json:"type"`
	Properties map[string]apiSchema `json:"properties"`
	Required   []string             `json:"required"`
	Enum       []any                `json:"enum"`
	OneOf      []apiSchema          `json:"oneOf"`
}

func apiSchemas(t *testing.T) map[string]apiSchema {
	var api struct {
		Components struct {
			Schemas map[string]apiSchema `json:"schemas"`
		} `json:"components"`
		Paths map[string]map[string]any `json:"paths"`
	}
	require.NoError(t, json.Unmarshal([]byte(OpenAPI), &api))
	assert.Equal(t, []string{"/v1/changes", "/v1/runs"}, slices.Sorted(maps.Keys(api.Paths)))
	return api.Components.Schemas
}

// fields gives the JSON name of every field and the type that OpenAPI has for it.
func fields(of reflect.Type) (types map[string]string, required []string) {
	types = map[string]string{}
	for i := range of.NumField() {
		field := of.Field(i)
		if field.Anonymous {
			inner, more := fields(field.Type)
			maps.Copy(types, inner)
			required = append(required, more...)
			continue
		}
		name, options, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "-" {
			continue
		}
		if options != "omitempty" {
			required = append(required, name)
		}
		kind := field.Type
		if kind.Kind() == reflect.Pointer {
			kind = kind.Elem()
		}
		switch kind.Kind() {
		case reflect.Struct:
			types[name] = kind.Name()
		case reflect.Float64:
			types[name] = "number"
		case reflect.Int, reflect.Int64:
			types[name] = "integer"
		case reflect.Bool:
			types[name] = "boolean"
		default:
			types[name] = "string"
		}
	}
	return types, required
}

func (s apiSchema) name() string {
	if s.Ref != "" {
		return strings.Replace(s.Ref[strings.LastIndex(s.Ref, "/")+1:], "RunDetails", "Details", 1)
	}
	return s.Type.(string)
}

func compareFields(t *testing.T, of reflect.Type, api apiSchema, name string) {
	types, required := fields(of)
	want := map[string]string{}
	for field, s := range api.Properties {
		want[field] = s.name()
	}
	assert.Equal(t, want, types, name)
	assert.ElementsMatch(t, api.Required, required, name)
}

func TestTypesAreThoseOfTheOpenAPIFile(t *testing.T) {
	schemas := apiSchemas(t)
	compareFields(t, reflect.TypeFor[RunRef](), schemas["RunRef"], "RunRef")
	compareFields(t, reflect.TypeFor[FileRef](), schemas["FileRef"], "FileRef")
	compareFields(t, reflect.TypeFor[Details](), schemas["RunDetails"], "RunDetails")
	compareFields(t, reflect.TypeFor[Run](), schemas["Run"], "Run")

	file := schemas["File"]
	// A size is read as a number of any form and kept as a whole one.
	file.Properties["size"] = apiSchema{Type: "integer"}
	compareFields(t, reflect.TypeFor[File](), file, "File")

	ours := map[string]Change{}
	for _, change := range []Change{Add{}, Update{}, SetDetails{}, Move{}, Assign{}, Remove{}, RemoveRun{}} {
		raw, err := json.Marshal(change)
		require.NoError(t, err)
		var got struct{ Type string }
		require.NoError(t, json.Unmarshal(raw, &got))
		ours[got.Type] = change
	}
	var theirs []string
	for _, api := range schemas["Change"].OneOf {
		name := api.Properties["type"].Enum[0].(string)
		theirs = append(theirs, name)
		require.Contains(t, ours, name)
		delete(api.Properties, "type")
		api.Required = slices.DeleteFunc(api.Required, func(field string) bool { return field == "type" })
		compareFields(t, reflect.TypeOf(ours[name]), api, name)
	}
	assert.ElementsMatch(t, slices.Collect(maps.Keys(ours)), theirs)
}
