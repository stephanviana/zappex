package db

type migration struct {
	version int
	sql     string
}

var migrations = []migration{
	{
		version: 1,
		sql: `CREATE TABLE application_metadata (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		) STRICT;
		INSERT INTO application_metadata (key, value) VALUES ('foundation', '1');`,
	},
	{
		version: 2,
		sql: `CREATE TABLE clients (
			id TEXT PRIMARY KEY, extension_id TEXT NOT NULL, public_key TEXT NOT NULL,
			fingerprint TEXT NOT NULL, authorized_at INTEGER, revoked_at INTEGER,
			UNIQUE(extension_id, fingerprint)
		) STRICT;
		CREATE TABLE pairing_requests (
			id TEXT PRIMARY KEY, client_id TEXT NOT NULL REFERENCES clients(id),
			code TEXT NOT NULL, expires_at INTEGER NOT NULL,
			state TEXT NOT NULL CHECK(state IN ('pending','approved','cancelled'))
		) STRICT;
		CREATE TABLE challenges (
			id TEXT PRIMARY KEY, client_id TEXT NOT NULL REFERENCES clients(id),
			payload TEXT NOT NULL, expires_at INTEGER NOT NULL
		) STRICT;
		CREATE TABLE simulations (
			id TEXT PRIMARY KEY, client_id TEXT NOT NULL REFERENCES clients(id),
			connection_id TEXT NOT NULL, request_id TEXT NOT NULL,
			duration_ms INTEGER NOT NULL, state TEXT NOT NULL
			CHECK(state IN ('sent','running','completed','interrupted')),
			created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL,
			UNIQUE(client_id, request_id)
		) STRICT;
		CREATE TABLE simulation_events (
			id INTEGER PRIMARY KEY, simulation_id TEXT NOT NULL REFERENCES simulations(id),
			state TEXT NOT NULL, at INTEGER NOT NULL, reason TEXT NOT NULL
		) STRICT;
		CREATE INDEX pairing_expiry ON pairing_requests(expires_at);
		CREATE INDEX challenge_expiry ON challenges(expires_at);`,
	},
	{
		version: 3,
		sql: `CREATE TABLE queue_controls (
			client_id TEXT PRIMARY KEY REFERENCES clients(id), running INTEGER NOT NULL DEFAULT 0 CHECK(running IN (0,1))
		) STRICT;
		CREATE TABLE queue_requests (
			client_id TEXT NOT NULL REFERENCES clients(id), request_id TEXT NOT NULL, body_hash TEXT NOT NULL,
			task_ids TEXT NOT NULL, PRIMARY KEY(client_id, request_id)
		) STRICT;
		CREATE TABLE queue_tasks (
			sequence INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT NOT NULL UNIQUE,
			client_id TEXT NOT NULL REFERENCES clients(id), task_key TEXT NOT NULL, input TEXT NOT NULL, input_hash TEXT NOT NULL,
			state TEXT NOT NULL CHECK(state IN ('queued','dispatching','submitted','generating','download_pending','completed','failed','uncertain','cancelled')),
			attempt_count INTEGER NOT NULL DEFAULT 0, max_attempts INTEGER NOT NULL,
			revision INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL,
			next_attempt_at INTEGER NOT NULL, active_attempt_id TEXT, connection_id TEXT, deadline_at INTEGER,
			generation_id TEXT, result TEXT, last_error TEXT, safe_to_retry INTEGER NOT NULL DEFAULT 0,
			UNIQUE(client_id, task_key)
		) STRICT;
		CREATE UNIQUE INDEX queue_single_active ON queue_tasks((1)) WHERE state IN ('dispatching','submitted','generating','download_pending');
		CREATE INDEX queue_pending ON queue_tasks(state, next_attempt_at, sequence);
		CREATE TABLE queue_attempts (
			id TEXT PRIMARY KEY, task_id TEXT NOT NULL REFERENCES queue_tasks(id), number INTEGER NOT NULL,
			connection_id TEXT NOT NULL, started_at INTEGER NOT NULL, finished_at INTEGER,
			state TEXT NOT NULL, generation_id TEXT, error TEXT, UNIQUE(task_id, number)
		) STRICT;
		CREATE TABLE queue_events (
			sequence INTEGER PRIMARY KEY AUTOINCREMENT, task_id TEXT NOT NULL REFERENCES queue_tasks(id),
			state TEXT NOT NULL, at INTEGER NOT NULL, attempt_id TEXT, reason TEXT NOT NULL, error TEXT
		) STRICT;
		CREATE TABLE queue_actions (
			client_id TEXT NOT NULL REFERENCES clients(id), request_id TEXT NOT NULL, body_hash TEXT NOT NULL,
			task_id TEXT NOT NULL REFERENCES queue_tasks(id), PRIMARY KEY(client_id, request_id)
		) STRICT;`,
	},
	{
		version: 4,
		sql: `CREATE TABLE queue_checkpoints (
			sequence INTEGER PRIMARY KEY AUTOINCREMENT,
			task_id TEXT NOT NULL REFERENCES queue_tasks(id),
			attempt_id TEXT NOT NULL REFERENCES queue_attempts(id),
			stage TEXT NOT NULL, at INTEGER NOT NULL, payload TEXT NOT NULL,
			UNIQUE(attempt_id, stage)
		) STRICT;`,
	},
	{
		version: 5,
		sql: `CREATE TABLE flow_batches (
			id TEXT PRIMARY KEY, client_id TEXT NOT NULL REFERENCES clients(id),
			name TEXT NOT NULL, mode TEXT NOT NULL,
			status TEXT NOT NULL CHECK(status IN ('draft','creating','ready','uncertain')),
			project_id TEXT, project_title TEXT, creation_attempt_id TEXT,
			revision INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL
		) STRICT;
		CREATE INDEX batches_client ON flow_batches(client_id);
		ALTER TABLE queue_tasks ADD COLUMN batch_id TEXT REFERENCES flow_batches(id);`,
	},
	{
		version: 6,
		sql: `CREATE TABLE dispatch_commands (
			id TEXT PRIMARY KEY, client_id TEXT NOT NULL REFERENCES clients(id),
			body TEXT NOT NULL, body_hash TEXT NOT NULL,
			state TEXT NOT NULL CHECK(state IN ('pending','queued','blocked')),
			message TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL
		) STRICT;
		CREATE INDEX dispatch_client ON dispatch_commands(client_id, created_at);
		CREATE INDEX dispatch_manifest ON dispatch_commands(client_id, json_extract(body, '$.manifest.id'));`,
	},
	{
		version: 7,
		sql: `CREATE TABLE materials (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, mime TEXT NOT NULL,
			size INTEGER NOT NULL, sha256 TEXT NOT NULL UNIQUE, created_at INTEGER NOT NULL,
			state TEXT NOT NULL CHECK(state IN ('available','deleting','deleted'))
		) STRICT;
		CREATE TABLE production_orders (
			number INTEGER PRIMARY KEY AUTOINCREMENT, id TEXT NOT NULL UNIQUE,
			body TEXT NOT NULL, body_hash TEXT NOT NULL,
			state TEXT NOT NULL CHECK(state IN ('awaiting-preparation','preparing','prepared','dispatched','cancelled')),
			created_at INTEGER NOT NULL, lease_id TEXT, lease_worker TEXT, lease_expires_at INTEGER,
			preparation TEXT, preparation_hash TEXT
		) STRICT;
		CREATE TABLE order_materials (
			order_id TEXT NOT NULL REFERENCES production_orders(id),
			material_id TEXT NOT NULL REFERENCES materials(id), PRIMARY KEY(order_id, material_id)
		) STRICT;
		CREATE TABLE order_dispatches (
			order_id TEXT NOT NULL REFERENCES production_orders(id),
			dispatch_id TEXT NOT NULL UNIQUE REFERENCES dispatch_commands(id),
			batch_id TEXT NOT NULL UNIQUE, PRIMARY KEY(order_id, dispatch_id)
		) STRICT;
		CREATE TABLE order_preparations (
			order_id TEXT NOT NULL REFERENCES production_orders(id), hash TEXT NOT NULL,
			body TEXT NOT NULL, created_at INTEGER NOT NULL, PRIMARY KEY(order_id, hash)
		) STRICT;`,
	},
	{
		version: 8,
		sql: `CREATE TABLE order_library_bindings (
			order_id TEXT NOT NULL REFERENCES production_orders(id),
			lease_id TEXT NOT NULL, revision TEXT NOT NULL,
			PRIMARY KEY(order_id, lease_id)
		) STRICT;`,
	},
	{
		version: 9,
		sql: `ALTER TABLE dispatch_commands ADD COLUMN failure TEXT;
		CREATE TABLE dispatch_recoveries (
			sequence INTEGER PRIMARY KEY, dispatch_id TEXT NOT NULL REFERENCES dispatch_commands(id),
			review_hash TEXT NOT NULL, previous_body TEXT NOT NULL, previous_message TEXT NOT NULL,
			previous_failure TEXT, authorized_at INTEGER NOT NULL, UNIQUE(dispatch_id, review_hash)
		) STRICT;`,
	},
	{
		version: 10,
		sql: `CREATE TABLE dispatch_closures (
			dispatch_id TEXT PRIMARY KEY REFERENCES dispatch_commands(id),
			review_hash TEXT NOT NULL, preparation_hash TEXT NOT NULL,
			note TEXT NOT NULL, closed_at INTEGER NOT NULL
		) STRICT;`,
	},
	{
		version: 11,
		sql: `ALTER TABLE production_orders ADD COLUMN public_number INTEGER NOT NULL DEFAULT 0;
		ALTER TABLE production_orders ADD COLUMN number_cycle INTEGER NOT NULL DEFAULT 0;
		ALTER TABLE production_orders ADD COLUMN archived_at INTEGER;
		UPDATE production_orders SET public_number=number;
		CREATE UNIQUE INDEX order_public_number ON production_orders(number_cycle, public_number);
		INSERT INTO application_metadata(key, value) VALUES ('orders_cycle', '0');
		CREATE TABLE queue_visibility (
			task_id TEXT PRIMARY KEY REFERENCES queue_tasks(id), revision INTEGER NOT NULL, cleared_at INTEGER NOT NULL
		) STRICT;`,
	},
	{
		version: 12,
		sql: `CREATE TABLE queue_flow_retry_authorizations (
			task_id TEXT NOT NULL REFERENCES queue_tasks(id), attempt_number INTEGER NOT NULL CHECK(attempt_number>1),
			input_hash TEXT NOT NULL, request_id TEXT NOT NULL, approved_at INTEGER NOT NULL,
			origin TEXT NOT NULL CHECK(origin IN ('orders','extension')),
			PRIMARY KEY(task_id, attempt_number)
		) STRICT;`,
	},
	{
		version: 13,
		sql: `CREATE TABLE order_auto_retry_authorizations (
			id TEXT PRIMARY KEY, order_id TEXT NOT NULL REFERENCES production_orders(id),
			authorized_at INTEGER NOT NULL, expires_at INTEGER NOT NULL, revoked_at INTEGER
		) STRICT;
		CREATE INDEX order_auto_retry_active ON order_auto_retry_authorizations(order_id, expires_at) WHERE revoked_at IS NULL;
		ALTER TABLE queue_flow_retry_authorizations ADD COLUMN policy_id TEXT REFERENCES order_auto_retry_authorizations(id);`,
	},
	{
		version: 14,
		sql: `CREATE TABLE queue_flow_revisions (
			id TEXT PRIMARY KEY, task_id TEXT NOT NULL REFERENCES queue_tasks(id),
			base_attempt_id TEXT NOT NULL REFERENCES queue_attempts(id), task_revision INTEGER NOT NULL,
			input_hash TEXT NOT NULL, content TEXT NOT NULL, content_hash TEXT NOT NULL,
			source_image TEXT NOT NULL, created_at INTEGER NOT NULL
		) STRICT;
		CREATE INDEX flow_revisions_task ON queue_flow_revisions(task_id, created_at);
		ALTER TABLE queue_flow_retry_authorizations ADD COLUMN revision_id TEXT REFERENCES queue_flow_revisions(id);`,
	},
	{
		version: 15,
		sql: `ALTER TABLE queue_controls ADD COLUMN operator_paused INTEGER NOT NULL DEFAULT 0 CHECK(operator_paused IN (0,1));
		UPDATE queue_controls SET operator_paused=1 WHERE running=0;`,
	},
	{
		version: 16,
		sql: `CREATE TABLE queue_download_recoveries (
			id TEXT PRIMARY KEY, client_id TEXT NOT NULL REFERENCES clients(id),
			task_id TEXT NOT NULL REFERENCES queue_tasks(id), attempt_id TEXT NOT NULL REFERENCES queue_attempts(id),
			task_revision INTEGER NOT NULL, command TEXT NOT NULL, body_hash TEXT NOT NULL,
			state TEXT NOT NULL CHECK(state IN ('authorized','claimed','completed','failed')),
			authorized_at INTEGER NOT NULL, claimed_at INTEGER, finished_at INTEGER,
			video_media_id TEXT, download_id TEXT, result TEXT, error_code TEXT
		) STRICT;
		CREATE UNIQUE INDEX download_recovery_active ON queue_download_recoveries(task_id)
			WHERE state IN ('authorized','claimed');`,
	},
	{
		version: 17,
		sql: `CREATE TABLE queue_task_substitutions (
			original_task_id TEXT PRIMARY KEY REFERENCES queue_tasks(id),
			replacement_task_id TEXT NOT NULL UNIQUE REFERENCES queue_tasks(id),
			request_id TEXT NOT NULL, authorized_at INTEGER NOT NULL,
			original_input_hash TEXT NOT NULL, replacement_input_hash TEXT NOT NULL,
			evidence TEXT NOT NULL,
			CHECK(original_task_id<>replacement_task_id)
		) STRICT;`,
	},
	{
		version: 18,
		sql: `CREATE TABLE order_model_replacements (
			id TEXT PRIMARY KEY, order_id TEXT NOT NULL REFERENCES production_orders(id),
			client_id TEXT NOT NULL REFERENCES clients(id), preparation_hash TEXT NOT NULL,
			image_model TEXT NOT NULL, authorized_at INTEGER NOT NULL, result TEXT NOT NULL
		) STRICT;
		CREATE TABLE dispatch_model_revisions (
			dispatch_id TEXT PRIMARY KEY REFERENCES dispatch_commands(id),
			request_id TEXT NOT NULL REFERENCES order_model_replacements(id),
			previous_body_hash TEXT NOT NULL, body TEXT NOT NULL, body_hash TEXT NOT NULL
		) STRICT;`,
	},
	{version: 19, sql: `CREATE TABLE queue_input_versions(
 task_id TEXT NOT NULL REFERENCES queue_tasks(id), attempt_number INTEGER NOT NULL CHECK(attempt_number>0),
 input TEXT NOT NULL, input_hash TEXT NOT NULL, created_at INTEGER NOT NULL,
 PRIMARY KEY(task_id,attempt_number)
 ) STRICT;
 CREATE TRIGGER queue_input_versions_no_update BEFORE UPDATE ON queue_input_versions BEGIN SELECT RAISE(ABORT,'immutable attempt input'); END;
 CREATE TRIGGER queue_input_versions_no_delete BEFORE DELETE ON queue_input_versions BEGIN SELECT RAISE(ABORT,'immutable attempt input'); END;
 ALTER TABLE queue_attempts ADD COLUMN input TEXT;
 ALTER TABLE queue_attempts ADD COLUMN input_hash TEXT;
 CREATE TRIGGER queue_original_input_no_update BEFORE UPDATE OF input,input_hash ON queue_tasks
 WHEN NEW.input IS NOT OLD.input OR NEW.input_hash IS NOT OLD.input_hash
 BEGIN SELECT RAISE(ABORT,'immutable original input'); END;
 CREATE TRIGGER queue_attempt_input_no_update BEFORE UPDATE OF input,input_hash ON queue_attempts
 WHEN NEW.input IS NOT OLD.input OR NEW.input_hash IS NOT OLD.input_hash
 BEGIN SELECT RAISE(ABORT,'immutable sent input'); END;
 CREATE TABLE dispatch_model_versions(
 sequence INTEGER PRIMARY KEY, dispatch_id TEXT NOT NULL REFERENCES dispatch_commands(id),
 request_id TEXT NOT NULL REFERENCES order_model_replacements(id), previous_body_hash TEXT NOT NULL,
 body TEXT NOT NULL, body_hash TEXT NOT NULL, UNIQUE(dispatch_id,request_id)) STRICT;
 CREATE TRIGGER dispatch_model_versions_no_update BEFORE UPDATE ON dispatch_model_versions BEGIN SELECT RAISE(ABORT,'immutable dispatch version'); END;
 CREATE TRIGGER dispatch_model_versions_no_delete BEFORE DELETE ON dispatch_model_versions BEGIN SELECT RAISE(ABORT,'immutable dispatch version'); END;
 CREATE VIEW queue_task_positions AS WITH RECURSIVE positions(id,position) AS (
 SELECT q.id,q.sequence FROM queue_tasks q WHERE NOT EXISTS(SELECT 1 FROM queue_task_substitutions s WHERE s.replacement_task_id=q.id)
 UNION ALL SELECT s.replacement_task_id,p.position FROM positions p JOIN queue_task_substitutions s ON s.original_task_id=p.id)
 SELECT id,position FROM positions;
 CREATE VIEW dispatch_current_commands AS SELECT d.rowid AS rowid,d.id,d.client_id,
 COALESCE(v.body,d.body) AS body, COALESCE(v.body_hash,d.body_hash) AS body_hash,
 d.state,d.message,d.created_at,d.failure FROM dispatch_commands d
 LEFT JOIN dispatch_model_versions v ON v.sequence=(SELECT MAX(sequence) FROM dispatch_model_versions WHERE dispatch_id=d.id);
 CREATE VIEW queue_current_tasks AS SELECT
 q.sequence,q.id,q.client_id,q.task_key,
 COALESCE(v.input,q.input) AS input,COALESCE(v.input_hash,q.input_hash) AS input_hash,
 q.state,q.attempt_count,q.max_attempts,q.revision,q.created_at,q.updated_at,q.next_attempt_at,
 q.active_attempt_id,q.connection_id,q.deadline_at,q.generation_id,q.result,q.last_error,q.safe_to_retry,q.batch_id
 FROM queue_tasks q LEFT JOIN queue_input_versions v ON v.task_id=q.id
 AND v.attempt_number=(SELECT MAX(attempt_number) FROM queue_input_versions WHERE task_id=q.id);`},

	{version: 20, sql: `CREATE TABLE creative_snapshots (revision TEXT PRIMARY KEY, files TEXT NOT NULL) STRICT;
 CREATE TRIGGER creative_snapshots_no_update BEFORE UPDATE ON creative_snapshots BEGIN SELECT RAISE(ABORT,'immutable creative snapshot'); END;
 CREATE TRIGGER creative_snapshots_no_delete BEFORE DELETE ON creative_snapshots BEGIN SELECT RAISE(ABORT,'immutable creative snapshot'); END;`},
}
