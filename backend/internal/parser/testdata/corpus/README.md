# Parser corpus (round 5)

Messy, real-world-shaped postings the parser must survive: broken HTML, mixed unicode, odd
salary formats, international locations, a sparse posting, and an adversarial one with control
characters, a NUL byte and invalid UTF-8. Each `.txt` has an `.expected.json` golden holding the
inferred fields, required tech skills and requirements.

The goldens pin **current** behaviour — including its imperfections (an HTML-noise posting yields
no company; buried requirement lines are missed). That is the point: a parser change that alters
any of these outputs fails the test and forces a deliberate golden update, so regressions on
messy input become visible diffs instead of user-facing garbage.

Regenerate after an intentional parser change:

```sh
go test ./internal/parser/ -run TestCorpusGolden -update
```
