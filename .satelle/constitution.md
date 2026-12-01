# riskelle constitution

- **What this repo is:** riskelle, a standalone, deterministic tool that scores
  the risk of a code change. One Go binary that runs the same locally, in
  GitHub Actions and in Azure DevOps pipelines. `README.md` is the source of
  truth for intent, measures and command names; read it before designing
  anything.
- **The goal:** the score is each developer's KPI — the share of their changes
  that are low risk. Low risk means a small, focused change with the lowest
  impact that merges quickly. Many small stories beat one large one: the score
  drives an agile process of small, incremental changes — prove, validate,
  then scale.
- **One scorer, two inputs:** `score --base <ref> --head <ref>` measures the
  real diff from git; `estimate` runs the *same* scoring function over facts
  predicted from a plan. Keep the split: `collect` gathers facts, `score` is a
  pure function of facts and rules.
- **Two axes: shape and consequence.** The score is mechanical, and as accurate
  as a mechanical measure can be.
  - *Shape* scores how the change is made, on six measures: size (lines added
    plus removed, excluding generated, lock and doc files), spread (files,
    directories, projects), degree (existing code altered), impact (dependents
    of what changed), branch age, and tests.
  - *Consequence* is what the change touches. A built-in, versioned catalog of
    consequence classes (such as identity and rights grants) is detected
    mechanically from the diff. Each class sets a band floor, never a discount:
    the level is the higher of the shape level and every floor.
  - *What the levels mean.* High is destructive if it goes wrong: hard or
    impossible to undo, or harm to production, customers, their data or
    security, which a revert of the merge does not put right. Medium is risky
    but a revert puts it right. Low is small, tested and revertible.
  - *The bands* (owner ruling 2026-12-01). By default there are two: Low for
    totals 0-19 and High for 20 and up. A repo may set its own in
    `.risk/rules.json` (`levels`): two (Low, High) or three (Low, Medium,
    High) ranges, recorded on every report. Floors apply after banding and only
    raise: a floor at a level the bands lack (Medium under two bands) is raised
    to the next band, so it makes the change High.
  - Under three bands, shape scores the total in full but its level caps at
    Medium: volume alone (size, spread, degree, impact, age, untested files) is
    never destructive, and only a consequence with a High floor makes a change
    High: a built-in destructive class, a production root, or a repo class.
    Under two bands a total of 20 or more is High. Each consequence lists its
    evidence (paths and the matched types) in the report.
  - A repo may add classes or name its production roots in `.risk/rules.json`.
    These may only raise a floor. Its `levels` are the one setting that may
    move the edges, by owner ruling.
  - Splitting a change cannot lower a floor: the class lands in whichever change
    carries it.
  - Sensitive areas (auth, migrations, infrastructure, secrets) that no class
    covers stay reviewer context and do not score.
- **Invariants — never trade these away:**
  - Deterministic and on one built-in scale for everyone unless a repo sets its
    own bands. No LLM or network call in the scoring path; same inputs, same
    score.
  - Not lowerable from inside a change. `.risk/rules.json` is read from the
    target branch, never the PR branch; it may only add risk or context, or set
    the repo's bands, and anything else that would lower a score is refused by
    name. A change to `.risk/`
    is scored like any other; guarding against a dishonest developer is not
    riskelle's concern.
  - Every result is kept and reproducible: each report records the riskelle
    version and the rules source, commit and hash.
- **Independence:** riskelle must not depend on id4me or any one consumer. The
  Python scorer in id4me.pipelines is prior art to port in shape, not code to
  copy.
- **Ground rules:** practise what we measure — each story is one small, focused
  slice that would score low on its own. If a story's estimate is high, split
  it. riskelle's own `.risk/rules.json` sets two bands, Low 0-70 and High 71
  and up: High is very high risk, which a riskelle story should almost never
  be, and the agent assesses and deploys Low itself. `CLAUDE.md` and `AGENTS.md` are never committed; `.satelle/` is tracked.
- **Where work happens:** one item per branch and worktree: branch `<id>` under
  `../riskelle-trees/<id>`, seated with `satelle story seat <id> --base
  origin/main` (the `coder` skill). DEV (plan, code, integrate) ends at
  `approved`: a tested head, pushed, with an open pull request. CI/CD is a run
  of the release task (tagged `release`; `.satelle/skills/release.md`): it
  fast-forwards main to the approved heads, tags the next version, waits for
  the GitHub release, installs it, and only then closes the items.
- **Implementing an epic** (an item tagged `epic`) means driving every open
  child in parallel, each in its own worktree, to approved, then releasing them
  together. Do not stop to ask until blocked: a gate that cannot be satisfied,
  a decision only the developer can make, or a failure two attempts did not
  fix. Park a blocked item while its siblings carry on.
- **Every change reaches main through an item's pull request and a release
  run.** Stage only the item's own paths (never `git add -A`), commit with a
  conventional subject ending in the item id, never force-push. Process-only
  changes under `.satelle/` are a `chore`.
- **Where the process lives:** `.satelle/` — workflows, skills, agents and this
  constitution — edited without a binary release.
