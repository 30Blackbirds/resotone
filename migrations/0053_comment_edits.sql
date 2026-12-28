-- Editing and deleting a comment (US-R128).
--
-- edited_at is when the text last changed. A deleted comment that has replies
-- stays as an empty row, so the thread still reads: deleted_at is set, and the
-- text, the author and the mentions are gone from the row. A deleted comment
-- without replies is deleted.
--
-- Everything here is new or wider than before, so the version before this one
-- keeps running beside it.

alter table resonans_app.document_comments
  add column if not exists edited_at  timestamptz,
  add column if not exists deleted_at timestamptz;

-- `not valid` for the reason migrations/0041 gives: a least-privilege migrator
-- cannot scan the rows, and every one of them met the narrower rule.
alter table resonans_app.document_comments
  drop constraint if exists document_comments_body_check;
alter table resonans_app.document_comments
  add constraint document_comments_body_check
  check (case when deleted_at is null
              then length(btrim(body)) > 0 and length(body) <= 5000
              else body = '' and author = '' and mentions = '{}' end)
  not valid;
