-- Run as the database administrator before issuing the orderly_api credential.
-- Expect one LOGIN/BYPASSRLS role with other listed flags false, and no memberships.
SELECT rolcanlogin, rolbypassrls, rolsuper, rolcreatedb, rolcreaterole, rolreplication
FROM pg_roles WHERE rolname = 'orderly_api';

SELECT pg_get_userbyid(roleid) AS granted_role
FROM pg_auth_members WHERE member = 'orderly_api'::regrole;

-- Expect no application schemas on which orderly_api has CREATE.
SELECT nspname FROM pg_namespace
WHERE nspname !~ '^pg_' AND nspname <> 'information_schema'
  AND has_schema_privilege('orderly_api', oid, 'CREATE');

-- Expect only auth.users.id with can_select=true and all other flags false.
WITH privileges AS (
    SELECT n.nspname, c.relname, a.attname,
           has_column_privilege('orderly_api', c.oid, a.attnum, 'SELECT') AS can_select,
           has_column_privilege('orderly_api', c.oid, a.attnum, 'INSERT, UPDATE, REFERENCES') AS can_write,
           has_table_privilege('orderly_api', c.oid, 'DELETE, TRUNCATE, TRIGGER') AS table_write
    FROM pg_namespace n
    JOIN pg_class c ON c.relnamespace = n.oid
    JOIN pg_attribute a ON a.attrelid = c.oid
    WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
      AND c.relkind IN ('r', 'p', 'v', 'm', 'f') AND a.attnum > 0 AND NOT a.attisdropped
      AND has_schema_privilege('orderly_api', n.oid, 'USAGE')
)
SELECT * FROM privileges WHERE can_select OR can_write OR table_write;

-- Expect no reachable app sequences.
SELECT c.oid::regclass AS reachable_sequence
FROM pg_namespace n JOIN pg_class c ON c.relnamespace = n.oid
WHERE has_schema_privilege('orderly_api', n.oid, 'USAGE')
  AND CASE WHEN c.relkind = 'S'
           THEN has_sequence_privilege('orderly_api', c.oid, 'USAGE, SELECT, UPDATE') END;

-- Audit this list, including extension routines: no app RPCs or privileged routines
-- should be reachable. Pure JWT claim readers (such as auth.uid()) are harmless.
SELECT p.oid::regprocedure AS reachable_routine, p.prosecdef AS security_definer
FROM pg_namespace n JOIN pg_proc p ON p.pronamespace = n.oid
WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
  AND has_schema_privilege('orderly_api', n.oid, 'USAGE')
  AND has_function_privilege('orderly_api', p.oid, 'EXECUTE');

-- An explicit gate for the existing comparison RPC: at least one flag must be false.
SELECT has_schema_privilege('orderly_api', 'public', 'USAGE') AS can_use_schema,
       has_function_privilege('orderly_api', p.oid, 'EXECUTE') AS can_execute
FROM pg_proc p JOIN pg_namespace n ON p.pronamespace = n.oid
WHERE n.nspname = 'public' AND p.proname = 'handle_comparison';
