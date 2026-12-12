ALTER TABLE agent_connections ADD COLUMN workflow_access INTEGER NOT NULL DEFAULT 0 CHECK (workflow_access IN (0, 1));
