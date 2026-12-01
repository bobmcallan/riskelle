package score

import (
	"reflect"
	"testing"

	"github.com/bobmcallan/riskelle/internal/facts"
)

// TestDefaultFloors pins the built-in floors: one per consequence class,
// sorted by class, each at a known level.
func TestDefaultFloors(t *testing.T) {
	d := Default()
	want := []Floor{
		{facts.ConsequenceAccessWidened, High},
		{facts.ConsequenceDefinitionUpdate, Medium},
		{facts.ConsequenceDefinitionWrite, High},
		{facts.ConsequenceDestructiveMigration, High},
		{facts.ConsequenceIdentityRights, Medium},
		{facts.ConsequencePipelineIdentity, Medium},
		{facts.ConsequenceProductionDeploy, High},
		{facts.ConsequenceSecretAdded, High},
		{facts.ConsequenceStatefulDestroy, High},
	}
	if !reflect.DeepEqual(d.ConsequenceFloors, want) {
		t.Errorf("floors = %+v, want %+v", d.ConsequenceFloors, want)
	}
	for i, fl := range d.ConsequenceFloors {
		if !facts.IsConsequence(fl.Class) {
			t.Errorf("floor for unknown class %q", fl.Class)
		}
		if position(fl.Level) < 0 {
			t.Errorf("floor %q level %q is not Low, Medium or High", fl.Class, fl.Level)
		}
		if i > 0 && d.ConsequenceFloors[i-1].Class >= fl.Class {
			t.Error("floors are not sorted by class")
		}
	}
}

// TestDefaultLevels pins the built-in bands, two (Low 0-19, High 20 and up),
// and the shape cap, Medium, which is not one of them, so it caps nothing
// unless a repo sets three bands.
func TestDefaultLevels(t *testing.T) {
	r := Default()
	if want := []LevelEdge{{0, Low}, {20, High}}; !reflect.DeepEqual(r.Levels, want) {
		t.Errorf("Levels = %v, want %v", r.Levels, want)
	}
	if r.ShapeCap != Medium {
		t.Errorf("ShapeCap = %q, want Medium", r.ShapeCap)
	}
	if rank(r.ShapeCap, r.Levels) != -1 {
		t.Errorf("ShapeCap %q is one of the default bands %v, want it to cap nothing", r.ShapeCap, r.Levels)
	}
}

// TestDefaultProductionEnvironments pins the built-in production environment
// names, fresh on each call so no caller can change them: a repo's names are
// added to a copy (rules.Apply), never to the built-in list.
func TestDefaultProductionEnvironments(t *testing.T) {
	d := Default()
	if want := []string{"prd", "prod", "production"}; !reflect.DeepEqual(d.ProductionEnvironments, want) {
		t.Errorf("ProductionEnvironments = %q, want %q", d.ProductionEnvironments, want)
	}
	d.ProductionEnvironments[0] = "changed"
	if Default().ProductionEnvironments[0] != "prd" {
		t.Error("Default shares its production environment names")
	}
}
