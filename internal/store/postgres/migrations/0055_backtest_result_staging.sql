CREATE TABLE backtest_result_staging (
  task_id text NOT NULL REFERENCES backtest_tasks(id) ON DELETE CASCADE,
  attempt integer NOT NULL,
  page integer NOT NULL,
  intents jsonb NOT NULL,
  orders jsonb NOT NULL,
  PRIMARY KEY (task_id, attempt, page)
);
