# Report views: the calendar, by-period, and one page of switchable views (design note)

Sections 1 to 5: the calendar and by-period views over the daily runs. Section 6:
one contract report page with four switchable views (capsule-viewer#801).

Status (sections 1 to 5): design for capsule-viewer#120. Builds on `docs/design/chart-spec.md`
(capsule-viewer#82, released in 0.4.0); read that first. Nothing here changes
the dataset contract of agent-action-capsule#443.

A Terms Pack month page needs two shapes the chart module does not draw: a
**calendar** (a Mon to Sun month, a cell per day) and a **by-period** table
(not met, by requirement and week). Both read the sealed dataset of the
monthly Result: its daily run records and its cases.

## Sources

| Ref | Where | What it fixes |
| --- | --- | --- |
| [120] | capsule-viewer#120 body and How ack (issuecomment-6463852182) | owner capsule-viewer; lanes come from the pack, never typed in the viewer; `out_of_scope` and `not_yet_in_force` in their own columns, never counted as met; "not run", never zero; each cell links to its evidence |
| [82] | `docs/design/chart-spec.md` | the checker, "not run", the dataset, Show evidence, the core's words |
| [daily] | capsule-viewer#82 comment 6500951953 (2026-10-29) | a monthly bundle carries its daily runs as a neutral run record type, not as `evidence_result` records |
| [brief] | Terms Pack engineering brief step 3 (2026-10-27) | Calendar4 and EUAcross5 boards |

## 1. The run record type: `daily_run`

[daily] left the name open for this item and evidencebook#107's producer. It is
**`daily_run`**, the name chart-spec.md already uses for its vectors and
golden. It is a `record_type` value, which agent-action-capsule treats as a
free string (the dataset plan's `record_types` list names it; no registry
holds the values), so it needs **no AAC REGISTRY entry and no one-way door
for Steven**. It carries no company business term. The viewer never names
it: a view reads it from the spec's `runs.filter` (chart-spec.md section 3),
so a pack that calls the record something else works unchanged.

evidencebook#107 built the dataset side only (`book result build --plan`).
Nothing in evidencebook yet appends `daily_run` records or compiles a pack's
lanes into specs. That is a separate evidencebook item, filed from this one.
Until it lands the goldens use a bundle the test sealer builds from literal
headers, as #82 did.

## 2. The shape: a view is chart specs laid out

The viewer does not get a second checker. A view is a **list of ordinary chart
specs** (chart-spec.md section 2), each checked by `checkChart`, plus a layout.
Every number a cell shows is a group `checkChart` recomputed from the rows. A
view adds only the rules that make the specs fit one grid. The one change to
`checkChart` is additive: `CheckedChart.units`, a temporal chart's every unit
in order with whether it was not run. A chart whose other key channel has no
value after `transform` has no groups, so without `units` its days would not
say which ran (a month with no not-met cases would draw blanks where the
weeks read "Not run").

A view is an entry of the existing `charts` setting, told from a chart spec by
its `view` member (a chart spec has `$schema`). No new builder setting, no new
packaging rule: `fragment` still reports `fragment-has-charts`, `static` draws
views at build time, `html` checks and draws them in the page runtime, and the
Technical details section (on a failed page, "How this page was checked") states the SHA-256 of each entry.

```json
{ "view": "calendar",
  "lanes": [ { "id": "activity", "chart": { ...chart spec... } },
             { "id": "judgment", "chart": { ...chart spec... } } ] }

{ "view": "by-period",
  "count":   { "id": "not_met", "chart": { ...chart spec... } },
  "columns": [ { "id": "out_of_scope", "chart": { ... } },
               { "id": "not_yet_in_force", "chart": { ... } } ] }
```

Members are closed: any other member is refused (`view-unsupported-member`,
with its JSON pointer). `id` matches `^[a-z][a-z0-9_]{0,31}$` and is unique in
the view; the page draws it as code, like an axis field, never as a title. The
pack's `presentation.json` (compiled by evidencebook's `pack_compile.py`)
declares the lanes and columns; the pack compiler emits the entries. A lane the
pack doesn't declare is not drawn, because the viewer holds no lane list.

This is a **public format, a one-way door** in the sense of the #82 How ack.
Per asg-rules it is engineering's call (an additive page format with no new
product meaning and no spec text), recorded here with Sherlock2's door
confirmation. Widening the members later is additive; narrowing is a break.

### What each constituent chart must be

After `checkChart` passes, the view checks the checked chart (`CheckedChart`):

- a temporal `x` in the unit `utcyearmonthdate`, so each group is one UTC
  day (`view-chart-shape`);
- `runs: true`: the plan has exactly one window node and the chart states
  `runs`. A view is refused on a plan that cannot say "not run"
  (`view-runs-unsealed`), because a calendar that reads 0 for a day nothing
  ran is the failure #120 exists to remove;
- the aggregate is `count` (`view-chart-shape`);
- exactly one key channel besides `x` in a by-period chart, the requirement:
  `y` on a `rect`, `color` on a `bar`, `line` or `point`. The view reads it as
  "the key channel that is not `x`", not as `y`. A calendar lane has none (a
  bar of counts per day) or that one (a `rect` of day by value, for example
  the day's judgment). The subset allows no more than one, so the lane rule
  needs no check of its own.

Across the charts of one view: **the same days not run**
(`view-runs-mismatch`), compared unit by unit from `units`, so every lane
agrees on which days ran even when two lanes name different `runs.filter`
predicates. A view needs no check that the windows agree: it needs a plan with
exactly one window node, and `checkChart` already holds every chart's window
to the sealed one. A by-period's charts all group by **one field**
(`view-chart-shape`, naming both fields): the rows of its table are the union
of their values, and two vocabularies in one row would draw a wrong figure. A
calendar's window is any whole-day window the plan seals: a calendar-aligned
week, a month open through the report date, a month sealed from the 2nd. The
grid still draws whole months, and a day of it that the window does not hold is
drawn as outside the report (Calendar, below), never as a day that did not run.
(`view-window-not-months` is no longer produced.)

A refusal from `checkChart` is the view's refusal with the chart's own reason
and the chart's id in the message: one table of reasons for charts and views.

**By-period never counts a row twice.** The rows of `count` and of each
`columns` chart must be pairwise disjoint (`view-overlap`, naming the first
shared `seq`): a row counted as not met and also as `out_of_scope` is refused.
The guarantee is "disjoint across the charts the view declares". It does not
say a pack declared the right columns: `columns` may be empty, and a pack that
leaves `out_of_scope` out of it and out of `count`'s filter simply does not
show those rows. No cell is ever "met": the view has no such column, and the
`count` chart selects its verdict by `transform`.

**Which date puts a row in a day or a week.** The chart's `x` field, a
producer-set date such as `event_time_claim` (chart-spec.md section 4: never
`committed_at`). The How ack on #120 said a week by the subject's
`committed_at`; that is replaced, in the same comment thread, by this rule, so
a backfilled record lands in the week it is about, not the week it was
written. All days and weeks are UTC, and the caption says so (`chart.window`
ends "(UTC)").

## 3. Drawing

### Calendar

One `<table class="cv-cal">` per month in the window, Monday first. Padding
days outside the month are empty cells. A cell holds the day (`DD`) and:

- **a day that ran:** for each lane, in lane order, the lane id as code and the
  day's nonzero groups from that lane's chart: the count, or `key × count` for
  a lane with a key channel (a day with one `daily_run` whose
  `statement.judgment` is `not_met` draws `not_met × 1`, and `met × 0` is not
  drawn). A lane with no nonzero group that day reads a single `0`, which
  `checkChart` has shown means "ran, nothing matched" because the day ran.
  Each count carries Show evidence (chart-spec.md section 5, `valueEvidence`,
  exported and called with the group): the records it counts as links into the
  core's records section, or the `chart.evidence.none` label for a 0. That is
  the cell's link to its side-by-side.
- **a day that did not run:** the cell is hatched, reads `chart.not_run`, and
  draws no lane. The same days are not run in every lane (`view-runs-mismatch`),
  so one mark covers the cell. A record dated on such a day (chart-spec.md
  keeps it in the population) is in no cell, so the view says so once, under
  its legend: `view.unplaced` ("2 records are dated on days that did not run,
  so they are in no cell"), counting distinct records by `seq`.
- **a day outside the window** (the grid draws whole months, so a week or a
  month open through a date has days of its month the report does not cover):
  the cell is shaded and shows only its muted day number (`data-outside`). It
  reads no `chart.not_run`, no count, no `0`, no Show evidence link and has no
  day section, and no total ("N days not run") counts it: the window's days
  are the chart's units, and a day that is not a unit was never in the report.
  No cell wording is added: the caption already states the window
  (`chart.window`). The padding before the 1st stays an empty cell with no
  number (Sherlock2's what, capsule-viewer#819).

**Over a case set** (capsule-viewer#905, #909). A page built over a case set
knows it from its one case-set signal, the `caseDays` page setting evidencebook
passes (case-day.ts; the same setting the Result's cards are dated by, so the
two never disagree): the days given for the `case_bundle` records the claims
cite are the Result's case days (`caseSetDaysOf`). No view member says it, so a
chart declaration is the same on every page. With case days:

- a day that did not run, is not a case day and has no row in any of the view's
  charts reads `chart.no_cases` ("None"), on the calendar, the timeline's
  bands (`data-no-cases`) and by-period's notes (`period.no_case_days`). Any
  other day that did not run still reads `chart.not_run`;
- when every row the view counts or reads as a run is dated by its day's start
  as written (`{day}T00:00:00Z`, as evidencebook-skills run_case_set.py dates
  them), the day sections drop their Time column and the view says
  `calendar.day.dated-by-day` ("Records are dated by day."). One row with a
  clock time keeps the column for every row, so no time a row carries is
  hidden.

Without case days (every report.sh page) nothing changes: "Not run" means a
missing run row, and a genuine 00:00 prints.

The table is the text alternative, so there is no hidden SVG. Print keeps the
table. A calendar's seven columns are equal in width, and it fits a phone's
width with all seven weekdays (on a screen below 600 px its cells use 10 px type
and wrap long words, "Show evidence" only between its words), and a day section's record links wrap inside their cell; the
other views' tables scroll inside their own container (the same wrapper the
chart table uses). Weekday headers are core words.

### By-period

One `<table class="cv-period">`. Rows are the requirements: the union of the
values of each chart's key channel besides `x`, sorted as the checker sorts a domain, with their types kept (the charts must agree on one type). Columns, in order:

1. the requirement field, as code;
2. one column per Monday-start UTC week that has a day in the window, headed
   `period.week` ("Week of 2026-09-07", the week's Monday, which may fall
   before the window on the first week). Each cell is the `count` chart's sum
   over that week's days **that ran**; the cell also reads `period.not_run_days`
   ("2 days not run") when some of the week's days in the window did not run,
   and reads `chart.not_run` instead of a number when none of them ran, or
   `chart.no_cases` when, on a page over a case set, none of them ran and
   none was a case day; a summed cell notes its days that were no case day
   (`period.no_case_days`). A requirement with no group in a week that ran reads `0` with the `none`
   label;
3. one column per `columns` entry, headed by its id as code, holding the
   window total for that requirement from that chart (sum over run days). It
   carries `period.not_run_days` for the days of the whole window that did not
   run, and reads `chart.not_run` when no day in the window ran.

`out_of_scope` and `not_yet_in_force` are therefore columns of their own and
are not in any week cell. A week cell and a column total carry Show evidence
(the union of the records of the groups they sum, as one synthetic group).

A week that straddles the window edge is one column with the days it has
inside the window. The cell never counts a day outside the sealed window.

### Calendar cells, timeline and co-failure (capsule-viewer#172, Steven's Terms Pack frames 2 and 11)

Status: additive members of the same public format. A door of the kind this
note already records (an additive page format with no new product meaning, no
spec text): engineering's call, with Sherlock2's door confirmation.

**Lane `role` and `classes` (calendar).** A calendar lane may carry `role`
(`activity`, `judgment`, `adjudication`, each on at most one lane) and, on a
keyed lane, `classes`: each value of the key channel, by its text, to `good`,
`bad` or `open`. A calendar with any `role` draws the canvas's cell; with none
it draws the lane list above, unchanged. A value with no class is refused
(`view-lane-role`): a value that counted as nothing would be a figure the page
made up. The viewer holds no list of values: the pack declares which verdicts
are good, bad or open.

The cell, from the checked groups alone: the day (a link to its section), the
activity lane's count, `judged · {good} · {bad}` (plus `{open}` when there are
some) from the judgment lane, a bar of those three shares (SVG widths) and, from
the adjudication lane, `◆ {n} recorded · all concur` or `· {k} differs` (the
lane's `good` values concur, its `bad` values differ; a lane with no `classes`
states only the count). The cell is green when at most one judged case is not
good and most are good, red when more than half are bad, and amber otherwise
(one judged case that was not met is red); a day with no judged
case is uncoloured. The legend states the three colours and the diamond. Each
day that ran has a section under the grid: the heading (weekday, month, day,
count, judged), the lanes' counts with Show evidence, and a table of the
activity lane's records (time in UTC from the chart's time field, and a link to
the record in the bundle). A day that did not run has no section and is not a
link, unless it holds a case of a case-set page: then its section says Not run,
counts nothing and lists the case (capsule-viewer#942).

**The one calendar of a report page (capsule-viewer#942).** A whole tile is one
link to its day's section, the day number stretched over the tile, so a click
anywhere on it or Enter on its focused number opens the section; only a day
whose section lists something (a case, or a record of the activity lane) is a
link, and a day with no data, a None day and an outside-period day link
nowhere. A calendar with no lane role keeps its counts and Show evidence
controls in its tiles and no tile is a link. On a case-set page each day's
section lists that day's cases first ("Conversations this day"), each a link to its
card on the report (`#case-<id>`, the id the Result's claims carry before
`::`); where the page draws no card for a case, the click opens its record.
Under the grid the page says once how its days are dated (the report's own
dating statement: source time or record time, the sealed day or span, the
time zone caveat), never on each tile, and how many of the cases the page
dates fall outside the calendar's window, of how many ("{n} of the {total}
dated cases fall outside this calendar's window:"), followed by those cases'
links. A case is listed on the day its card gives it: when its records give two
days it is listed on none, as its card dates it on none; its record fallback is
the dating record that names it. The legend names the ◆ only when some tile
draws one. When the core draws a checked calendar, the Outcomes report draws no
Day by day of its own beside it; with none (no chart passed, or one the checker
refused) its Day by day stays the page's calendar, and there too a tile with
conversations is one link to its day's list of conversations under the grid,
each opening its card.
A producer that passes two calendar views gets two grids, each its own
evidence with its own caption; the viewer adds none (Sherlock2, #942 thread). The nouns and verbs (`calendar.activity`, `calendar.class.*`,
`calendar.adj.*`, `calendar.legend.*`) are wording-pack words: the default packs
say "cases", "met" and "not met", and a pack such as Terms Pack's overrides
them ("conversations", "resolved", "missed").

**`timeline`.** `{"view": "timeline", "lanes": [{"id", "chart", "mark",
"classes"?}]}`: the same lane charts (a count per UTC day, at most one key
channel), each drawn as a row of marks on one shared day axis, `mark` being
`tick` (a bar whose height is the count, capped) or `diamond`. A mark's colour
is its value's class. Days that did not run are hatched across every lane. The
SVG is aria-hidden; the text alternative is each lane's list of days and counts
with Show evidence. A lane's label is the wording pack's `lane.<id>.title`
when it has one, else the id as code.

**`co-failure`.** `{"view": "co-failure", "count": {"id", "chart"}, "subject":
"<field path>"}`: the chart is a by-period `count` chart (one key channel, the
requirement, over the failing rows). `subject` names the field on each row that
says which session or conversation it belongs to. The viewer recomputes the
matrix from those rows: cell (a, b) is the number of distinct subjects with a
row in both requirement a and requirement b, the diagonal is the subjects
failing that requirement, and each cell carries Show evidence for the records
it counts. A row with no subject is refused (`view-chart-shape`).

**Not drawn, because no record carries it** (filed as producer gaps on
capsule-viewer#172): spans with a duration (the "routed to a person" lane's
resolution minutes) need a start and end per record; per-case columns in the
day section (request, per-requirement squares, band, outcome, card) need the
case's own fields; "judged Oct 30 02:00" needs the daily run's time; lane
titles beyond a wording pack's. Once the case columns are drawn
(capsule-viewer#172), the card column needs no field of its own: it links to
the case's card by its case address (below). Voice follows Sherlock2: the
words above are second person in the holder's own preview and third person
when shared, set by the wording pack the page is built with.


### Case address (capsule-viewer#243)

Status: a public page-address format with no new product meaning and no spec
text. Sherlock2 confirmed the door and that it is engineering's call
(Buzz message f07bb7b2af5119fd30f8a7e0712ab5669f1ac702fdb0382b2e48396c496c1bd5 (channel 0d760ea3-529d-4dec-b309-24184967f8e0);
the proposal and the options it was chosen over are on the issue, first filed
as evidencebook#381).

**The address.** `#case-<case id>`, the same shape as a record's
`#record-<id>`. The case id is the one every claim id already carries
(`<case id>::<criterion>`), the key the pack's `day_record.cases` uses
(evidencebook-skills#99), such as `tau2:airline:task-29:trial-0`. A link
percent-encodes it (`caseHref`); the page decodes it. No record, pack or book
carries the address, so it names nothing a bundle does not already name.

**What it names.** The case's card on the report page: the Outcomes page's
per-conversation card (the one holding the spot check, headed "Conversation 29") and the EU AI Act page's per-session card. Each carries
`data-case` with its case id. Matching is on the whole id, so `task-2` never
opens `task-29`, and a judge's `<root>/<capsule>` id never opens `<root>`.

**Valid only inside a page that draws the card.** It is a fragment of one
report page, not a permalink: it means nothing outside that page, and a page
that draws no card for the case (the EU AI Act page lists a session only
under the tests it misses) opens nothing for it.

**Resolving.** Where script runs, a page opened at the address, or whose
address changes to it, opens the card and every toggle that shows it, as
`#record-` does: each toggle around it, and the toggle of an expandable row
whose detail row holds it (the EU AI Act page's test rows, the Outcomes
page's rule rows). Cards are built when their toggle first opens and one case
can be listed under several toggles, so each toggle that lists cards says
which cases it lists, and when no card is drawn yet the page builds and opens
the first toggle in page order that lists the case. A card takes the element
id `case-<case id>` when the body that holds it is built, unless a card of
that case built earlier already holds it, so the address lands on the first
card of the case built. A case no toggle lists builds and opens nothing. A
page that runs no script builds every body in page order, as the scripted
page does when every toggle is opened, so both anchor the same card, and on
the static page the fragment is a plain link: a browser that opens
`<details>` for a fragment opens the toggles around the card. A card in an
expandable row's detail row (the EU AI Act page's test rows, the Outcomes
page's rule rows) is reached, on the static page only, by a stylesheet rule,
`tr.x-detail:has(:target)`, which shows the detail row that holds the target,
since the row's toggle is not around the card. The rule is scoped to a page
that carries the static notice, so on the scripted page the row still follows
its toggle. On the static page a row so shown cannot be collapsed while the
address names its card. A fragment that does not decode names no card.

### Words

Every new string is a core word, locked like the `chart.*` entries
(`LOCKED_ENTRIES`), and is public text for Sherlock2:

| Key | String |
| --- | --- |
| `calendar.weekday.1` to `.7` | `Mon` `Tue` `Wed` `Thu` `Fri` `Sat` `Sun` |
| `period.week` | `Week of {date}` |
| `period.not_run_days.one` / `.other` | `{n} day not run` / `{n} days not run` |
| `view.unplaced.one` / `.other` | `{n} record is dated on a day that did not run, so it is in no cell` / `{n} records are dated on days that did not run, so they are in no cell` |

Reused: `chart.not_run`, `chart.window`, `chart.derived`,
`chart.population.*`, `chart.evidence.*`, `chart.refused`. A view carries the
derived label once, a caption with its window, and a legend with each chart's
id as code and its own population (`chart.population.*`); there is no total,
because two lanes that count the same record would add it twice. A month is
drawn as its ISO `YYYY-MM` in the table caption, which needs no word. `chart.refused` names a view's reason the same way;
the reasons are `view-*` strings or a chart reason.

## 4. Packagings and the Go twin

`html`, `embedded` and `static` draw views like charts. `fragment` is
unavailable (`fragment-has-charts`). Go's offline builder checks each `charts`
entry with `go/chartspec`: a chart spec with `Check`, an entry with a `view`
member with `CheckView`, the Go twin of `ts/src/report-view.ts`
(capsule-viewer#156). Both implementations run the shared vectors in
`vectors/view-spec/`, so a Go-built page carries a view only when the same
refusals that stop the TypeScript builder passed, and the browser runtime
draws it. `Check` itself still refuses a view entry
(`chart-unsupported-member`), so a caller that does not route by `IsView`
never draws a view unchecked.

## 5. Tests

Fixtures are literal objects (`ts/test/helpers/view-fixtures.ts`), a pure
function of that file, sealed into a committed VALID bundle by the test sealer
as #82's golden is (`ts/test/testdata/views/`). The book: September 2026, a
`daily_run` on 26 of 30 days dated by `event_time_claim`, each with
`statement.judgment`; case records carrying `statement.requirement` and
`statement.verdict`, among them `out_of_scope` and `not_yet_in_force`; and an
`adjudication` record on every sixth day. The calendar declares three lanes
(`activity`, `judgment`, `adjudications`, as #120 asks for the day's
activity, judgment and adjudications), so the third is under test. The days not
run are the 10th (a Thursday) and the 28th to 30th (the last partial week, fully
not run), so a mixed week and a fully not-run week are both golden. A case on
each of the 10th, 28th and 30th and an adjudication on the 30th sit on days that did not
run (the 29th has none):
`view.unplaced` reads 4. The lane ids and requirements are a fixture's, not
the viewer's: a second pack with other ids needs no code change.

- **Goldens** (byte for byte in CI): the calendar and the by-period section of
  the sealed page, from the committed bundle and committed view specs.
- **Negative, the day with no daily run:** the 2026-09-10 cell reads
  "Not run", not `0`, in every lane, and the old rendering (a view that counted
  the day as `0`, here the spec's own stated values) is refused by
  `chart-aggregate-mismatch`.
- **A week column:** the week of the 7th reads its sum plus "1 day not run"; the
  week of the 28th is fully not run and reads "Not run", never `0`. A column
  total carries "4 days not run".
- **A window that is not whole months:** a week, a month open through a date
  and a month sealed from the 2nd are positive vectors (`pos-calendar-week`,
  `pos-calendar-month-open-through-a-date`, `pos-calendar-window-from-the-2nd`);
  `ts/test/report-view-window.test.ts` draws them, both calendar forms, and
  holds each outside day to its muted number alone.
- **Refusals**, one case each, every negative naming the positive it changes:
  `view-unsupported-member`, `view-chart-shape` (a month unit, a `sum`, a
  keyless chart in a by-period, charts grouping by different fields),
  `view-runs-unsealed` (a plan with no window node), `view-runs-mismatch`
  (two lanes naming different run records), `view-overlap`, a constituent chart that fails its own
  check (`chart-field-missing` on a view field absent from the dataset), a view
  with no dataset (`chart-no-dataset`). A bar keyed by `color` as the
  requirement draws the same table as the `rect` keyed by `y`; a keyed lane
  that matches nothing reads `0` on every day that ran; a requirement field
  holding more than one type is refused (`view-chart-shape`). A chart's own
  refusal keeps its pointer, prefixed with the entry's (`/lanes/1/chart/...`).
- **Pages:** html (checked and drawn), static (drawn at build time, passes
  `static-carries-script`), fragment (unavailable), a failed bundle (no L1),
  and a mismatching view (notice, never the table).
- **5a:** every nonzero cell value has Show evidence whose records are in the
  core's records section; every zero has the `none` label.
- **Shared vectors** (`vectors/view-spec/`, capsule-viewer#156): the positives
  of every view kind and a negative per refusal above, each naming its base,
  generated from the fixtures above and run by `ts/test/view-spec-vectors.test.ts`
  and by `go/chartspec`. A vector states the reason and the pointer a refusal
  carries, and, for a view that draws, each chart's recomputed values and the
  co-failure matrix.
- **Go:** `go/emitter` builds a page from the committed bundle and view entries
  and carries every kind; a failing view refuses the build.
- **Empty category domain:** a by-period month with no not-met cases still
  reads "Not run" on the weeks no run covered (`units`).
- **Browser:** the calendar and the table, scripts on and off, print and 390 px,
  no CSP violation.


## 6. One page, four views (capsule-viewer#801)

Status: design for capsule-viewer#801 Requirements 1 to 3 and Steven's
2026-12-05 additions; Requirement 4 (the Goose deal History view set, after
the freeze) is not in it. How ack:
https://github.com/action-state-group/capsule-viewer/issues/801#issuecomment-7444665964.

### Sources

| Ref | Where | What it fixes |
| --- | --- | --- |
| [u1635] | ops `neutral` u1635, Steven 2026-12-02 03:12Z | one template, four views of one Result, All obligations first; a regular page is the size target; u1629's order (result, counts, Not met links, banner) stands |
| [s1205] | capsule-viewer#801 comment 7433149208, Steven 2026-12-05 | "1st do overall, then by day/week, then by contact and other, selectable at the top, but it should include all the same conversation and tool information"; only the selected view is drawn; each conversation once per view; days not recorded rather than inferred |
| [spot] | capsule-viewer#801 comment 7443427280 | the airline spot check appears once in the selected view; the page is "less wordy" |
| [r16] | evidencebook#1209 comment 7330029499 and #801's Constraints | the person is the committed field `counterparty_ref`; a copy for anyone else carries the commitment only, never the opening |

### What the page repeats today

Measured on `main` at 7ddc87c0 with `ts/test/report-views-measure.test.ts`
(jsdom, every drawer opened, text above the trust section). The EU week page
(`eu-case-set-week`, built as the quickstart page Steven read is) names its
10 conversations 744 times, one of them 115 times; all 744 are in the
requirement section ("What was checked" and "Where requirements were Not
met"), because each requirement's drawer draws the full card of every
conversation it lists. The airline week page names them 192 times, 172 in the
rule drawers (219,799 words). With every drawer closed the two pages read
6,947 and 1,401 words above the trust section. The rest of the page stacks
the other views one after another: the obligation cards, Findings, the
judge's blind checks and the calendar.

### Amendment: the views move into Conversations (#2421, #2424)

Steven's yes and Sherlock's rulings of 2026-12-21 (evidencebook#2421, Buzz
ae4c460c, b4dfb7a5, f351c2ef) replace the page-level switcher below for the
Outcomes and EU reports; where a paragraph below disagrees, this one governs
and the paragraph is the 12-05 history.

- There is no page-level "View" row and no "selectable at the top" (the
  12-05 ruling). The Conversations section holds two independent controls
  (script only): **Status**, All / Met / Missed / Could not decide, at every
  width (a conversation that is unverified counts under Could not decide; one
  where nothing applied is in All only), and **Group**, List / By day / week /
  By contact, By day hidden when every case is from one day. The Group row
  is the radio group `cv-views` (`data-view-pick`), drawn in the All pane
  just before the list.
- The All pane is the page's own body (rules, charts, blind checks, list)
  and is never hidden; choosing another Group only marks it
  `data-list-hidden`, which hides its conversation list, and shows that
  group's pane after it. Rules has no control: it is already by rule, so
  "All rules" and "By rule" are gone.
- There is no By rule view on the Outcomes report and no By obligation view
  on the EU report. The EU obligation cards, with the cards' heading and the
  in-force obligations no session decided, are a permanent block at the head
  of the Rules section, at every width and in print. The generic page keeps
  By requirement. A chart of a view the page does not offer goes to the All
  slot.
- Status is a CSS filter on `data-case-status` (screen only): cards and rows
  carry their conversation's filter, `all-only` when no filter names it, and
  a group with no matching row is hidden. An address that names a conversation
  (or a rule inside its card) that the filter hides returns the filter to All.
- No script: the list is drawn plain, and By day and By contact are closed
  `<details name="cv-views">`; no Status or Group row is drawn.
- Print: the other groups never print, and the List prints whatever is chosen:
  one copy of each case card, as #1281 and #2416 H say (the two-page summary
  of a page with exceptions is unchanged).
- #2424: a rule cell's supporting records are mounted with its closed
  drill, so a record's "Cited by" list counts them at the default depth; a
  count that lists more records than conversations says why in one line,
  read from how the counted claims cite the records.

### The switcher (12-05; superseded by the amendment above)

One component, `viewSwitcher` in `ts/src/report-front.ts`, which
`ts/src/contract-report.ts` draws once for every grouping (`lines`, `groups`,
`generic`), so the three pages keep one template (C in capsule-viewer#556).
It sits at the head of L1, after the module's header and counts in L0 (the
core strip and the Result line stay above it, as u1629 orders; producer text
never opens in L0, presentation contract section 6) and before the view's
body; the
trust section and Technical details stay below every view, outside the
switcher (capsule-viewer#693 owns them). The bare Result page the core draws
when no report module applies (`renderResultPage` in evidence-graph-view.ts:
claim ids by verdict, no wording pack, no conversation) is the core's
fallback, not the report template, and keeps its one list.

It is a native radio group: a `<fieldset>` with a legend and one
`<input type="radio">` plus `<label>` per view, in Steven's order: All
obligations, By day / week, By contact, By obligation. Every view is always
listed; a view the Result cannot fill says why inside it (below), so the
tabs are the same on every page.

**State** is the checked radio and nothing else: no URL member, no storage.
Every open starts on All obligations, except, where script runs, when the
page's address names a target inside another panel (Addresses, below).

**Panels.** Each view is a `<section data-view-panel="all|day|contact|obligation">`.
On the page that runs script only the checked panel is shown; the others are
`hidden`. All obligations, the default, is built at draw on every page,
whatever the address. Each other panel is drawn at once as a frame holding
only its slots for the core's charts (below); everything else in it is built
the first time its view is checked, and never again. Panels are not `<details>`, so
`report-levels.ts` gains one registry for them beside the toggles'
(`deferPanel`, `fillPanels`): `fillPendingBodies`, which the core calls to
open a Not met row, never builds a panel, and `fillForNoScript` builds every
panel in view order, then every toggle body, before the `static` packaging
serializes the page. A built panel runs what a built toggle body runs today
(`expandMarksIn`, `anchorCases`, `openBuiltToDepth`) and then the host's depth
policy, `applyDepth`'s, over the panel: at L1 its level-1 toggles (the
requirement drawers and rows that sit in L1 today) open, at L2 every toggle
and Show evidence list does. The policy is one function both call, so a panel
built late opens exactly as one built at draw would.

**No script.** A CSS switcher cannot follow a link: on a page with no script
a link into a view that is not shown would land on a hidden target (design
review rounds 1 to 3 found this class three times; see Review, below). So
the `static` packaging draws the views not as radios but as one exclusive
group of native toggles, `<details name="cv-views">` with the view's name as
its summary, All obligations open. Opening one closes the others, and a
browser opens the closed `<details>` that holds the target of a followed
link, which the static page already relies on for `#case-` addresses
(section 3, Case address). Every link on the static page therefore lands on
a visible target, from `file://` with no network and no script, except a
number inside a calendar day section, which the calendar already hides
unless the section itself is the target (`chart-view.ts`; pre-existing,
capsule-viewer#1046). `packageStatic` tells the report it draws a page with
no script through one render option it passes beside `format: "html"`
(which keeps HTML module resolution), and the report draws the toggles only
then. The view toggles are page chrome, not report levels: the one nesting
rule (report-levels.ts, SEAMS ruling 11) counts the toggles inside a view,
and `nestingProblems` does not count a `details[name="cv-views"]` ancestor;
the rule's text there says so. The radios,
their `:has()` rule and the reveal path are the scripted page's only; the
radio rule is part of the report stylesheet the page runtime already hashes
for its CSP (the TypeScript emitter's and the Go emitter's style lists).

**Print.** The page prints the view on screen, as it shows it. Every view
holds every claim and every conversation's card (below), so printing one
view leaves nothing out.

### What each view holds

Each view is built from the one model its grouping already reads
(`LinesModel`, `ComplianceModel`, the generic rows); no view reads anything
another view does not.

**One card home per view.** On the Outcomes and EU AI Act pages a
conversation's card (today's level-2 card: its conversation, its tools, its
spot check, its rules, built by the grouping's own builder, `renderConversation`
or `renderSession`) is drawn **at most once per view**, in that panel's
conversation list, which sits at the foot of the panel outside any choice
inside it (Day or Week, the picked requirement). Everywhere else a view
names that conversation is a compact row: its name, its verdict for the
row's requirement and a link to its card in the same panel. A requirement's
drawer lists compact rows, never full cards: that is the change that removes
the repetition measured above. The generic page has no conversation card
(its claims are rows, `drawGeneric`), so there a claim's row is what each
view draws once and links to; no card is added to it.

- **All obligations** (default). The module's header and counts (Outcomes:
  the tiles, title and meta; EU: the header card, pins, reports and tiles;
  generic: its header); one row per requirement (Outcomes: the lines table;
  EU: the "What was checked" table; generic: its rows), each non-zero count
  a link to the claims it counts (an expandable row whose detail lists the
  compact rows, as the Not met links do today); then the report-wide parts
  that belong to no other view, each once: Findings, the judge's blind
  checks, canvas notes, Not yet in force; then the conversation list. The EU
  obligation cards move to By obligation and the Same customer section to By
  contact, so neither is drawn twice.
- **By day / week.** The producer's checked calendars (sections 2 and 3),
  which the core places in this panel, with a Day / Week choice inside it (a
  second radio group, the same rules). Day: each calendar and its day
  sections, as today. Week: for each calendar, one row per Monday-start UTC
  week of its window, from its own checked units and groups through the
  by-period week bucketing (`renderByPeriod`'s weeks and `emptyCell`,
  extracted, not copied): each lane's count summed over the week's days that
  ran, "N days not run", "Not run" for a week none of whose days ran, "No
  cases" for a case-set week every one of whose days had no case, and Show
  evidence on every non-zero cell. Claims are placed by the first calendar
  the checker accepted, in the order the producer passed them (a second
  calendar is drawn with its own evidence and places no claim): each claim
  of a case the calendar dates on a day goes under that day and its week,
  each other claim under one last row, "Not in the day calendar"
  (`viewset.day.undated`). With no accepted calendar, the view says why and
  lists every claim under one row, "Not dated" (`viewset.day.undated.none`):
  `viewset.day.none` when no calendar was passed (the page states only that
  it came with no day calendar, not what the Result carries), the refusal
  notice
  (`chart.refused`) when one was refused. It never dates conversations by
  their claims' or records' times. This retires the Outcomes page's own Day
  by day fallback (`renderCalendar` in outcome-report-view.ts,
  capsule-viewer#942), which dated conversations by their records when no
  calendar was passed (Sherlock2 confirmed, below). A week row whose week
  runs past the end of the calendar's window is partial and says so,
  "through {date}, period open" (`viewset.week.partial`, the PM ruling u328
  on named periods); the days after the window are outside it, never not
  run. The pages Steven reads are built with their calendar: evidencebook-skills'
  `report.sh` and `run_case_set.py` pass it (`--charts`) whenever their build
  has one, and the quickstart week pages in this repository's tests carry it.
- **By contact** (Steven's 12-05 word; it replaces "By user" in u1635 and
  #801's Requirement 2). Today's Same customer section (`subject-history.ts`, the
  Terms Pack canvas's Outcomes frame 5) becomes this view, extended: one
  group per contact, headed "Contact {contact}" (`viewset.contact.group`; the person-field
  wording, evidencebook#1209 comment 7330029499: never "{contact}'s
  conversations"; Sherlock2 shortened it in the PR review), its conversations, the existing timeline
  and follow-up link, and its counts across the requirements (met, not met,
  could not decide; a requirement none of its conversations reached reads
  "not run", never 0), each non-zero count linking to its claims.
  Conversations with no contact form one last group, "No contact recorded"
  (`viewset.contact.unknown`), so the view counts every claim. Where the key
  comes from and what a copy shows are under Contacts, below. A Result with
  no contact key for any conversation says so (`viewset.contact.none`) and
  lists every claim under "No contact recorded". A conversation whose
  contact is recorded but that this copy does not group (a subject history
  the copy may not group, Contacts below) goes under "Contact withheld in
  this copy" (`viewset.contact.withheld`) instead, and a view with no
  grouped contact then says "This copy withholds contacts, so its
  conversations are not grouped by contact." (`viewset.contact.ungrouped`) in place of `viewset.contact.none`: the page
  states only what it knows (Sherlock2, PR review). No fixture in this
  repository, and neither of Steven's 12-04 week pages, carries a contact
  key, so on today's pages this view says that.
- **By obligation.** One requirement at a time, picked from a list of the
  requirements (a radio group, the same rules; the first requirement in the
  All obligations order is checked on open). The picked requirement shows its
  decided obligation card where the grouping has one (the EU obligation
  card), its counts, and its claims as compact rows; the panel's conversation
  list holds each card once. Requirements are keyed as the module's
  requirement table keys its rows, so each view partitions that table's
  rows: by `(contract_ref, requirement_ref)` on the generic page
  (generic-report-view.ts), so two contracts' requirements with one name
  stay apart; by the criterion on the Outcomes and EU AI Act pages, whose
  tables draw one row per criterion.

**Where the core's charts go.** Today the core draws the producer's charts
before the module and puts them at the head of L1, or, on the EU page, into
the module's `[data-charts-slot]` (`placeChartsInSlot`), which then decorates
the calendar. The panel frames hold the slots from the start, so
`placeChartsInSlot` runs once at draw, as today, and the EU decoration with
it: `calendar`, `timeline` and `by-period` entries go to By day / week;
`co-failure` to By obligation; a plain chart spec, and a refused entry whose
kind cannot be read, to All obligations; any other refused entry's notice
where its kind would go. The charts are the core's existing output, placed in
a hidden panel until it is shown; the panels' own rows are still built only
on selection. Pages with no switcher keep the charts at the head of L1.

### Counting: every view counts the same claims

The unit every view counts is the Result's claim (on the Outcomes and EU AI
Act pages a claim of a case, `<case id>::<criterion>`; on the generic page a
claim by its own id). Each view **partitions** the claims the module's
requirement table counts today: every such claim falls in exactly one group
of each view, a catch-all group included ("Not dated" when the page has no day
calendar, "Not in the day calendar" when it has one; "Contact withheld in
this copy" and "No contact recorded" in By contact), so each view's totals by verdict equal that table's, on
every page, including a view that cannot sort its claims (all of them then
sit in the catch-all). The views add no population of their own: how that
table's counts meet the sealed aggregate (calibration claims, a sealed figure
the claims do not bear out and its count-mismatch marker, core-strip.ts) is
unchanged and said where it is said today. The tier rules the module already applies stay: informational rows, not yet
in force and failed claims keep their own columns and notes in every view,
and the must-have totals note (contract-report.ts) is drawn once, above the
switcher. A report page's line that the sealed figures count informational
rules sits in the core strip's card (capsule-viewer#1044, #1163). The calendar's lanes count records, not claims, by their own
population (`chart.population.*`), as today; the By day / week view shows
both and never adds a lane count to a claim count. A record dated on a day
that did not run stays in `view.unplaced`, and the cases the calendar does
not date stay in its outside-the-window list (`calendar.cases-outside`).

### Contacts and what a copy shows

One renderer draws contacts, the By contact view; nothing else on the page
groups conversations by person. The contact key, per conversation, from the
first of these the Result carries for any of its conversations (one view
never mixes two sources):

1. the committed field `counterparty_ref` of the case's verified nested
   `subject_root` (evidencebook#1209; a case-set Result over case books,
   evidencebook#1210), read only from the root `case-nested.ts` has already
   checked (the nested bundle verifies, its checkpoint is the statement's,
   its root's `subject_id` is the claim's case). A case whose root is
   missing, withheld or does not bind is "No contact recorded". In a bundle
   the field is a salted commitment; the opening stays in the holder's store
   and no bundle carries it;
2. the producer's `x-<pack>.subject_history` handle, under the rules
   `readSubjectHistory` already applies (grouped only on the operator tier,
   or on a shared member salted per share), plus the page's own audience: an
   operator-tier member is grouped only on a page whose render states it is
   the holder's own copy: the caller's own `trust.copy` is `private`. The
   gate reads the option as the caller gave it, not the host's value, which
   defaults an omitted copy to `private` for the trust section
   (evidence-graph-view.ts `copyOf`); that default stays for the trust
   section.
   The `static`, `embedded` and offline packagings pass no copy today, so on
   them only a shared member salted per share is grouped; a shared copy
   exported by any packaging never groups operator-tier data.

**Labels.** A contact is drawn by the short form of its key (`shortHandle`,
today's Same customer label: a commitment's or a salted handle's short
form), which #801's Constraints allow on any copy; it is stable for the same
Result in every render and every view. No opening is ever drawn, because no
bundle carries one and no producer passes one to a page; no openings input
is added here, so a person's name is drawn on no copy. The full key is not
written into the page as an attribute (the Same customer section's
`data-handle` goes; the group carries the short form). Disclosure does not
widen; where the page does not state the holder's copy, it narrows (today the
Same customer section groups operator-tier members on such a page).

### Addresses

`#case-<id>` (section 3, Case address) stays the public address of a case's
card on the page and names the card in **All obligations**, whose
conversation list holds every case: `anchorCases` gives `case-<id>` only to a
card in that panel, whichever panel is built first. Cards in the other panels
carry `data-case` and the panel id `cv-<view>-case-<id>`; a compact row links
to the card in its own panel. Expandable-row ids (`cr-x-*`) and Show evidence
ids take the panel's view as a prefix outside All obligations, so no id is
drawn twice.

Where script runs, one reveal path serves every target, `revealTarget`
(report-levels.ts, extending `revealCase`): a target inside a panel that is
not shown checks that panel's radio, builds the panel if it is not built,
then opens every toggle around the target. The hash handler
(`revealRecordsByHash`) sends every fragment to it, on open and on every hash
change: an id the page holds is revealed where it is; an id with a panel
prefix (`cv-<view>-`) builds that panel first; any other id not yet on the
page (a `#case-` card or a Show evidence number of All obligations not built
yet) builds All obligations first. The core's Not met links (their rows are
in All obligations) and the "Cited by" links go through it too. On the page with
no script the browser opens the view toggle that holds a followed link's
target (No script, above), so every address and link lands on a visible
target.

**"Cited by"** (evidence-graph-view.ts, `linkCitedBy`) runs once at draw, as
today, over All obligations (always built at draw) and the chart slots (the
core's charts are placed at draw), so every record a number of the page's
requirement table or of a producer chart cites keeps its line, as
capsule-viewer#83 shipped it; it is not run over the other panels' lazily
built bodies, so no record gets a second line. On the scripted page its
links go through `revealTarget`, which switches views; on the static page
the browser opens the view toggle that holds the target.

### Words

New words are core words in every contract-report pack (`viewset.*`), public
text for Sherlock2's wording review:

| Key | String |
| --- | --- |
| `viewset.legend` | `View` |
| `viewset.all` | `All obligations` |
| `viewset.day` | `By day / week` |
| `viewset.contact` | `By contact` |
| `viewset.obligation` | `By obligation` |
| `viewset.day.day` / `viewset.day.week` | `Day` / `Week` |
| `viewset.day.none` | `Days not recorded: this report came with no day calendar, so its conversations are not dated.` |
| `viewset.day.undated.none` | `Not dated` |
| `viewset.day.undated` | `Not in the day calendar` |
| `viewset.week.partial` | `through {date}, period open` |
| `viewset.contact.group` | `Contact {contact}` |
| `viewset.contact.unknown` | `No contact recorded` |
| `viewset.contact.none` | `No contact is recorded for these conversations.` |
| `viewset.contact.withheld` | `Contact withheld in this copy` |
| `viewset.contact.ungrouped` | `This copy withholds contacts, so its conversations are not grouped by contact.` |
| `viewset.obligation.pick` | `Obligation` |

The Outcomes pack says "rule" where the others say "obligation": `All
rules`, `By rule`, `Rule` (the rule noun of capsule-viewer#1044); the
generic pack says "requirement", its noun everywhere else: `All
requirements`, `By requirement`, `Requirement`; the EU AI Act pack keeps
`All obligations`, `By obligation`, `Obligation`.
Sherlock2 reviewed these words (below).

### Tests

- **Days on Steven's pages:** the quickstart airline and EU week pages
  (`ts/test/testdata/*-case-set-week.*`) draw days and weeks in By day /
  week, never the "Days not recorded" line.
- **Switcher** (jsdom, every fixture in `contract-report-cases.ts` but
  `result`, and the four quickstart week pages): four views in order, All
  obligations checked on open; only All's rows are built before a switch;
  checking a view builds it once and hides the others; checking it again
  builds nothing; opening a Not met row (`fillPendingBodies`) builds no
  panel. The `result` fixture keeps the core's one list and no switcher.
- **Counts:** per fixture and view, the set of claim ids the view's groups
  hold equals the claims the requirement table counts, each once, and the
  totals by verdict equal that table's; every non-zero claim count links to its
  claims. Cases: a record in two lanes, a record on a day that did not run, a
  case outside the window, no calendar, a refused calendar beside a valid
  timeline, two overlapping calendars, no contact key, generic claims with
  no case, a sealed count the claims do not bear out, a calibration claim,
  and daily run records with no calendar passed.
- **Once per view:** with every drawer of a panel opened, each case has at
  most one card in it; the opened card's conversation, tool and spot check
  text is the same in every view (compared on text, since ids are per
  panel).
- **Measure:** `report-views-measure.test.ts` selects each view and reports,
  per fixture and view, words and names with every drawer closed and again
  with every drawer opened, each name occurrence counted by the name the
  page prints ("Conversation N", with ", trial M" after a first run, one case each in the measured fixtures,
  whose cases are one model's); the PR body gives before
  and after, and the airline spot check counted once in the selected view.
- **Contacts:** a test-only fixture whose conversations carry contact keys
  (a subject history on the operator tier, and case roots with
  `counterparty_ref`), so By contact is built and checked non-empty; a page
  with no copy stated and one stated as the holder's,
  each given an operator-tier handle, by direct render and through the
  `static`, `embedded` and offline packagings (which state no copy), a
  shared page given an operator-tier handle, a handle not
  salted per share, a `counterparty_ref` root that binds, one with the same
  subject id that does not bind, mixed sources and a single contact: grouped
  only as the rules above say; the drawn page (the DOM the module writes,
  apart from the embedded bundle) holds no full handle or commitment; the
  serialized page holds no opening.
- **Addresses** (browser, script on): opening at `#case-<id>`, at a panel
  id and at a Show evidence number of All obligations, then at `#case-<id>`
  again (All's card holds the address after a panel-id open), a compact-row
  link after a switch, a Not met link and a "Cited by" link while another
  view is checked: the target is visible each time. Script off, static page
  (views as `<details name="cv-views">`): with By day / week open, a chart's
  evidence link to a record, then that record's "Cited by" link to a number
  in All obligations; a `#case-`, a `#record-` and a panel-id address opened
  fresh; a compact-row link: each target is visible, and one view toggle is
  open. A record cited only by a chart outside All obligations keeps its
  "Cited by" line.
- **Depth:** at host depth L1 and L2, a panel built by a later switch opens
  the same toggles as the same panel built at draw.
- **Browser** (headless Chrome, existing harness), script on and off, and a
  Go-emitted offline page under its CSP: every view, Day / Week and the
  requirement pick operated by click, one Show evidence opened; print of a
  non-default view; at 1280 px the first screen holds the aggregate, the
  module line and the counts; at 393 px no sideways scroll in any view.
- **Static page:** the serialized `static` artifact holds one
  `details[name="cv-views"]` group with All obligations open and no radio;
  `nestingProblems` over the fully built static page reports nothing.
- **Goldens:** the contract-report closed and open goldens record the default
  view; one golden per fixture and view records each other view.

### Review

Design review with Codex and Kimi (the `cross-review` skill), three rounds:
the brief's two plus one the coordinator added after round 2 (round 2 left
three P1 findings, each a local fix). Round 3 left two P1 findings, and the
reassessment rule applied. One finding (the contact gate read the host's
defaulted copy) was a local fix. The others, with earlier rounds' address
and backlink findings, were one class this design introduced, links into a
view that is not shown on the page with no script, and it came back in all
three rounds: an approach problem, not a patch. The static page's views
became native exclusive toggles, All obligations is always built at draw,
and "Cited by" runs at draw over All obligations and the chart slots. The
coordinator approved the change and one more verify-only round. Round 4 (verify only) left no new P1: Codex's P1 there, a "Cited by"
link to a number inside a calendar day section landing on the hidden
section, is on `main` today and is capsule-viewer#1046; its two P2 findings
and Kimi's one (how the static packager signals no script, and the view
toggles against the nesting rule) are answered above (No script, Tests).

Sherlock2 reviewed the note at 61766758
(Buzz message 3d64cc2f008a69883f9debe6d40381e2c76a030be1a146a37cb38e2d83f7e317 (channel 0d760ea3-529d-4dec-b309-24184967f8e0, thread 427cb170db0295fcf4e939504384b3b4f40709052a1889d77aaae805fdbe7ef7)):
yes to retiring the Day by day fallback, to what moves where, to the
disclosure (the narrowing named in the PR and changelog) and to the drawing;
it asked for the acceptance line on Steven's pages and a test fixture with
contact keys, and set the words above; "build after 1, 3 and the words are
in; no second round needed". The Sherlock2 twin, asked first, also cited the
person-field wording and u328, adopted above as rulings it cites.

## The report pages' first screen replaces two earlier items (actionstate#2374)

On the obligation, settlement and generic report pages, the first screen of actionstate#3307 replaces
two items of capsule-viewer#1300 and #1302 (Sherlock, on actionstate#2374):

- **Limits.** The limits stand in a box, one marked line each, in place of one sentence with a "Limits"
  link. Every original caveat sentence is still on the page with the folds open.
- **Page skeleton.** These pages follow that first-screen model, not the blocks of `page-skeleton.json`,
  which the deal receipt and the History page draw.

A month report (obligations or outcomes) draws its month page in front of the full record instead,
with its limits in one line (`month-report.ts`), so neither item above describes that page.

The outcomes report and the History card are not covered: their first screen is step 3 of
actionstate#3308. The calendar item of the same issue stands: the month page draws no grid when every
day of its period reads the same.
