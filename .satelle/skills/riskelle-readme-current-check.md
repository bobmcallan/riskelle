---
name: riskelle-readme-current-check
type: skill
description: Gate on in_progress → integration, after code review (delivery and chore). Isolated read-only reviewer judges whether README.md is current for what the change alters (behaviour, commands, flags, report fields, rules, measures), or whether the item records why it needs no change. Verdict only.
---

# README current (in_progress → integration)

`README.md` is the source of truth for intent, measures, commands and the
report. Consumers, people and agents alike, read it rather than the code. A
story closes out by keeping it true. satelle hands you the item, the change it
judges, and its record (`ac-evidence` and, for a delivery story, `plan`) in a
read-only folder under `.satelle/runs/` named in your prompt. Read-only.

## Judge

1. **What the change alters.** From the diff, list what a README reader would
   see differently: behaviour or output, a command, flag or exit code, a report
   field or its meaning, a rule or `.risk/rules.json` setting, a measure, band,
   floor or consequence class, an install or CI step. Tests, refactors with no
   visible effect, and `.satelle/` process changes alter nothing a README reader
   sees.
2. **The README says it.** For each item in step 1, find the README text that
   describes it. Accept when the diff updates `README.md` so that every one is
   described as the change now behaves, and no README text the change made
   false is left standing (read the sections around each changed topic, the
   opening summary included).
3. **Or the item says why not.** When the diff does not touch `README.md`,
   accept only if step 1 found nothing, or `ac-evidence` carries a line
   `README: no change needed: <reason>` whose reason holds against the diff.

Judge what the change alters, not the README's prose style; add no requirement
the story never stated.

## Verdict

```json
{"verdict": "accept", "notes": ""}
```

On a reject, `notes` names each README section (by heading) that is missing or
now false, and what the change altered there.
