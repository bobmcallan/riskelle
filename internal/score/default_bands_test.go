package score

import (
	"reflect"
	"testing"

	"github.com/bobmcallan/riskelle/internal/facts"
)

// TestNeverBelowThreeBands pins the owner ruling of 2026-12-01 against the
// exact rules it replaced: for every total from 0 to 100 and each set of
// floors, the default two bands give a level and a shape level at or above
// the old three bands (0/20/40, capped at Medium), never Medium, with the same
// total and breakdown.
func TestNeverBelowThreeBands(t *testing.T) {
	exactly := func(r Rules) Rules {
		r.SizeLines = Bands{}
		for i := 0; i <= 100; i++ {
			r.SizeLines = append(r.SizeLines, Band{i, i})
		}
		r.ProductionRoots = []string{"prod/**"}
		r.RepoClasses = []RepoClass{
			{Class: "guard_high", Paths: []string{"guard/h*"}, Floor: High},
			{Class: "guard_medium", Paths: []string{"guard/m*"}, Floor: Medium},
		}
		return r
	}
	old, cur := exactly(oldBands()), exactly(Default())
	c := func(class, path string) facts.Consequence {
		return facts.Consequence{Class: class, Paths: []string{path}, Types: []string{}}
	}
	sets := []struct {
		name  string
		cs    []facts.Consequence
		files []facts.File
	}{
		{"none", nil, nil},
		{"identity_rights", []facts.Consequence{c(facts.ConsequenceIdentityRights, "iam/x.tf")}, nil},
		{"pipeline_identity", []facts.Consequence{c(facts.ConsequencePipelineIdentity, "ci/x.yml")}, nil},
		{"definition_update", []facts.Consequence{c(facts.ConsequenceDefinitionUpdate, "ci/x.sh")}, nil},
		{"access_widened with identity_rights", []facts.Consequence{c(facts.ConsequenceAccessWidened, "iam/x.tf"), c(facts.ConsequenceIdentityRights, "iam/x.tf")}, nil},
		{"identity_rights under a production root", []facts.Consequence{c(facts.ConsequenceIdentityRights, "prod/x.tf")}, nil},
		{"a Medium repo class", nil, []facts.File{{Path: "guard/m1", New: true, Classes: []facts.Class{facts.ClassTest}}}},
		{"a High repo class", nil, []facts.File{{Path: "guard/h1", New: true, Classes: []facts.Class{facts.ClassTest}}}},
		{"an unfloored class", []facts.Consequence{c("x_unfloored", "x/y")}, nil},
	}
	for _, set := range sets {
		for total := 0; total <= 100; total++ {
			// A new main.go of total lines beside its new, empty test: spread
			// 2 files scores 0, degree and tests 0, so the total is exactly total.
			f := facts.Facts{Consequences: set.cs, Files: append([]facts.File{
				{Path: "main.go", Added: total, New: true},
				{Path: "main_test.go", New: true, Classes: []facts.Class{facts.ClassTest}},
			}, set.files...)}
			was, got := Score(f, old), Score(f, cur)
			if got.Total != total || was.Total != total || !reflect.DeepEqual(got.Breakdown, was.Breakdown) {
				t.Fatalf("%s, %d: totals %d and %d, want %d with the same breakdown", set.name, total, got.Total, was.Total, total)
			}
			if position(got.Level) < position(was.Level) || position(got.ShapeLevel) < position(was.ShapeLevel) {
				t.Errorf("%s, %d: level %s shape %s, below the old %s shape %s", set.name, total, got.Level, got.ShapeLevel, was.Level, was.ShapeLevel)
			}
			for _, l := range []Level{got.Level, got.ShapeLevel} {
				if l != Low && l != High {
					t.Errorf("%s, %d: level %s, want only Low or High", set.name, total, l)
				}
			}
		}
	}
}

// TestDefaultMediumFloorsGiveHigh pins that each built-in Medium floor over a
// Low total gives High under the default two bands, by bands.
func TestDefaultMediumFloorsGiveHigh(t *testing.T) {
	var medium []string
	for _, fl := range Default().ConsequenceFloors {
		if fl.Level == Medium {
			medium = append(medium, fl.Class)
		}
	}
	if want := []string{facts.ConsequenceDefinitionUpdate, facts.ConsequenceIdentityRights, facts.ConsequencePipelineIdentity}; !reflect.DeepEqual(medium, want) {
		t.Fatalf("built-in Medium floors %v, want %v", medium, want)
	}
	for _, class := range medium {
		t.Run(class, func(t *testing.T) {
			cons := facts.Consequence{Class: class, Paths: []string{"x/y"}, Types: []string{}}
			f := levelFacts(0, 2, 0, 0)
			f.Consequences = []facts.Consequence{cons}
			got := Score(f, Default())
			if got.Total != 0 || got.Level != High || got.ShapeLevel != Low || !reflect.DeepEqual(got.FlooredBy, []string{class}) {
				t.Errorf("total %d level %s shape %s floored_by %v, want 0 High Low [%s]", got.Total, got.Level, got.ShapeLevel, got.FlooredBy, class)
			}
			if len(got.Consequences) != 1 || got.Consequences[0].Floor != High {
				t.Errorf("consequences %+v, want %s floored High", got.Consequences, class)
			}
			if want := []Trigger{{Consequence: cons, Why: WhyBands}}; !reflect.DeepEqual(got.Triggers, want) {
				t.Errorf("triggers %+v, want %+v", got.Triggers, want)
			}
		})
	}
}
