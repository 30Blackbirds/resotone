-- A code from an app as a second sign-in step for Resotone's own accounts, and
-- the recovery codes that stand in for it (US-R016).
--
-- Only additions: a server of the release before this one runs on with them.
--
-- The app's secret is sealed by the server (AES-256-GCM, bound to the person,
-- under RESONANS_APP_CODE_KEY) and is never readable here. A recovery code is
-- kept as its SHA-256, bound to the person. A half-finished sign-in is kept as
-- the SHA-256 of its token, like a session.

-- Taking an account over by mail must not give the second step at once: when
-- the password was reset by mail, or the address was changed, an app cannot be
-- set up for a while without a code. null is that neither has happened, or that
-- a code has been given since.
alter table resonans_app.accounts add column if not exists recovered_at timestamptz;

-- When a code was given in this session. null is a session without the step.
alter table resonans_app.auth_sessions add column if not exists second_step_at timestamptz;

create table if not exists resonans_app.account_apps (
  person_id    uuid        primary key references resonans_app.people (id) on delete cascade,
  secret       bytea       not null,
  -- The 30-second step of the newest code that was used. No code of it, or of
  -- an earlier one, works again.
  last_step    bigint      not null,
  created_at   timestamptz not null default now()
);

-- An app that is being set up, or that is to replace another. It counts for
-- nothing until a code from it is given in the session that began it.
create table if not exists resonans_app.account_app_setups (
  person_id    uuid        primary key references resonans_app.people (id) on delete cascade,
  session_hash bytea       not null,
  secret       bytea       not null,
  expires_at   timestamptz not null
);

create table if not exists resonans_app.account_recovery_codes (
  person_id    uuid        not null references resonans_app.people (id) on delete cascade,
  code_hash    bytea       not null,
  used_at      timestamptz,
  primary key (person_id, code_hash)
);

-- A sign-in that still needs its code. It is not a session: the API takes its
-- token on the one route that finishes it.
create table if not exists resonans_app.auth_challenges (
  token_hash   bytea       primary key,
  person_id    uuid        not null references resonans_app.people (id) on delete cascade,
  method       text        not null check (method in ('password', 'email_link', 'confirm', 'invitation')),
  expires_at   timestamptz not null
);
create index if not exists auth_challenges_person_idx on resonans_app.auth_challenges (person_id);

-- No grants here on purpose, as in 0010: the default privileges the setup
-- scripts attach to the app role cover new tables.
do $$
declare t text;
begin
  foreach t in array array['account_apps', 'account_app_setups', 'account_recovery_codes', 'auth_challenges'] loop
    execute format('alter table resonans_app.%I enable row level security', t);
    execute format('alter table resonans_app.%I force row level security', t);
    execute format('drop policy if exists %I on resonans_app.%I', t || '_auth', t);
    execute format('create policy %I on resonans_app.%I for all using (resonans_app.auth_scope()) with check (resonans_app.auth_scope())',
                   t || '_auth', t);
    execute format('drop policy if exists %I on resonans_app.%I', t || '_require_scope', t);
    execute format('create policy %I on resonans_app.%I as restrictive for all using ((select resonans_app.require_scope())) with check ((select resonans_app.require_scope()))',
                   t || '_require_scope', t);
  end loop;
end
$$;
