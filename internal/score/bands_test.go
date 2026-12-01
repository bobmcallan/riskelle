package score

import (
	"reflect"
	"testing"

	"github.com/bobmcallan/riskelle/internal/facts"
)

// twoBands are the built-in rules banded Low 0-19, High 20 and up, with a Medium
// repo class, a High repo class and one production root.
func twoBands() Rules {
	r := Default()
	r.Levels = []LevelEdge{{0, Low}, {20, High}}
	r.ProductionRoots = []string{"prod/**"}
	r.RepoClasses = []RepoClass{
		{Class: "data_loss", Paths: []string{"data/**"}, Floor: High},
		{Class: "release_guard", Paths: []string{"guard/**"}, Floor: Medium},
	}
	return r
}

// oldBands are the built-in rules with the three bands built in before the
// two-band default: Low 0-19, Medium 20-39, High 40 and up, capped at Medium.
func oldBands() Rules {
	r := Default()
	r.Levels = []LevelEdge{{0, Low}, {20, Medium}, {40, High}}
	return r
}

// threeBands are the built-in rules banded Low 0-10, Medium 11-70, High 71 and up.
func threeBands() Rules {
	r := Default()
	r.Levels = []LevelEdge{{0, Low}, {11, Medium}, {71, High}}
	return r
}

// TestFloorRaisedIntoBands pins a floor at a level the bands lack: under two
// bands a Medium floor is raised to High, the level over a Low total is High,
// floored_by names the class and its trigger's why is bands. A production
// root still says production_root, a High floor class; under bands that
// include Medium the floor is reported unchanged.
func TestFloorRaisedIntoBands(t *testing.T) {
	rights := func(path string) facts.Consequence {
		return facts.Consequence{Class: facts.ConsequenceIdentityRights, Paths: []string{path}, Types: []string{"azurerm_role_assignment"}}
	}
	for _, tt := range []struct {
		name  string
		file  string
		cs    []facts.Consequence
		rules Rules
		level Level
		floor Level
		why   string // "" when no trigger
	}{
		{"built-in Medium floor, two bands", "iam/main.tf", []facts.Consequence{rights("iam/main.tf")}, twoBands(), High, High, WhyBands},
		{"repo Medium floor, two bands", "guard/x.sh", nil, twoBands(), High, High, WhyBands},
		{"Medium floor under a production root, two bands", "prod/main.tf", []facts.Consequence{rights("prod/main.tf")}, twoBands(), High, High, WhyProductionRoot},
		{"repo High floor, two bands", "data/x.sql", nil, twoBands(), High, High, WhyRepoClass},
		{"built-in Medium floor, built-in two bands", "iam/main.tf", []facts.Consequence{rights("iam/main.tf")}, Default(), High, High, WhyBands},
		{"built-in Medium floor, 0/20/40", "iam/main.tf", []facts.Consequence{rights("iam/main.tf")}, oldBands(), Medium, Medium, ""},
		{"built-in Medium floor, 0/11/71", "iam/main.tf", []facts.Consequence{rights("iam/main.tf")}, threeBands(), Medium, Medium, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := facts.Facts{Files: []facts.File{{Path: tt.file, Added: 1}}, Consequences: tt.cs}
			got := Score(f, tt.rules)
			if got.Total != 0 || got.ShapeLevel != Low {
				t.Fatalf("total %d shape %s, want 0 Low", got.Total, got.ShapeLevel)
			}
			if got.Level != tt.level || len(got.Consequences) != 1 || got.Consequences[0].Floor != tt.floor {
				t.Errorf("level %s consequences %+v, want level %s floor %s", got.Level, got.Consequences, tt.level, tt.floor)
			}
			class := got.Consequences[0].Class
			if want := []string{class}; !reflect.DeepEqual(got.FlooredBy, want) {
				t.Errorf("floored_by %v, want %v", got.FlooredBy, want)
			}
			var want []Trigger
			if tt.why != "" {
				want = []Trigger{{Consequence: got.Consequences[0].Consequence, Why: tt.why}}
			}
			if !reflect.DeepEqual(got.Triggers, want) {
				t.Errorf("triggers %+v, want %+v", got.Triggers, want)
			}
		})
	}
}

// TestFloorNeverLowers pins that a floor only raises: a two-band total in the
// High band with a Medium floor stays High, not floored, and a three-band
// total capped at Medium with a High floor is High.
func TestFloorNeverLowers(t *testing.T) {
	high := lines(50)
	high.Consequences = []facts.Consequence{{Class: facts.ConsequenceIdentityRights, Paths: []string{"main.go"}, Types: []string{}}}
	r := exact(twoBands().Levels)
	if got := Score(high, r); got.Total != 50 || got.Level != High || got.ShapeLevel != High || got.FlooredBy != nil || got.Consequences[0].Floor != High {
		t.Errorf("two bands, total 50, Medium floor: total %d level %s shape %s floored_by %v floor %s, want 50 High High nil High",
			got.Total, got.Level, got.ShapeLevel, got.FlooredBy, got.Consequences[0].Floor)
	}
	capped := lines(80)
	capped.Consequences = []facts.Consequence{{Class: facts.ConsequenceAccessWidened, Paths: []string{"main.go"}, Types: []string{}}}
	if got := Score(capped, exact(threeBands().Levels)); got.Level != High || got.ShapeLevel != Medium {
		t.Errorf("three bands, total 80, High floor: level %s shape %s, want High Medium", got.Level, got.ShapeLevel)
	}
}

// exact are the built-in rules with levels, nothing left out of size and size
// bands whose points equal their min at each edge this file tests, so lines(n)
// totals exactly n.
func exact(levels []LevelEdge) Rules {
	r := Default()
	r.Levels = levels
	r.SizeExcludes = nil
	r.TestsUntested = Bands{{0, 0}}
	r.SizeLines = Bands{{0, 0}}
	for _, n := range []int{10, 11, 19, 20, 50, 70, 71, 80, 100} {
		r.SizeLines = append(r.SizeLines, Band{n, n})
	}
	return r
}

// lines is a change adding one new file of n lines.
func lines(n int) facts.Facts {
	return facts.Facts{Files: []facts.File{{Path: "main.go", Added: n, New: true}}}
}

// TestConfiguredBands pins banding and the shape cap under configured edges:
// the cap (Medium) applies only when it is one of the bands.
func TestConfiguredBands(t *testing.T) {
	for _, tt := range []struct {
		name   string
		levels []LevelEdge
		total  int
		want   Level
	}{
		{"0/11/71: 0", threeBands().Levels, 0, Low},
		{"0/11/71: 10", threeBands().Levels, 10, Low},
		{"0/11/71: 11", threeBands().Levels, 11, Medium},
		{"0/11/71: 70", threeBands().Levels, 70, Medium},
		{"0/11/71: 71 capped", threeBands().Levels, 71, Medium},
		{"0/11/71: 100 capped", threeBands().Levels, 100, Medium},
		{"0/20: 0", twoBands().Levels, 0, Low},
		{"0/20: 19", twoBands().Levels, 19, Low},
		{"0/20: 20", twoBands().Levels, 20, High},
		{"0/20: 100", twoBands().Levels, 100, High},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := Score(lines(tt.total), exact(tt.levels))
			if got.Total != tt.total || got.ShapeLevel != tt.want || got.Level != tt.want {
				t.Errorf("total %d shape %s level %s, want %d %s", got.Total, got.ShapeLevel, got.Level, tt.total, tt.want)
			}
		})
	}
}

// TestResultBands pins bands on the result: a copy of the rules' level edges,
// which a caller may change without changing the rules.
func TestResultBands(t *testing.T) {
	r := threeBands()
	got := Score(lines(5), r)
	if !reflect.DeepEqual(got.Bands, r.Levels) {
		t.Fatalf("bands %+v, want %+v", got.Bands, r.Levels)
	}
	got.Bands[0].Level = High
	if r.Levels[0].Level != Low {
		t.Error("the result's bands alias the rules' levels")
	}
	if def := Score(lines(5), Default()); !reflect.DeepEqual(def.Bands, Default().Levels) {
		t.Errorf("built-in bands %+v, want %+v", def.Bands, Default().Levels)
	}
}

func TestBanded(t *testing.T) {
	two := []LevelEdge{{0, Low}, {20, High}}
	for _, tt := range []struct {
		in    Level
		edges []LevelEdge
		want  Level
	}{
		{Low, two, Low}, {Medium, two, High}, {High, two, High},
		{Medium, oldBands().Levels, Medium},
		{Medium, Default().Levels, High},
		{"Critical", two, "Critical"},
		{Medium, nil, Medium},
		{High, []LevelEdge{{0, Low}, {20, Medium}}, High},
	} {
		if got := banded(tt.in, tt.edges); got != tt.want {
			t.Errorf("banded(%s, %v) = %s, want %s", tt.in, tt.edges, got, tt.want)
		}
	}
}
