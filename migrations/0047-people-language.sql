-- The interface language a person chose for Studio, as a language tag like
-- 'da'. It follows the person to every browser they sign in from; null is "not
-- chosen", and the installation's language applies. Which languages exist is
-- not known here: Studio holds the texts, so a new language needs no migration.
--
-- The people table's row security already lets a person read and change only
-- their own row under app.person_id.
alter table resonans_app.people
  add column if not exists language text
  constraint people_language_tag check (language ~ '^[a-z]{2,3}(-[A-Za-z0-9]{2,8}){0,3}$');
