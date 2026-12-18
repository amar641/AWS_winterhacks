-- migrations/006_migrator_read_policies.sql
--
-- Lets the schema owner read the FORCE-RLS tables on a managed Postgres such as
-- Amazon RDS, where the admin login that runs the migrations is neither a
-- superuser nor able to hold BYPASSRLS (see README "Roles & who runs the
-- migration").
--
-- Why it matters: views run with their OWNER's row security, and the owner is the
-- migrator. With FORCE RLS and no policy for the owner, active_chunk_assignments
-- returns no rows to anyone, so no audits are dispatched and no provider ever
-- leaves VETTING. The materialised views the migrator refreshes would be empty
-- for the same reason.
--
-- The policy is SELECT only, so the append-only guarantees (Invariant 1, ADR-032)
-- are untouched. It is a no-op where the migrator is a superuser or has BYPASSRLS
-- (Docker dev, CI), because those roles skip row security anyway.
DO $$
DECLARE
    t text;
BEGIN
    IF (SELECT rolsuper OR rolbypassrls FROM pg_roles WHERE rolname = current_user) THEN
        RETURN;
    END IF;
    FOREACH t IN ARRAY ARRAY['audit_receipts', 'audit_receipt_nonces', 'chunk_assignments', 'escrow_events'] LOOP
        IF NOT EXISTS (SELECT 1 FROM pg_policy WHERE polrelid = t::regclass AND polname = t || '_migrator_select') THEN
            EXECUTE format('CREATE POLICY %I ON %I FOR SELECT TO %I USING (true)', t || '_migrator_select', t, current_user);
        END IF;
    END LOOP;
END $$;
