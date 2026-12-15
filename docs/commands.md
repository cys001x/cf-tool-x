# Command Reference

`cf` is a command-line client for [Codeforces](https://codeforces.com). This
document describes every command, its arguments, and the files it creates.

- [Before you start](#before-you-start)
- [Specifiers](#specifiers)
- [Directory layout](#directory-layout)
- [Commands](#commands)
  - [cf config](#cf-config)
  - [cf sync](#cf-sync)
  - [cf (interactive shell)](#cf-interactive-shell)
  - [cf start / cf end](#cf-start--cf-end)
  - [cf db](#cf-db)
  - [cf practice commands](#cf-practice-commands)
  - [cf pull](#cf-pull-ac)
  - [cf clone](#cf-clone)
  - [cf parse](#cf-parse)
  - [cf statement](#cf-statement)
  - [cf material](#cf-material)
  - [cf getTag](#cf-gettag)
  - [cf gen](#cf-gen)
  - [cf test](#cf-test)
  - [cf submit](#cf-submit)
  - [cf watch](#cf-watch)
  - [cf detail](#cf-detail)
  - [cf list](#cf-list)
  - [cf ncontests](#cf-ncontests)
  - [cf futureContests](#cf-futurecontests)
  - [cf open / stand / sid](#cf-open--stand--sid)
  - [cf race](#cf-race)
  - [cf upgrade](#cf-upgrade)
  - [cf completion](#cf-completion)
- [Environment variables](#environment-variables)
- [Troubleshooting](#troubleshooting)

## Before you start

Run `cf config` once to log in and add at least one code template. Codeforces
protects parts of the site with Cloudflare. The recommended login method is
option `1) login with browser cookies (Cloudflare)`: log in with a normal
browser, export the cookies, and paste them into `cf`. The `cf_clearance`
cookie is bound to the browser User-Agent, so also set option
`9) set browser User-Agent` to the value of `navigator.userAgent` on
codeforces.com.

Commands that download source code (`sync`, `pull`, `clone`, `detail`) need a
valid session. If they start reporting a Cloudflare challenge page, refresh
the cookies and the User-Agent with `cf config`.

## Specifiers

Most commands accept one or more `<specifier>` arguments. They can be combined;
`cf submit -f a.cpp 1136 a` is equivalent to `cf submit -f a.cpp 1136a`.

| Specifier | Meaning |
|-----------|---------|
| `1136` | Contest 1136 |
| `1136a`, `1136A` | Problem A of contest 1136 |
| `gym 100001`, `100001a` | Gym contest / gym problem |
| `Cw4JRyRGXR` | Group id (10 characters) |
| `https://codeforces.com/contest/1136` | Contest URL |
| `https://codeforces.com/contest/1136/problem/A` | Problem URL |
| `https://codeforces.com/gym/100001/problem/A` | Gym problem URL |
| `https://codeforces.com/group/Cw4JRyRGXR/contest/269760` | Group contest URL |
| `https://codeforces.com/contest/1136/submission/52531875` | Submission URL |
| `p_drill_1136a` | Problem 1136a inside the practice set `{cf}/practice/drill` |

The `p_<set>_<problem>` form points at a practice set created by
`cf lpractice`/`cf opractice`. The problem part is the practice folder name
(`<contestId><index>`, e.g. `1136a`, `100001a`). It can be used wherever a
specifier is accepted: `cf submit p_drill_1136a` submits the code in that
folder, `cf test p_drill_1136a` tests it, and so on. It must be the only
specifier on the command line. The set is resolved under
the `cf` root around the current directory, and the folder must exist. Since
the problem part starts with a digit, set names may contain underscores, e.g.
`p_drill_easy_1136a` means set `drill_easy`. `cf start` and `cf end` also accept
this form and record a practice run.

When no specifier is given, `cf` derives the contest and problem from the
current directory if it is inside the `cf` folder tree.

## Directory layout

Samples, statements, and generated code are stored under the configured root
folder (default `cf`) using this layout:

```
cf/
└── contest/            # or gym/, group/, acmsguru/
    └── 1136/
        └── a/
            ├── 1136a_in1.txt
            ├── 1136a_ans1.txt
            ├── 1136a_statement.md
            ├── assets/   # images referenced by 1136a_statement.md
            ├── tag.md    # created by "cf getTag"
            └── 1136a.cpp
```

Generated files carry a problem prefix: the lower-case contest id followed by
the lower-case problem index (`1136a`). Sample files become
`<problem-id>_inK.txt` / `<problem-id>_ansK.txt`, statements and notes become
`<problem-id>_statement.md` / `<problem-id>_analysis.md`, and generated code
becomes `<problem-id>.<ext>`. The tag file from `cf getTag` is the exception: it
is always named `tag.md` without a prefix. acmsguru problems use the problem id
alone. An explicit `-f <file>` always wins over the generated name.

The root folder and the per-type folder names can be changed with
`cf config` → `8) set folders' name`. The tool walks up from the current
directory until it finds the root folder, so commands work from any problem
subdirectory.

## Commands

### cf config

```
cf config
```

Interactive menu:

```
0) login                              handle/password login
1) login with browser cookies (Cloudflare)
2) add a template
3) delete a template
4) set default template
5) run "cf gen" after "cf parse"
6) set host domain
7) set proxy
8) set folders' name
9) set browser User-Agent
```

Templates are used by `cf gen` and `cf sync` when no submission is available.
A template contains the source file path, file suffixes, and optional
`before_script` / `script` / `after_script` commands used by `cf test`.

### cf sync

```
cf sync [<specifier>...]
```

Synchronizes a contest or a single problem in one command. For every selected
problem it:

1. Fetches the samples and writes `<problem-id>_inK.txt` /
   `<problem-id>_ansK.txt`.
2. Converts the problem statement to `<problem-id>_statement.md` and downloads
   its images into `assets/`.
3. Looks up your **newest** submission for the problem:
   - If local code exists, asks `(y/n)` before overwriting it.
   - If no local code exists, downloads the submission as
     `<problem-id>.<ext>` (for example `1136a.cpp`).
4. If you have no submission and there is no local code, generates code from
   the default template.
5. If you have no submission but local code exists, keeps the local code.

Examples:

```plain
cf sync 1136          # all problems of contest 1136
cf sync 1136a         # only problem A
cf sync gym 100001    # all problems of a gym contest
cf sync               # the problem of the current directory
```

Notes:

- The problem page is fetched once per problem and reused for both the samples
  and the statement.
- The submission list is fetched once per contest, not once per problem.
- The newest submission is taken regardless of its verdict.
- Local code is detected by the known language extensions and the suffixes of
  the configured templates. Answering `n` skips that problem.
- acmsguru problems have no submission list; only samples, statement, and
  template generation apply.
- A submission that cannot be used (missing URL, unknown language extension, or
  a failed download) is treated the same as no submission: local code is kept,
  otherwise code is generated from the default template.
- A template must be configured before `cf sync` can generate code.

### cf (interactive shell)

```
cf
```

Opens the interactive shell with the timer status line at the bottom. It is the
same shell that the timer commands record into. Type a timer command
(`s/start`, `e/end`, `p/pause`, `reTimer`, `q`, `status`) or any other `cf`
command without the `cf` prefix: other commands run as `cf <line>` in a child
process in the background, so the shell keeps accepting input while a
submission waits for its verdict.

Up to 5 background jobs run at the same time; further commands are queued and
started as slots free up. A job's output is printed into the shell in order,
in batches of at most one second. When several jobs run at once, lines are
prefixed with the command so
they can be told apart; a single job prints without a prefix. The line at the
bottom of the screen shows the running jobs:

```
Jobs 2/5 · [0] submit 1136a 12s · [1] test 1136b 3s
```

Type `jobs` to see running and queued jobs. Use `kill <job-id>` to stop a
running job or remove a queued job while keeping the shell open.

The summary printed when a job finishes depends on the command: `cf submit`
reports the verdict (Accepted green, Wrong answer blue, any other verdict
red), `cf test` reports the number of passed and failed samples (green when
every sample passes), and other commands print `finished in <time>`. Colors of
the job's own output are preserved.

`config` and `upgrade` keep the terminal for prompts. `race` runs in the
background and updates its countdown below the timer. `submit` and `test` keep the terminal when they
would ask which code file or language to use, and `sync` keeps it when local
code would be overwritten. A background `submit` whose
template language is not offered by the contest fails with the valid ids;
pass one with `-l <id>`. A trailing `&` forces any command into the background
queue, for example `sync 1136 &`; keep the `&` off commands that need
keyboard input. Leaving the shell (`q`, Ctrl-C, or Ctrl-D) kills every running
job and drops the queue: background work does not outlive the shell. If the
timer stops from another terminal while jobs are running, the shell waits for
them before closing. Background jobs have no stdin, so a command that asks a
question (for example `cf sync` offering to overwrite local code) exits with an
error; run that command from a normal terminal or answer the prompt first.

Tab completes command names and the arguments of `db`, `watch`, `pull`,
`clone`, and `completion`; press Tab again to cycle, Enter to accept, Esc to
close. Up/Down recall the command history, which is stored in `~/.cf/history`;
Ctrl-R opens a reverse history search (`(reverse-i-search)`), where Enter runs
the selected entry, Ctrl-R or Up moves to an older match, Down to a newer one,
Tab or Left/Right accepts the match for editing, and Esc or Ctrl-C restores the
original input.
`q` closes the timer and leaves the shell; Ctrl-C or Ctrl-D leaves the timer
running in the background. `reTimer` ends every running problem (appending an
end event with the note `reTimer` to each `count_time.json`) and resets the
displayed elapsed time to `00:00:00`; the timer keeps running. When a problem
is still open, `reTimer` asks for confirmation first. `cf --help` prints the
command introduction.

The timer commands are also available from any other terminal as
`cf start ...` and `cf end ...`; see [cf start / cf end](#cf-start--cf-end).
The shell itself is opened by a bare `cf`. The clock restarts at `00:00:00`
every time the shell opens; problems that are still being timed stay open and
are re-based to the new session.

### cf start / cf end

```
cf start <specifier> <note>
cf end <specifier> <note>
cf start p_<set> <problem> <note>   # practice run
cf end p_<set> <problem> <note>
cf start p_<set>_<problem> <note>   # single-token practice specifier
cf end p_<set>_<problem> <note>
```

`cf start` and `cf end` work from any terminal. The timer is created
automatically by the first `cf start`. `pause`, `q`, and `status` live inside
the [`cf` shell](#cf-interactive-shell). An unknown top-level command prints
`Unknown command: "<name>"` and points to `cf --help`.

The timer status line is refreshed every second while the shell is open; the
time is printed in green and the line is redrawn in place with the same
cursor-up refresh used by `cf submit`. Typed commands appear after `>` on the
same line. Ctrl-C or Ctrl-D leaves the shell and keeps the timer state active.
There is no background daemon: the clock is derived from the timestamps in
`~/.cf/timer.json`, so the timer keeps counting even when no `cf` process is
running. Run `cf` again to see the clock.

The shell accepts every other `cf` command without the `cf` prefix, for
example `submit 1136a`, `test`, `db sync`, `open 1136a`, or `lpractice 5`.
Such a line runs as `cf <line>` in a child process below the timer, with the
same arguments and prompts as on the shell; the timer stays open afterwards.
`start` and `end` are handled by the shell itself; typing `cf start` also works
as a child command. Ctrl-C during a child command stops the child and returns
to the shell. Quotes are honored the same way a shell does for the command
line, e.g. `submit -f "a b.cpp"`.

These commands can be typed in the shell; `start` and `end` can also be run
from any other terminal as `cf start` and `cf end`:

| Command | Effect |
|---------|--------|
| `start <specifier> <note>` (`s`) | Start timing a problem or a contest. Several problems can run at the same time; only a duplicate start of the same problem is rejected. The timer is created automatically when it does not exist. Prefix the specifier with `p_<set>` to record a practice run inside `{cf}/practice/<set>`, for example `cf start p_drill 1136a "retry"`. The single-token form `cf start p_drill_1136a "retry"` is equivalent. |
| `end <specifier> <note>` (`e`) | Stop the running problem that matches the specifier. The specifier must resolve to the same folder as one of the open `start` events; otherwise the command is rejected. For a practice run use the same `p_<set>` prefix or the `p_<set>_<problem>` form. The note is stored as that problem's summary. The elapsed time of that problem and the timer total are printed. |
| `pause` (`p`) | Inside the shell: pause the timer. Running `pause` again resumes it. |
| `q [<note>]` (`exit` is an alias) | Inside the shell: close the timer, print the summary, and leave the shell. The note is stored as the session summary and as the summary of every open problem. A running problem is ended automatically with the note, or `auto end on quit`. |
| `status` | Inside the shell: print the current elapsed time, active problem and state. |

```plain
cf                                        # interactive shell with the timer
cf start 1136a "read the problem"         # from any terminal
cf end 1136a "solved"
cf start p_drill 1136a "practice run"
cf end p_drill 1136a "still wrong"
cf start p_drill_1136a "practice run"     # same as above
s 1136a "read"    # typed inside the shell: same as "cf start ..."
p                 # typed inside the shell: pause or resume
status            # typed inside the shell
q "contest done"  # typed inside the shell: close and leave
submit 1136a      # typed inside the shell: same as "cf submit 1136a"
submit p_drill_1136a                      # practice problem
db sync           # typed inside the shell: same as "cf db sync"
```

Automatically recorded nodes:

- `cf test` appends a `test` node when every sample passes.
- `cf submit` appends a `submit` node with the verdict. When the verdict is
  `Accepted`, `cf` asks `Accepted. Close the timer? (y/n)`. Answering `y` asks
  for a summary of the session, then closes the timer and prints the summary.
  The same prompt works from inside the shell; the summary is printed once.

Files:

- `~/.cf/timer.json` — singleton timer state: session start, paused flag,
  accumulated elapsed time, active problem, and the list of touched records.
- `~/.cf/timer.db` — SQLite index of the records, maintained by `cf db`; see
  [cf db](#cf-db).
- `~/.cf/history` — command history of the interactive shell (one command per
  line, mode 0600).
- `<problem>/count_time.json` — time nodes of that problem:

```json
{
  "problem": "1136a",
  "link": "https://codeforces.com/contest/1136/problem/a",
  "summary": "solved with a segment tree",
  "events": [
    {
      "type": "start",
      "time": "2026-11-05T12:00:00+08:00",
      "elapsed": "00:00:00",
      "note": "read the problem"
    },
    {
      "type": "test",
      "time": "2026-11-05T12:05:00+08:00",
      "elapsed": "00:05:00",
      "note": "all samples passed"
    }
  ]
}
```

Event types are `start`, `end`, `test` and `submit`. Every event carries the
absolute timestamp and `elapsed` in `HH:MM:SS`, measured from the timer session
start and excluding paused periods. Events recorded during a `p_<set>` timer
run also carry `practice` with the set name. `end` events also carry
`duration_ms`, the length of that timing segment. `submit` events carry
`verdict` when it is known. The record-level `summary` is the note of the last
`end` for that problem, or the note given to `q`. The session summary is
also stored in `~/.cf/timer.json`.

Notes:

- Several problems can be timed at once. The timer keeps one open set of `start` events; `test`/`submit` nodes are appended to the open problem that matches the current folder, and `end` closes the matching one.
- `start`/`end` accept the usual specifiers (`1136a`, a problem URL, a contest
  id, a gym/group URL).
- Updates from different processes are serialized with a lock file next to the
  state file.
- The shell displays the timer and runs typed commands. Leaving it with
  Ctrl-C or Ctrl-D keeps the timer state active; run `cf` again and type `q`
  to close the timer.
- No process stays alive in the background. Every command is a short-lived
  process that reads and updates `~/.cf/timer.json`; elapsed time is computed
  from timestamps when the state is read.

### cf db

```
cf db sql [-j] [--write] <SQL>
cf db time [-j] [<specifier>...]
cf db stats [-j] [--from <date>] [--to <date>] [--accepted] [<specifier>...]
cf db sync [--refresh] [<specifier>...]
cf db path
```

A local SQLite index of the timer data. The `count_time.json` files remain the
source of truth; the database is derived from them. Every timer change also
writes through to the database, and `cf db sync` rebuilds or completes it.

`cf db time` and `cf db stats` require the database to exist. If a record was
written before the database was added, run `cf db sync` once.

Commands:

| Command | Effect |
|---------|--------|
| `sql <SQL>` | Run one SQL statement. The connection is read-only unless `--write` is given. |
| `time [<specifier>...]` | Print the time nodes and total time of a problem, or the per-problem totals, sum, and span of a contest. Without a specifier the current problem is used. |
| `stats` | Count the problems that have an `end` event in the date range, with a per-day breakdown and the total time. `--accepted` keeps only problems with an accepted submit. |
| `sync` | Index every reachable `count_time.json` and fetch missing contest metadata. Reachable means the records referenced by the timer state, the `cf` folder tree around the current directory, and any given specifiers. `--refresh` fetches metadata again. |
| `path` | Print the database path. |

```plain
cf db sync
cf db time 1136a
cf db time 1136
cf db stats --from 2026-01-01 --to 2026-06-30
cf db stats --accepted --from 2026-01-01
cf db stats --status done --from 2026-01-01
cf db sql "SELECT type, COUNT(*) FROM event GROUP BY type"
cf db sql --write "UPDATE problem SET summary = 'reviewed' WHERE key = 'contest:1136:a'"
```

Flags:

- `-j`, `--json` prints JSON instead of a table.
- `--from` and `--to` use `YYYY-MM-DD` in the local time zone. Both ends are
  inclusive; a missing `--from` means the beginning of time, a missing `--to`
  means no upper bound.
- `--accepted` changes the `stats` filter: the problem must also have a
  `submit` event with verdict `OK`.
- `--status` keeps only problems in the given state: `pending`, `open`, `done`,
  `tests_passed`, `accepted`, or `practice_1` through `practice_9`.
- `--write` allows `INSERT`, `UPDATE`, `DELETE`, and DDL in `cf db sql`.
  Without it the connection is opened read-only.
- `--refresh` re-fetches contest metadata during `cf db sync`.

Database schema:

| Table | Columns |
|-------|---------|
| `contest` | key, type (contest/gym/group/acmsguru), contest_id, group_id, name, div, start_at, end_at, link, updated_at |
| `problem` | key, contest_key, problem_id, display, name, link, dir, summary, status, practice |
| `event` | problem_key, type (start/end/test/submit), at_ms, elapsed_ms, duration_ms, verdict, note, practice |

Keys are canonical: `contest:1136:a`, `gym:100001:b`,
`group:Cw4JRyRGXR:269760:a`, and `acmsguru:99999:100`. Two views are provided:
`problem_time` (total_ms, event_count, first_start_ms, last_end_ms) and
`contest_time` (total_ms, problem_count).

Total time is the sum of `duration_ms` over `end` events. `duration_ms` is the
time between the matching `start` and `end`, excluding paused periods. For a
contest, `Sum` adds the problem times; `Span` is the wall-clock time from the
first start to the last end. With parallel problems the sum can be larger than
the span.

Every problem has one derived status label:

- `accepted`: at least one `submit` with verdict `OK`, and no counted
  practice submits.
- `practice_1` through `practice_9`: accepted submits made during a practice
  timing run (`cf start p_<set> ...`), excluding the first accepted submit.
  The number is the practice-accepted count, capped at 9.
- `tests_passed`: at least one `test` event exists. `cf test` only writes that
  event when every sample passes.
- `open`: the last `start` has no matching `end`.
- `done`: there is an `end` and no higher state applies.
- `pending`: no `start`, `end`, or `test` event.

The precedence is `practice_N` > `accepted` > `tests_passed` > `open` >
`done` > `pending`.

`cf db sync` fetches contest names, divisions, schedules, and problem names
from the public Codeforces API (`contest.standings`). The API does not expose
group contests or acmsguru, so those rows keep empty metadata. Metadata calls
are rate-limited to about one request per 600 ms.

Files:

- `~/.cf/timer.db` — SQLite database. Override it with `CF_TIMER_DB`.
- `~/.cf/timer.db-wal`, `~/.cf/timer.db-shm` — SQLite WAL files. They are
  created temporarily while the database is in use.

### cf practice commands

```
cf lpractice [options] <count> [<name>]
cf lrepractice [options] <count> [<name>]
cf lnrepractice [options] <count> [<name>]
cf opractice [options] <count> [<name>]
```

Create a randomized practice set. Picked problems are materialized as folders
containing samples, `<problem-id>_statement.md`, an optional code file from the
default template, and a shared `practice.json` manifest.

| Command | Source | Selection |
|---------|--------|-----------|
| `lpractice` | local timer database | any problem |
| `lrepractice` | local timer database | `status = accepted` or `practice_N` |
| `lnrepractice` | local timer database | `status = pending`, meaning never timed or tested |
| `opractice` | Codeforces problemset API | rating and tags filters |

Local commands read `~/.cf/timer.db`, so run `cf db sync` first. They do not
accept difficulty or tag filters because the timer database does not store
rating/tag data.

`opractice` fetches `/api/problemset.problems` and filters by:

- `--difficulty <range>`: a single rating (`1200`) or an inclusive range
  (`800-1200`, `800..1200`). Without it, every rating is allowed.
- `--tags <tags>`: comma- or space-separated tags. A problem matches when it
  has at least one of the requested tags.

The selection is shuffled and truncated to `<count>`. If fewer problems match,
all of them are used and a warning is printed.

Output layout:

```
cf/
├── contest/
└── practice/
    └── 20261105-153000-practice/   # default name
        ├── practice.json
        ├── 1136a/
        │   ├── 1136a_in1.txt
        │   ├── 1136a_ans1.txt
        │   ├── 1136a_statement.md
        │   └── 1136a.cpp
        └── 1136c/
```

- The parent is always `<root>/practice`, a sibling of `contest/`, `gym/`, and
  `group/`.
- The default subfolder name is `<YYYYMMDD-HHMMSS>-practice`. Pass `<name>` to
  choose another one. Unsafe characters are replaced with `_`.
- Each problem folder is named after `<contest-id><problem-index>`, for example
  `1136a`.
- Samples require a valid Codeforces session. Statement failures are reported
  but do not abort the set.
- A code file is generated only when a default template exists. An empty
  `<problem-id>_analysis.md` is created next to it if missing.
- To record a practice run, start the timer from the set with
  `cf start p_<set> <problem>`. Only accepted submits made during that timer
  segment advance the problem's `practice` count and status.

```plain
cf lpractice 5
cf lrepractice 3 review
cf lnrepractice 10
cf opractice 5 --difficulty 1200-1600 --tags dp,greedy
cf opractice 3 --tags implementation --difficulty 800
```

### cf pull [ac]

```
cf pull [ac] [<specifier>...]
```

Downloads the source code of your submissions into the current directory.
Without a specifier it uses the current contest/problem; `ac` keeps only
`Accepted` or `Pretests passed` submissions.

```plain
cf pull 100           # all your submissions of contest 100
cf pull 100 a         # submissions of problem 100a
cf pull ac 100 a      # only accepted ones
cf pull               # current problem
```

With a problem specifier the file is written as
`./<contest-id><problem-id>.<ext>` (for example `./100a.cpp`). With a contest
specifier every problem gets its own folder:
`./a/100a.cpp`, `./b/100b.cpp`, and so on. When a file already exists, a
numeric suffix is added (`100a.cpp`, `100a_1.cpp`, `100a_2.cpp`, ...), so
repeated runs do not overwrite anything.

This command is similar to `cf sync`, but it copies every matching submission
instead of the newest one, and it does not fetch samples or statements.

### cf clone

```
cf clone [ac] [<handle>]
```

Bulk-downloads all submissions of a Codeforces user. `handle` defaults to the
logged-in account; `ac` keeps only submissions whose API verdict is `OK`.

```plain
cf clone              # all submissions of the logged-in user
cf clone ac           # only accepted submissions
cf clone xalanq       # all submissions of another user
cf clone ac xalanq    # only accepted submissions of another user
```

The submission list comes from the public Codeforces API
(`/api/user.status`). Files are written under the current directory:

```
<handle>/
└── contest/                 # gym/ or acmsguru/ when applicable
    └── 1136/
        └── a/
            ├── 52531875.cpp
            └── 52531777_wrong_answer_3.cpp
```

- Accepted submissions use the submission id as the filename.
- Other submissions get `_<verdict>_<passed-tests>` appended.
- Existing files are skipped.
- Downloads run with 16 workers. `Too many requests` triggers a retry after
  500 seconds.
- Fetching source code still requires a valid Cloudflare session. Large
  histories can take a long time.

### cf parse

```
cf parse [<specifier>...]
```

Fetches samples only. With a contest specifier it creates one folder per
problem and downloads every sample; with a problem specifier it downloads that
problem only; without a specifier it uses the current problem.

```plain
cf parse 100
cf parse gym 100001a
cf parse
```

If `gen_after_parse` is enabled in `cf config`, a code file is also generated
from the default template.

### cf statement

```
cf statement [<specifier>...] [-d <dir>] [-f <file>]
```

Converts problem statements to markdown. For a contest it writes
`<problem-id>_statement.md` (for example `1136a_statement.md`) into every
problem folder; `-d` selects a single output directory and `-f` selects the
file name. Images in the statement are downloaded into an `assets/` folder next
to the markdown file and referenced with relative paths, so the statement reads
offline.

```plain
cf statement 1136
cf statement 1136a
cf statement 1136 -d ./statements -f problem.md
```

### cf material

```
cf material [<specifier>...] [-d <dir>] [-f <file>]
```

Downloads the Contest materials (announcement, tutorial, and other linked blog
entries) as markdown files named `<contest-id>_<entry>.md`, for example
`1136_announcement.md` and `1136_tutorial.md`. Images are saved into `assets/`
next to each markdown file, like `cf statement`. An explicit `-f` prefix
replaces the contest id in the file name.

```plain
cf material 1136
```

### cf getTag

```
cf getTag [<specifier>...]
```

Fetches the problem tags and the difficulty rating from the "Problem tags"
block of the problem page and writes them to `tag.md` in the corresponding
problem folder:

```markdown
# Tags

- brute force
- implementation

**Difficulty:** 800
```

The difficulty is the `*800` marker shown in the same block; the leading `*`
is dropped. A contest specifier (`cf getTag 1136`) fetches the tags of every
problem of the contest. Tags may be hidden while a contest is running; in that
case a warning is printed and no file is written. An existing `tag.md` is
overwritten.

```plain
cf getTag 1136a
cf getTag 1136
cf getTag              # the problem of the current directory
```

### cf gen

```
cf gen [<alias>]
```

Generates a source file from a configured template in the current directory.
The file is named after the problem: inside a contest problem folder it becomes
`<contest-id><problem-index>.<ext>` (for example `1136a.cpp`), and inside a
practice problem folder it keeps that folder's name. An empty
`<problem-id>_analysis.md` is also created; an existing file is kept unchanged.
If no alias is given, the default template is used.

```plain
cf gen
cf gen cpp
```

When the directory is not a problem folder, the code is named after the
directory and the analysis file keeps the plain `analysis.md` name.

Placeholders such as `$%U%$` (handle), `$%Y%$` / `$%M%$` / `$%D%$`, and
`$%h%$` / `$%m%$` / `$%s%$` are replaced when the file is generated.

### cf test

```
cf test [-f <file>] [-d <dir>] [<specifier>...]
```

Runs the template's `before_script`, `script`, and `after_script` and compares
the program output with the sample answers.

- `-f` selects the source file.
- `-d` selects the directory containing the sample files. Both
  `<problem-id>_inK.txt` / `<problem-id>_ansK.txt` and the plain
  `inK.txt` / `ansK.txt` names are recognized.
- Without a specifier, the current directory is used.

```plain
cf test
cf test -f a.cpp -d ./1a
```

Add extra tests by creating `<problem-id>_inK.txt` and `<problem-id>_ansK.txt`
with any string `K` containing `0`–`9`. Plain `inK.txt` and `ansK.txt` also
work.

### cf submit

```
cf submit [-f <file>] [-l <id>] [<specifier>...]
```

Submits code. `-f` selects the file; without it, `cf` looks for a file whose
extension matches a configured template. The contest and problem are detected
from the current directory or from the specifier.

The language id comes from the template. Some contests (Kotlin Heroes, for
example) only accept a few languages; `cf` compares the template language with
the submit page's language list:

- If the language is offered, the submission proceeds.
- On a terminal, an unavailable language prints the offered ids and asks you
  to choose one.
- In a background job (no terminal), the command fails with the list of
  available ids. Pick one with `-l <id>`, for example `cf submit -l 88 -f a.kt`.

```plain
cf submit
cf submit -f a.cpp 1136a
cf submit -l 88 -f a.kt 1958e   # Kotlin-only contest
```

### cf watch

```
cf watch [all] [<specifier>...]
```

Polls the current contest's submissions and updates the verdict display.
Without `all`, only the first 10 submissions are shown.

```plain
cf watch
cf watch all
```

### cf detail

```
cf detail [<specifier>...]
```

Prints the summary and per-test results of a submission, including the input,
output, and expected answer of failed tests. Per-test data is only available
for your own submissions.

```plain
cf detail https://codeforces.com/contest/1136/submission/52531875
cf detail 52531875
cf detail
```

Without a specifier, the last submission recorded by `cf` is used.

### cf list

```
cf list [<specifier>...]
```

Lists the problems of a contest with their limits and accepted counts.

```plain
cf list
cf list 1119
```

### cf ncontests

```
cf ncontests
```

Lists the 20 most recently finished Codeforces contests. Each row contains the
contest link, division, and name.

```plain
cf ncontests
```

The list comes from the public `/api/contest.list` endpoint, keeps only
finished regular contests (gym contests are excluded), and sorts them by start
time, newest first. The division is parsed from the contest name, for example
`Div. 1`, `Div. 2`, or `Div. 1 + Div. 2`; contests without a division show `-`.

### cf futureContests

```
cf futureContests
```

Lists the contests that have not started yet. Each row contains the contest
link, local start time, division, and name.

```plain
cf futureContests
```

Like `cf ncontests`, it reads `/api/contest.list`, keeps only contests in the
`BEFORE` phase (gym contests are excluded), and sorts them by start time,
soonest first. Times are shown in the local timezone.

### cf open / stand / sid

```plain
cf open [<specifier>...]     # open a problem or contest page
cf stand [<specifier>...]    # open the standings page
cf sid [<specifier>...]      # open a submission page
```

```plain
cf open 1136a
cf stand 1136
cf sid 52531875
```

`cf sid` without an argument opens the last submission.

### cf race

```
cf race [<specifier>...]
```

If the contest has not started, `cf` counts down. After the start, it opens the
contest and problems pages in the browser and downloads samples and Markdown
statements to each problem's directory, using the same filenames as `cf statement`.

```plain
cf race 1136
```

### cf upgrade

```
cf upgrade
```

Downloads the latest release binary from GitHub Releases and replaces the
current executable. The plain `cf_<tag>_<goos>_<goarch>[.exe]` assets are
preferred; the first file of a legacy `cf_<tag>_<goos>_<32|64>.zip` asset is
used when no plain binary exists. `386`, `amd64`, and `arm64` are supported.

### cf completion

```
cf completion [<shell>]
```

Prints a shell completion script for `bash`, `zsh`, or `fish`. Without
`<shell>`, the shell is detected from `$SHELL`.

```plain
# bash: add to ~/.bashrc
$ source <(cf completion bash)

# zsh: add to ~/.zshrc
$ eval "$(cf completion zsh)"

# fish
$ cf completion fish > ~/.config/fish/completions/cf.fish
```

After reloading the shell, typing `cf sta<Tab>` completes to `cf stand`. The
scripts also complete `ac` for `pull` and `clone`, `all` for `watch`, timer
commands (`start end pause q status s e p`), `db` commands (`sql time stats
sync path`), and (in bash) file or directory paths after `-f` and `-d`.

Shell autosuggestion plugins such as zsh-autosuggestions or the fish
autosuggestion feature reuse these completion definitions to show inline hints
while typing.

## Environment variables

| Variable | Effect |
|----------|--------|
| `CF_UA` | Overrides the browser User-Agent used for every request. Takes precedence over the value stored in `~/.cf/config`. |
| `CF_TIMER_STATE` | Overrides the path of the timer state file (default `~/.cf/timer.json`). |
| `CF_TIMER_DB` | Overrides the path of the timer database (default `~/.cf/timer.db`). |

Configuration and session files:

- `~/.cf/config` — handle, templates, host, proxy, folder names, User-Agent.
- `~/.cf/session` — cookies and login session.

## Troubleshooting

**`Cloudflare returned a challenge page instead of codeforces.`**

The `cf_clearance` cookie expired or does not match the User-Agent. Run
`cf config` → `1) login with browser cookies (Cloudflare)` and set
`9) set browser User-Agent` from `navigator.userAgent` on codeforces.com.

**`Not logged in`**

Run `cf config` and log in before using commands that need a session.

**`Cannot find any code template` / `You have to add at least one code
template`**

Add a template with `cf config` → `2) add a template`. `cf gen` and `cf sync`
need one when they have to generate code.

**`Language "..." has no known file extension`**

`cf sync` could not map the submission's language to a file extension. Add the
extension manually or use `cf pull` with a supported language.
