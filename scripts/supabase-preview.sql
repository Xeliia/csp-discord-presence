-- Step 1. Create a non-listable public bucket in an empty, dedicated project.
-- Discord RPC rejects ~400-char Supabase signed URLs (code 4000), so public=true
-- allows short ~115-char GET URLs using unguessable 128-bit random filenames.
-- Zero storage.objects policies are created, so anonymous listing, uploads,
-- overwrites, and deletes remain completely blocked.
-- Existing storage is never overwritten.
do $setup$
begin
  if exists (select 1 from storage.buckets)
     or exists (select 1 from pg_policies where schemaname = 'storage' and tablename = 'objects') then
    raise exception 'Expected empty Storage with no object policies. No changes made.';
  end if;
  insert into storage.buckets (id, name, public, file_size_limit, allowed_mime_types)
    values ('csp-previews', 'csp-previews', true, 262144, array['image/png']);
end;
$setup$;

select id, public, file_size_limit, allowed_mime_types
from storage.buckets where id = 'csp-previews';
