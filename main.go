// Thinger: snapshot Things 3 completed tasks into your own append-only SQLite DB.
//
// Why: Things' "Log Completed" removes tasks from every list, and deleting a
// logged task deletes it from Things' local DB too. This program grabs the
// day's completions out of Things' database and inserts them into
// ~/Library/Application Support/Thinger/thinger.db with INSERT OR IGNORE,
// keyed on the Things UUID — so once a completion is recorded here, no
// logging or deleting in Things can take it away, and re-runs never duplicate.
//
// Usage:
//
//	thinger                       snapshot today's completions
//	thinger --date 2026-10-18     snapshot a specific day (backfill)
//	thinger --dry-run             show what would be inserted, write nothing
package main

import (
	"database/sql"
	_ "embed"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"modernc.org/libc"
	_ "modernc.org/sqlite" // pure-Go SQLite, no cgo needed
)

//go:embed schema.sql
var schema string

// Things 3 (Mac App Store) keeps its database under the group container.
// Newer versions (3.13.1+) use the .thingsdatabase package format; older
// installs used a bare Things.sqlite3 file. Try both.
var thingsDBGlobs = []string{
	"Library/Group Containers/JLMPQHK86H.com.culturedcode.ThingsMac/ThingsData-XQHUL/Things Database.thingsdatabase/main.sqlite",
}

// Things TMTask columns (community-documented):
//
//	status: 0 = incomplete, 2 = canceled, 3 = completed
//	type:   0 = to-do, 1 = project, 2 = heading
//	stopDate: unix-epoch seconds when the status changed (completed/canceled)
const completedQuery = `
	SELECT uuid, title, type, stopDate
	FROM TMTask
	WHERE status = 3
	  AND type IN (0, 1)
	  AND date(stopDate, 'unixepoch', 'localtime') = ?
`

func main() {
	dateFlag := flag.String("date", "", "day to snapshot, YYYY-MM-DD (default: today)")
	dryRun := flag.Bool("dry-run", false, "print what would be inserted, don't write")
	flag.Parse()

	day := *dateFlag
	if day == "" {
		day = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", day); err != nil {
		fatalf("bad --date %q: want YYYY-MM-DD", day)
	}

	thingsDB, err := findThingsDB()
	if err != nil {
		fatalf("can't find the Things database: %v", err)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		fatalf("can't find home dir: %v", err)
	}
	appDir := filepath.Join(home, "Library", "Application Support", "Thinger")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		fatalf("can't create %s: %v", appDir, err)
	}
	thingerDB := filepath.Join(appDir, "thinger.db")

	// Open the Things DB read-only: we never write to it.
	rdb, err := sql.Open("sqlite", "file:"+thingsDB+"?mode=ro")
	if err != nil {
		fatalf("can't open Things DB: %v", err)
	}
	defer rdb.Close()

	tdb, err := sql.Open("sqlite", "file:"+thingerDB)
	if err != nil {
		fatalf("can't open Thinger DB: %v", err)
	}
	defer tdb.Close()
	if _, err := tdb.Exec(schema); err != nil {
		fatalf("can't create schema: %v", err)
	}

	rows, err := rdb.Query(completedQuery, day)
	if err != nil {
		fatalf("Things query failed: %v", err)
	}
	defer rows.Close()

	type completion struct {
		uuid        string
		title       string
		kind        string
		completedAt float64
	}
	var found []completion
	for rows.Next() {
		var c completion
		var taskType int
		if err := rows.Scan(&c.uuid, &c.title, &taskType, &c.completedAt); err != nil {
			fatalf("row scan failed: %v", err)
		}
		if taskType == 1 {
			c.kind = "project"
		} else {
			c.kind = "todo"
		}
		found = append(found, c)
	}
	if err := rows.Err(); err != nil {
		fatalf("row iteration failed: %v", err)
	}

	inserted, skipped := 0, 0
	for _, c := range found {
		t := libc.Int64FromFloat64(c.completedAt)
		when := time.Unix(t, 0).Format("2006-01-02 15:04")
		if *dryRun {
			fmt.Printf("would insert: %-8s %s  %s\n", c.kind, when, c.title)
			continue
		}
		res, err := tdb.Exec(
			`INSERT OR IGNORE INTO completions
			 (things_uuid, title, kind, completed_at, snapshot_day)
			 VALUES (?, ?, ?, ?, ?)`,
			c.uuid, c.title, c.kind, c.completedAt, day,
		)
		if err != nil {
			fatalf("insert failed: %v", err)
		}
		n, _ := res.RowsAffected()
		if n == 1 {
			inserted++
		} else {
			skipped++
		}
	}

	if *dryRun {
		fmt.Printf("%d completed task(s) on %s (nothing written)\n", len(found), day)
		return
	}
	fmt.Printf("%s: %d inserted, %d already recorded (%d total)\n",
		day, inserted, skipped, len(found))
}

// findThingsDB locates Things 3's SQLite database. The ThingsData-* folder
// name contains a per-install id, hence the glob; we try the current
// .thingsdatabase layout first, then the older bare-file layout.
func findThingsDB() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	for _, g := range thingsDBGlobs {
		matches, err := filepath.Glob(filepath.Join(home, g))
		if err == nil && len(matches) > 0 {
			return matches[0], nil
		}
	}
	return "", fmt.Errorf("no Things database found (if you bought Things direct from Cultured Code rather than the App Store, the container path differs — search with: find ~/Library -iname '*things*' -name '*.sqlite*' 2>/dev/null)")
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "thinger: "+format+"\n", args...)
	os.Exit(1)
}
