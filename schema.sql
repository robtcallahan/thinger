-- Thinger: append-only snapshot of Things 3 completed tasks.
-- One row per completed task, keyed by the Things UUID so re-runs are harmless.

CREATE TABLE IF NOT EXISTS completions (
  things_uuid  TEXT PRIMARY KEY,  -- TMTask.uuid; INSERT OR IGNORE dedups on this
  title        TEXT NOT NULL DEFAULT '',
  kind         TEXT NOT NULL,     -- 'todo' | 'project'
  completed_at INTEGER NOT NULL,  -- unix epoch seconds, from Things TMTask.stopDate
  snapshot_day TEXT NOT NULL       -- YYYY-MM-DD of the run that first recorded it
);

CREATE INDEX IF NOT EXISTS idx_completions_day ON completions (snapshot_day);
CREATE INDEX IF NOT EXISTS idx_completions_completed ON completions (completed_at);
