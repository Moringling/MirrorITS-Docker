UPDATE repository_metadata
SET name = 'docker~' || name
WHERE instr(name, '~') = 0;

UPDATE repository_files
SET repository = 'docker~' || repository
WHERE instr(repository, '~') = 0;

UPDATE image_request_stats
SET repository = 'docker~' || repository
WHERE instr(repository, '~') = 0;
