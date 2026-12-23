# Thinger

Your own append-only record of completed Things 3 tasks.

**The problem:** Things' "Log Completed" menu item removes tasks from *every* list, and deleting a logged task deletes it from Things' local database entirely. If you want to slice your completion history any way you choose, you need your own copy.

**The shape:** a small daily job reads the day's completions out of Things' local SQLite database and inserts them into `~/Library/Application Support/Thinger/thinger.db`, deduped on Things' own UUID — so re-runs are harmless, and nothing you log or delete in Things afterward touches your copy.

## Build

Needs Go (1.24+). The SQLite driver is pure Go — no cgo, no gcc.

```bash
cd thinger
go mod tidy        # pulls modernc.org/sqlite
go build -o thinger .
```

## Run

```bash
./thinger                    # snapshot today's completions
./thinger --date 2026-10-18  # snapshot a specific day (backfill one day at a time)
./thinger --dry-run          # show what would be inserted, write nothing
```

Output looks like:

```
2026-10-19: 7 inserted, 3 already recorded (10 total)
```

## Daily via launchd

The included `com.rob.thinger.plist` runs it every night at 11:00 PM. Install it:

```bash
# 1. put the binary somewhere stable, e.g. /usr/local/bin/thinger
# 2. edit the plist's ProgramArguments to point at it
cp com.rob.thinger.plist ~/Library/LaunchAgents/
launchctl load ~/Library/LaunchAgents/com.rob.thinger.plist
```

Verify it's loaded: `launchctl list | grep thinger`.

## Poking at the data

```bash
sqlite3 ~/Library/Application\ Support/Thinger/thinger.db
```

```sql
-- completions per day
SELECT snapshot_day, COUNT(*) FROM completions GROUP BY 1 ORDER BY 1;

-- what did I finish today
SELECT title, kind, datetime(completed_at,'unixepoch','localtime')
FROM completions WHERE snapshot_day = date('now','localtime');
```

## Design notes

- **Things is only ever opened read-only** (`mode=ro`). Thinger cannot corrupt your task data, even if the query is wrong.
- **Dedup on `things_uuid`** (Things' own stable id), not on title+date — renaming a task later won't create a duplicate here.
- **Recorded fields are minimal on purpose:** uuid, title, kind (todo/project), the exact completion timestamp, and which run first saw it. Area/project names can come later via joins to Things' `TMArea`/`TMProject` tables on the task's `area`/`project` uuid columns.
- **Canceled tasks (status=2) are deliberately excluded** — this is a completions log, not an everything log. Easy to add a `canceled` table later if you want both.
- Backfilling: run `./thinger --date <day>` once per day for however far back you want. Completions from before you started running it are only in Things' Logbook for as long as you keep them there.
