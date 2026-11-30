ALTER TABLE backtest_tasks
  DROP CONSTRAINT backtest_tasks_status_check,
  ADD CONSTRAINT backtest_tasks_status_check
    CHECK (status IN ('draft', 'pending', 'running', 'stopping', 'paused', 'succeeded', 'failed', 'cancelled'));

CREATE OR REPLACE FUNCTION enforce_backtest_task_status_transition()
RETURNS trigger AS $$
BEGIN
  IF NEW.status = OLD.status THEN
    RETURN NEW;
  END IF;

  IF NOT (
    (OLD.status = 'draft' AND NEW.status = 'pending')
    OR (OLD.status = 'pending' AND NEW.status = 'running')
    OR (OLD.status = 'running' AND NEW.status IN ('pending', 'succeeded', 'failed'))
  ) THEN
    RAISE EXCEPTION 'backtest_tasks_status_transition_check: % -> %', OLD.status, NEW.status
      USING ERRCODE = '23514';
  END IF;

  RETURN NEW;
END;
$$ LANGUAGE plpgsql;
