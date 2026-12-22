-- No interaction history exists for legacy sessions. Login is their last verified activity.
ALTER TABLE operator_sessions ADD COLUMN last_active_at timestamptz;
WITH ranked AS (
    SELECT id, row_number() OVER (PARTITION BY operator_id ORDER BY created_at DESC, id DESC) AS position
    FROM operator_sessions WHERE expires_at > now()
)
UPDATE operator_sessions AS s
SET last_active_at = s.created_at,
    expires_at = CASE WHEN ranked.position > 3 THEN now()
                      ELSE least(s.expires_at, s.created_at + interval '8 hours') END
FROM ranked WHERE ranked.id = s.id;
UPDATE operator_sessions SET last_active_at = created_at WHERE last_active_at IS NULL;
ALTER TABLE operator_sessions ALTER COLUMN last_active_at SET DEFAULT now(),
                              ALTER COLUMN last_active_at SET NOT NULL;
CREATE INDEX idx_operator_sessions_activity ON operator_sessions(last_active_at);
