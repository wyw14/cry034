create table if not exists template_versions(id text primary key,project_id text not null,version_no integer not null,state text not null,version bigint not null default 1);
create table if not exists migration_plans(id text primary key,project_id text not null,template_id text not null,state text not null,version bigint not null);
create table if not exists migration_runs(id text primary key,plan_id text not null,idempotency_key text not null,unique(plan_id,idempotency_key));
create table if not exists migration_ledger(project_id text not null,source_id text not null,fingerprint text not null,payload jsonb not null,unique(project_id,fingerprint));
create table if not exists migration_checkpoints(plan_id text primary key,committed_offset integer not null,observed_rows integer not null,updated_at timestamptz not null);
