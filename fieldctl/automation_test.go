package fieldctl

import (
	"github.com/DavidMasin/galaxia-fms/gamedef"
	"github.com/stretchr/testify/assert"
	"os"
	"testing"
)

func loadGame(t *testing.T, id string) *gamedef.Game {
	source, err := os.ReadFile("../games/" + id + "/game.yaml")
	assert.Nil(t, err)
	game, diagnostics := gamedef.Parse(source)
	if game == nil {
		t.Fatal(diagnostics)
	}
	return game
}

func TestBuiltInRecipesLoad(t *testing.T) {
	recipes, problems := LoadRecipes("")
	assert.Empty(t, problems)
	assert.GreaterOrEqual(t, len(recipes), 5)
}

func findRecipe(t *testing.T, id string) *Recipe {
	recipes, _ := LoadRecipes("")
	for _, recipe := range recipes {
		if recipe.Id == id {
			return recipe
		}
	}
	t.Fatalf("no recipe %s", id)
	return nil
}

func TestCountRecipe(t *testing.T) {
	game := loadGame(t, "ball-count")
	element := ""
	for _, candidate := range game.Elements {
		if candidate.Type == "counter" && candidate.EditableBy("device") && candidate.Scope == "alliance" {
			element = candidate.ID
		}
	}
	if element == "" {
		t.Skip("ball-count has no alliance counter")
	}
	bindings, err := findRecipe(t, "count").Render(map[string]any{
		"sensor":   map[string]any{"device": "beam-red-1", "channel": "beam", "type": "digital"},
		"element":  element,
		"alliance": "red",
		"phases":   []any{"auto"},
	}, game)
	assert.Nil(t, err)
	if assert.Len(t, bindings, 1) {
		binding := bindings[0]
		assert.Equal(t, "count-beam-red-1-beam", binding.ID)
		assert.Equal(t, 100, binding.MinIntervalMs)
		assert.Equal(t, []string{"auto"}, binding.Phases)
		assert.Equal(t, "increment", binding.Action.Op)
		assert.Equal(t, "red", binding.Action.Alliance)
	}
}

func TestRecipeAsksForWhatIsMissing(t *testing.T) {
	_, err := findRecipe(t, "start-button").Render(map[string]any{}, nil)
	if assert.NotNil(t, err) {
		assert.Contains(t, err.Error(), "Button")
	}
	button := map[string]any{"device": "box", "channel": "stop", "type": "digital", "safety": false}
	answers := map[string]any{"button": button, "station": "B2", "stop": "astop"}
	_, err = findRecipe(t, "station-stop").Render(answers, nil)
	if assert.NotNil(t, err) {
		assert.Contains(t, err.Error(), "safety channel")
	}
	button["safety"] = true
	bindings, err := findRecipe(t, "station-stop").Render(answers, nil)
	assert.Nil(t, err)
	assert.Equal(t, "astop-b2-box", bindings[0].ID)
	assert.Equal(t, "astop", bindings[0].Action.Field)
	assert.Equal(t, "B2", bindings[0].Action.Station)
}

func TestInstallRecipesKeepsChanges(t *testing.T) {
	dir := t.TempDir()
	assert.Nil(t, InstallRecipes(dir))
	assert.Nil(t, os.WriteFile(dir+"/count.yaml", []byte("title: Mine\nneeds: []\ninputs: []\n"), 0o644))
	assert.Nil(t, InstallRecipes(dir))
	data, _ := os.ReadFile(dir + "/count.yaml")
	assert.Contains(t, string(data), "Mine")
	recipes, problems := LoadRecipes(dir)
	assert.Empty(t, problems)
	assert.NotEmpty(t, recipes)
}

func TestStartGateRecipe(t *testing.T) {
	bindings, err := findRecipe(t, "start-gate").Render(map[string]any{
		"button": map[string]any{"device": "esp32-3c71bf", "channel": "button"},
	}, nil)
	assert.Nil(t, err)
	if assert.Len(t, bindings, 1) {
		assert.Equal(t, "start-gate-esp32-3c71bf-button", bindings[0].ID)
		assert.Equal(t, "start_gate", bindings[0].Action.Field)
		assert.Equal(t, 30, bindings[0].DebounceMs)
	}
}

func TestARecipeSavedAsYmlIsRead(t *testing.T) {
	dir := t.TempDir()
	assert.Nil(t, os.WriteFile(dir+"/mine.yml", []byte("title: Mine\nneeds: []\ninputs: []\n"), 0o644))
	recipes, problems := LoadRecipes(dir)
	assert.Empty(t, problems)
	if assert.Len(t, recipes, 1) {
		assert.Equal(t, "mine", recipes[0].Id)
	}
}
