-- Rename the default solo group from "Just me" to "Me".
UPDATE groups
SET name = 'Me'
WHERE name = 'Just me';
