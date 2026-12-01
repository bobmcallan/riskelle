//go:build integration

package tests

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/bobmcallan/riskelle/internal/report"
	"github.com/bobmcallan/riskelle/internal/score"
)

// TestShapeCapsAtMedium drives the built binary over a change whose total is
// in the High band: 510 lines added to an existing, untested Go file. Under
// three bands the repo sets (Low 0, Medium 20, High 40): with no consequence,
// or only a Medium floor, the shape level and the level are Medium and the
// total is still the sum of every breakdown entry; with a High floor (a
// production root, a grant added, or a repo class) the level is High and
// floored_by names it. estimate agrees. The Medium floor is a grant removed,
// since a grant added also carries access_widened. Under the two built-in
// bands Medium is not an edge, so the cap caps nothing: the same change is
// High by shape, with no floor and no trigger, and the grant removed is High
// with identity_rights raised to High by bands.
func TestShapeCapsAtMedium(t *testing.T) {
	bin := buildRiskelle(t, t.TempDir())
	calc := numbered("package core // ", 10)
	allow := numbered("allow ", 5)
	const rules = `"production_roots":["prod-tenant/**"],"consequence_classes":{"release_guard":{"paths":["scripts/guard-allow*"],"floor":"High"}}`
	base := map[string]string{
		"go.mod":              "module example.com/m\n",
		"core/calc.go":        calc,
		"prod-tenant/main.tf": tfStorage,
		"sandbox/main.tf":     tfStorage,
		"scripts/guard-allow": allow,
		".risk/rules.json":    `{` + rules + `,"levels":[{"min":0,"level":"Low"},{"min":20,"level":"Medium"},{"min":40,"level":"High"}]}`,
	}
	// defaultBase is base without the levels key: the two built-in bands.
	defaultBase := map[string]string{}
	for k, v := range base {
		defaultBase[k] = v
	}
	defaultBase[".risk/rules.json"] = `{` + rules + `}`
	big := calc + numbered("package core // more ", 510)
	topic := func(extra map[string]string) map[string]string {
		m := map[string]string{"core/calc.go": big}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	score1 := func(t *testing.T, dir string, args ...string) (report.Report, string) {
		t.Helper()
		code, out, stderr := runScore(t, bin, dir, append([]string{"--base", "main", "--head", "topic"}, args...)...)
		if code != 0 {
			t.Fatalf("score exit %d: %s", code, stderr)
		}
		if len(args) > 0 {
			return report.Report{}, out
		}
		return decodeReport(t, out), out
	}
	estimate := func(t *testing.T, dir, plan string) report.Report {
		t.Helper()
		path := filepath.Join(t.TempDir(), "plan.json")
		if err := os.WriteFile(path, []byte(plan), 0o644); err != nil {
			t.Fatal(err)
		}
		code, out, stderr := runEstimate(t, bin, dir, path)
		if code != 0 {
			t.Fatalf("estimate exit %d: %s", code, stderr)
		}
		return decodeReport(t, out)
	}
	// highBand checks the total is in the High band and is the sum of its
	// breakdown, so the cap left every point in place.
	highBand := func(t *testing.T, r report.Report) {
		t.Helper()
		sum := 0
		for _, p := range r.Breakdown {
			sum += p.Points
		}
		if r.Total < 40 || r.Total != sum {
			t.Errorf("total %d (sum %d), want a High-band total equal to the sum", r.Total, sum)
		}
	}
	levels := func(t *testing.T, r report.Report, shape, level score.Level, by []string) {
		t.Helper()
		if r.ShapeLevel != shape || r.Level != level || !reflect.DeepEqual(r.FlooredBy, by) {
			t.Errorf("shape %s level %s floored_by %v, want %s %s %v", r.ShapeLevel, r.Level, r.FlooredBy, shape, level, by)
		}
	}

	t.Run("no consequence", func(t *testing.T) {
		dir := rulesFixture(t, base, topic(nil))
		got, out := score1(t, dir)
		highBand(t, got)
		levels(t, got, score.Medium, score.Medium, []string{})
		if !strings.Contains(out, `"floored_by": []`) || !strings.Contains(out, `"consequences": []`) {
			t.Errorf("want empty floored_by and consequences:\n%s", out)
		}
		_, md := score1(t, dir, "--format", "markdown")
		if heading, _, _ := strings.Cut(md, "\n"); !strings.HasSuffix(heading, "/ 100, Medium") || strings.Contains(md, "Shape level") {
			t.Errorf("markdown, want a Medium heading and no shape level line:\n%s", md)
		}
	})

	t.Run("Medium floor", func(t *testing.T) {
		withGrant := map[string]string{"sandbox/identity.tf": tfStorage + "\n" + tfRole}
		for k, v := range base {
			withGrant[k] = v
		}
		got, _ := score1(t, rulesFixture(t, withGrant, topic(map[string]string{"sandbox/identity.tf": tfStorage})))
		highBand(t, got)
		levels(t, got, score.Medium, score.Medium, []string{})
	})

	t.Run("estimate", func(t *testing.T) {
		got := estimate(t, rulesFixture(t, base, topic(nil)), `{"target":"main","files":[{"path":"core/calc.go","added":510}]}`)
		highBand(t, got)
		levels(t, got, score.Medium, score.Medium, []string{})
	})

	t.Run("production root", func(t *testing.T) {
		dir := rulesFixture(t, base, topic(map[string]string{"prod-tenant/identity.tf": tfRole}))
		got, _ := score1(t, dir)
		highBand(t, got)
		levels(t, got, score.Medium, score.High, []string{"access_widened", "identity_rights"})
		var floor score.Level
		var roots []string
		for _, c := range got.Consequences {
			if c.Class == "identity_rights" {
				floor, roots = c.Floor, c.ProductionRoots
			}
		}
		if floor != score.High || !reflect.DeepEqual(roots, []string{"prod-tenant/**"}) {
			t.Errorf("identity_rights floor %s roots %v, want High under prod-tenant/**", floor, roots)
		}
		_, md := score1(t, dir, "--format", "markdown")
		if !strings.Contains(md, "Shape level Medium; the level is High, set by the consequence floor of access_widened, identity_rights.") {
			t.Errorf("markdown lacks the shape level line:\n%s", md)
		}
	})

	t.Run("repo class", func(t *testing.T) {
		got, _ := score1(t, rulesFixture(t, base, topic(map[string]string{"scripts/guard-allow": allow + "new 1\nnew 2\n"})))
		highBand(t, got)
		levels(t, got, score.Medium, score.High, []string{"release_guard"})
	})

	t.Run("estimate under the root", func(t *testing.T) {
		got := estimate(t, rulesFixture(t, base, topic(nil)),
			`{"target":"main","files":[{"path":"core/calc.go","added":510},{"path":"prod-tenant/identity.tf","added":3,"consequences":["identity_rights"]}]}`)
		highBand(t, got)
		levels(t, got, score.Medium, score.High, []string{"identity_rights"})
	})

	t.Run("default two bands", func(t *testing.T) {
		twoBands := []score.LevelEdge{{Min: 0, Level: score.Low}, {Min: 20, Level: score.High}}
		dir := rulesFixture(t, defaultBase, topic(nil))
		got, out := score1(t, dir)
		highBand(t, got)
		levels(t, got, score.High, score.High, []string{})
		if len(got.Triggers) != 0 || !strings.Contains(out, `"triggers": []`) {
			t.Errorf("triggers %+v, want []:\n%s", got.Triggers, out)
		}
		if !reflect.DeepEqual(got.Bands, twoBands) {
			t.Errorf("bands %+v, want %+v", got.Bands, twoBands)
		}
		_, md := score1(t, dir, "--format", "markdown")
		if heading, _, _ := strings.Cut(md, "\n"); !strings.HasSuffix(heading, "/ 100, High") || strings.Contains(md, "Shape level") {
			t.Errorf("markdown, want a High heading and no shape level line:\n%s", md)
		}

		withGrant := map[string]string{"sandbox/identity.tf": tfStorage + "\n" + tfRole}
		for k, v := range defaultBase {
			withGrant[k] = v
		}
		got, out = score1(t, rulesFixture(t, withGrant, topic(map[string]string{"sandbox/identity.tf": tfStorage})))
		highBand(t, got)
		if got.Level != score.High || strings.Contains(out, "access_widened") {
			t.Errorf("level %s, want High with no access_widened:\n%s", got.Level, out)
		}
		var floor score.Level
		for _, c := range got.Consequences {
			if c.Class == "identity_rights" {
				floor = c.Floor
			}
		}
		if floor != score.High {
			t.Errorf("identity_rights floor %q, want High", floor)
		}
		if w := triggerWhy(got, "identity_rights"); w != score.WhyBands {
			t.Errorf("identity_rights trigger why %q, want %q", w, score.WhyBands)
		}
	})
}
