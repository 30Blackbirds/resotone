-- Whose address is this?
--
-- Withdrawing an organisation's invitations to a person leaves out an address
-- they accepted with before when it is somebody else's now, and that somebody
-- is usually not in the organisation in scope. Under app.person_email the
-- people whose address it is are visible, like the invitations sent to it.
-- Only Resotone sets it, to one address at a time, so nobody can list people.
drop policy if exists people_address on resonans_app.people;
create policy people_address on resonans_app.people
  for select using (lower(email) = resonans_app.scope_text('app.person_email'));
