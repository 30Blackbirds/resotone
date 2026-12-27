-- What a mail is about, so that the person who asked for it can be told when it
-- could not be delivered (US-R380): the person whose address it changes, or the
-- invitation it carries. null is a mail nobody signed in asked for, such as a
-- sign-in link: that it failed is only ever in the log, because telling would
-- say whether the address has an account.
--
-- Only an addition: a server of the release before this one runs on with it,
-- and leaves the column empty.
alter table resonans_app.mail_outbox add column if not exists about uuid;
create index if not exists mail_outbox_about_idx on resonans_app.mail_outbox (about, created_at desc)
  where about is not null;
