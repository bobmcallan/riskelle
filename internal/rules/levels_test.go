package rules

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/bobmcallan/riskelle/internal/score"
)

func edges(pairs ...any) []score.LevelEdge {
	var out []score.LevelEdge
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, score.LevelEdge{Min: pairs[i].(int), Level: score.Level(pairs[i+1].(string))})
	}
	return out
}

// TestParseLevels pins which level bands .risk/rules.json may set: two (Low,
// High) or three (Low, Medium, High) edges ascending strictly from 0 to at
// most 100; anything else is refused naming the field and index.
func TestParseLevels(t *testing.T) {
	for _, tt := range []struct {
		in      string
		want    []score.LevelEdge
		wantErr string
	}{
		{`{"levels":[{"min":0,"level":"Low"},{"min":20,"level":"High"}]}`, edges(0, "Low", 20, "High"), ""},
		{`{"levels":[{"min":0,"level":"Low"},{"min":11,"level":"Medium"},{"min":71,"level":"High"}]}`, edges(0, "Low", 11, "Medium", 71, "High"), ""},
		{`{"levels":[{"min":0,"level":"Low"},{"min":100,"level":"High"}]}`, edges(0, "Low", 100, "High"), ""},
		{`{"Levels":[{"min":0,"level":"Low"},{"min":20,"level":"High"}]}`, edges(0, "Low", 20, "High"), ""},
		{`{"levels":[{"min":0,"level":"Low"},{"min":20,"level":"High"}],"consequence_classes":{"g":{"paths":["x"],"floor":"Medium"}}}`, edges(0, "Low", 20, "High"), ""},
		{`{"levels":[]}`, nil, "levels: 0 edges refused: want two (Low, High) or three (Low, Medium, High)"},
		{`{"levels":null}`, nil, "levels: 0 edges refused"},
		{`{"levels":[{"min":0,"level":"Low"}]}`, nil, "levels: 1 edges refused"},
		{`{"levels":[{"min":0,"level":"Low"},{"min":5,"level":"Medium"},{"min":10,"level":"High"},{"min":20,"level":"High"}]}`, nil, "levels: 4 edges refused"},
		{`{"levels":[{"min":5,"level":"Low"},{"min":20,"level":"High"}]}`, nil, "levels[0]: min 5 refused: the first edge starts at 0"},
		{`{"levels":[{"min":0,"level":"Low"},{"min":20,"level":"Medium"},{"min":20,"level":"High"}]}`, nil, "levels[2]: min 20 refused: not above levels[1] min 20"},
		{`{"levels":[{"min":0,"level":"Low"},{"min":30,"level":"Medium"},{"min":15,"level":"High"}]}`, nil, "levels[2]: min 15 refused: not above levels[1] min 30"},
		{`{"levels":[{"min":0,"level":"Low"},{"min":101,"level":"High"}]}`, nil, "levels[1]: min 101 refused: at most 100"},
		{`{"levels":[{"min":0,"level":"Low"},{"min":20,"level":"Critical"}]}`, nil, `levels[1]: level "Critical" refused: want Low, High or Low, Medium, High in that order`},
		{`{"levels":[{"min":0,"level":"Low"},{"min":20,"level":"medium"},{"min":40,"level":"High"}]}`, nil, `levels[1]: level "medium" refused`},
		{`{"levels":[{"min":0,"level":"Low"},{"min":20,"level":"High"},{"min":40,"level":"Medium"}]}`, nil, `levels[1]: level "High" refused`},
		{`{"levels":[{"min":0,"level":"High"},{"min":20,"level":"Low"}]}`, nil, `levels[0]: level "High" refused`},
		{`{"levels":[{"min":0,"level":"Low"},{"min":20,"level":"Medium"}]}`, nil, `levels[1]: level "Medium" refused`},
		{`{"levels":[{"min":0,"level":"Low","points":1},{"min":20,"level":"High"}]}`, nil, `unknown field "points"`},
	} {
		f, err := Parse([]byte(tt.in))
		if tt.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Parse(%s) error = %v, want it to contain %q", tt.in, err, tt.wantErr)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(f.Levels, tt.want) {
			t.Errorf("Parse(%s) = %+v, %v, want levels %+v", tt.in, f.Levels, err, tt.want)
		}
	}
}

// TestApplyLevels pins that a file's levels replace the built-in edges with a
// copy, that no levels keeps the built-in edges, and that the rules hash
// tells them apart.
func TestApplyLevels(t *testing.T) {
	three := File{Levels: edges(0, "Low", 11, "Medium", 71, "High")}
	got := Apply(score.Default(), three)
	if !reflect.DeepEqual(got.Levels, three.Levels) {
		t.Fatalf("levels %+v, want %+v", got.Levels, three.Levels)
	}
	three.Levels[1].Min = 50
	if got.Levels[1].Min != 11 {
		t.Error("the effective rules alias the file's levels")
	}
	if def := Apply(score.Default(), File{}); !reflect.DeepEqual(def.Levels, score.Default().Levels) {
		t.Errorf("no levels: %+v, want the built-in %+v", def.Levels, score.Default().Levels)
	}
	hashes := map[string]bool{}
	for _, f := range []File{{}, {Levels: edges(0, "Low", 11, "Medium", 71, "High")}, {Levels: edges(0, "Low", 30, "High")}} {
		hashes[Hash(Apply(score.Default(), f))] = true
	}
	if len(hashes) != 3 {
		t.Errorf("%d distinct hashes, want 3", len(hashes))
	}
	a, _ := Parse([]byte(`{"levels":[{"min":0,"level":"Low"},{"min":20,"level":"High"}]}`))
	b, _ := Parse([]byte(`{"levels":[{"min":0,"level":"Low"},{"min":20,"level":"High"}]}`))
	if Hash(Apply(score.Default(), a)) != Hash(Apply(score.Default(), b)) {
		t.Error("the same levels hash differently")
	}
}

// TestReadmeDocumentsLevelsKey pins the README's levels key and floor rule.
func TestReadmeDocumentsLevelsKey(t *testing.T) {
	data, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{"`levels`", "two (Low, High) or three (Low, Medium, High)", "raised to the next band"} {
		if !strings.Contains(s, want) {
			t.Errorf("README lacks %q", want)
		}
	}
}
