# Connector replay fixtures

The connector tests (`go test ./internal/connectors/...`) read recorded ATS and feed
responses from `testdata/` instead of the network, so they are deterministic and fast.
A request with no fixture fails the test; nothing here dials out.

| Family | Source | Fixtures |
| --- | --- | --- |
| Greenhouse | recorded | board listing, one posting |
| Lever | recorded | board, one posting |
| Ashby | recorded | board with compensation |
| Workable, SmartRecruiters, Recruitee, Personio | recorded | one board each |
| BambooHR, iCIMS | hand-built | list, detail, and a second iCIMS page (their live endpoints could not be read when this was recorded) |
| Remotive, Arbeitnow, Himalayas | recorded | the feed, trimmed |

`manifest.json` describes every fixture. To refresh the recorded ones (this does touch the network,
once per fixture, and trims each response to `keep` postings):

```bash
node scripts/record-fixtures.js              # all
node scripts/record-fixtures.js lever-list   # some
```

Then run `cd backend && go test ./internal/connectors/...`. If a vendor changed its shape, a
`TestReplay*` test fails here, not in a user's search.

To add a source: add its entries to `manifest.json`, record them, and add a `TestReplay*` that
builds the client with `replay.New(t).Client()` and calls `replay.CheckPostings`.
