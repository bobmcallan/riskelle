//go:build integration

package tests

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/bobmcallan/riskelle/internal/report"
	"github.com/bobmcallan/riskelle/internal/score"
)

// TestConfiguredLevels drives the built binary with the level bands a repo
// sets in .risk/rules.json: a three-band range (0-10 Low, 11-70 Medium, 71 and
// up High), a two-band range (0-19 Low, 20 and up High) where a Medium floor
// over a Low total gives High, and bands that are refused by name. Every
// report names the bands it used.
func TestConfiguredLevels(t *testing.T) {
	bin := buildRiskelle(t, t.TempDir())
	calc := numbered("package core // ", 10)
	allow := numbered("allow ", 5)
	const three = `[{"min":0,"level":"Low"},{"min":11,"level":"Medium"},{"min":71,"level":"High"}]`
	const two = `[{"min":0,"level":"Low"},{"min":20,"level":"High"}]`
	base := func(levels, guardFloor string) map[string]string {
		return map[string]string{
			"go.mod":              "module example.com/m\n",
			"core/calc.go":        calc,
			"sandbox/identity.tf": tfStorage + "\n" + tfRole,
			"scripts/guard-allow": allow,
			".risk/rules.json": `{"levels":` + levels +
				`,"consequence_classes":{"release_guard":{"paths":["scripts/guard-allow*"],"floor":"` + guardFloor + `"}}}`,
		}
	}
	added := func(n int) map[string]string {
		return map[string]string{"core/calc.go": calc + numbered("package core // more ", n)}
	}
	with := func(m map[string]string, k, v string) map[string]string {
		m[k] = v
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
	check := func(t *testing.T, r report.Report, total int, shape, level score.Level, by []string) {
		t.Helper()
		if (total >= 0 && r.Total != total) || r.ShapeLevel != shape || r.Level != level || !reflect.DeepEqual(r.FlooredBy, by) {
			t.Errorf("total %d shape %s level %s floored_by %v, want %d %s %s %v", r.Total, r.ShapeLevel, r.Level, r.FlooredBy, total, shape, level, by)
		}
	}
	threeBands := []score.LevelEdge{{Min: 0, Level: score.Low}, {Min: 11, Level: score.Medium}, {Min: 71, Level: score.High}}
	twoBands := []score.LevelEdge{{Min: 0, Level: score.Low}, {Min: 20, Level: score.High}}
	var threeHash string

	t.Run("three bands", func(t *testing.T) {
		// 5 lines in an existing, untested file: tests 10, so total 10.
		got, _ := score1(t, rulesFixture(t, base(three, "High"), added(5)))
		check(t, got, 10, score.Low, score.Low, []string{})
		if !reflect.DeepEqual(got.Bands, threeBands) {
			t.Errorf("bands %+v, want %+v", got.Bands, threeBands)
		}
		threeHash = got.Provenance.RulesHash
		// 30 lines: degree 2 + tests 10 = 12, Medium at the repo's edge of 11
		// (Low under the built-in bands).
		got, _ = score1(t, rulesFixture(t, base(three, "High"), added(30)))
		check(t, got, 12, score.Medium, score.Medium, []string{})
		// 510 lines: total 45, inside the repo's Medium band.
		got, _ = score1(t, rulesFixture(t, base(three, "High"), added(510)))
		check(t, got, 45, score.Medium, score.Medium, []string{})
		// A High repo class over the 5-line change.
		got, _ = score1(t, rulesFixture(t, base(three, "High"), with(added(5), "scripts/guard-allow", allow+"new 1\n")))
		check(t, got, -1, score.Low, score.High, []string{"release_guard"})
		if len(got.Triggers) != 1 || got.Triggers[0].Why != score.WhyRepoClass {
			t.Errorf("triggers %+v, want release_guard by repo_class", got.Triggers)
		}
	})

	t.Run("three bands, estimate in the High band is capped", func(t *testing.T) {
		var files []string
		files = append(files, `{"path":"core/calc.go","added":900}`)
		for i := 1; i <= 15; i++ {
			files = append(files, fmt.Sprintf(`{"path":"core/f%02d.go","added":1}`, i))
		}
		plan := filepath.Join(t.TempDir(), "plan.json")
		if err := os.WriteFile(plan, []byte(`{"target":"main","branch_age_days":15,"files":[`+strings.Join(files, ",")+`]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		code, out, stderr := runEstimate(t, bin, rulesFixture(t, base(three, "High"), added(5)), plan)
		if code != 0 {
			t.Fatalf("estimate exit %d: %s", code, stderr)
		}
		got := decodeReport(t, out)
		if got.Total < 71 || got.ShapeLevel != score.Medium || got.Level != score.Medium || !reflect.DeepEqual(got.Bands, threeBands) {
			t.Errorf("total %d shape %s level %s bands %+v, want 71 or more, Medium Medium, the three bands", got.Total, got.ShapeLevel, got.Level, got.Bands)
		}
	})

	t.Run("two bands", func(t *testing.T) {
		// 510 lines: the High band, not capped, with no floor.
		got, _ := score1(t, rulesFixture(t, base(two, "Medium"), added(510)))
		check(t, got, 45, score.High, score.High, []string{})
		if len(got.Triggers) != 0 || !reflect.DeepEqual(got.Bands, twoBands) {
			t.Errorf("triggers %+v bands %+v, want none and the two bands", got.Triggers, got.Bands)
		}
		if got.Provenance.RulesHash == threeHash || threeHash == "" {
			t.Errorf("rules hash %s, want one differing from the three-band rules' %s", got.Provenance.RulesHash, threeHash)
		}
		// A grant removed carries identity_rights alone (floor Medium) over a
		// Low total: raised into the bands, so High by bands.
		dir := rulesFixture(t, base(two, "Medium"), map[string]string{"sandbox/identity.tf": tfStorage})
		got, _ = score1(t, dir)
		check(t, got, -1, score.Low, score.High, []string{"identity_rights"})
		if len(got.Consequences) != 1 || got.Consequences[0].Floor != score.High {
			t.Errorf("consequences %+v, want identity_rights floored High", got.Consequences)
		}
		if len(got.Triggers) != 1 || got.Triggers[0].Class != "identity_rights" || got.Triggers[0].Why != score.WhyBands {
			t.Errorf("triggers %+v, want identity_rights by bands", got.Triggers)
		}
		if _, md := score1(t, dir, "--format", "markdown"); !strings.Contains(md, "- identity_rights, High by bands:") {
			t.Errorf("markdown lacks the bands trigger:\n%s", md)
		}
		// A Medium repo class over the 5-line change: High by bands.
		got, _ = score1(t, rulesFixture(t, base(two, "Medium"), with(added(5), "scripts/guard-allow", allow+"new 1\n")))
		check(t, got, -1, score.Low, score.High, []string{"release_guard"})
		if len(got.Triggers) != 1 || got.Triggers[0].Why != score.WhyBands {
			t.Errorf("triggers %+v, want release_guard by bands", got.Triggers)
		}
	})

	t.Run("refused", func(t *testing.T) {
		for levels, want := range map[string]string{
			`[{"min":0,"level":"Low"},{"min":20,"level":"Critical"}]`: `levels[1]: level "Critical" refused`,
			`[]`: "levels: 0 edges refused",
		} {
			code, out, stderr := runScore(t, bin, rulesFixture(t, base(levels, "High"), added(5)), "--base", "main", "--head", "topic")
			if code == 0 || out != "" || !strings.Contains(stderr, ".risk/rules.json") || !strings.Contains(stderr, want) {
				t.Errorf("levels %s: exit %d stdout %q stderr %q, want non-zero, nothing on stdout and %q", levels, code, out, stderr, want)
			}
		}
	})
}
