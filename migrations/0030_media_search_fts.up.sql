-- Migration 0030: FTS5 trigram index for media title search.
--
-- media_items.id is a TEXT id, and SQLite's VACUUM may renumber the
-- implicit rowids of media_items. media_search_documents therefore keeps
-- a stable INTEGER PRIMARY KEY for the FTS rowid, and maps it to the
-- public media id. Searches return media_items.id values through this
-- mapping, so they never depend on media_items rowids.
--
-- The index stores ASCII-lowered title/sort_title, and the tokenizer is
-- case-sensitive. SQLite lower() and LIKE's default case folding are
-- ASCII-only; using FTS5's default case folding here would also fold
-- non-ASCII characters and could make the candidate set differ from the
-- literal LIKE predicate that guards it.
CREATE TABLE media_search_documents (
    rowid      INTEGER PRIMARY KEY,
    item_id    TEXT NOT NULL UNIQUE,
    title      TEXT NOT NULL,
    sort_title TEXT NOT NULL
);

CREATE VIRTUAL TABLE media_items_fts USING fts5(
    title,
    sort_title,
    tokenize = 'trigram case_sensitive 1'
);

CREATE TRIGGER media_items_fts_ai
AFTER INSERT ON media_items
BEGIN
    INSERT INTO media_search_documents(item_id, title, sort_title)
    VALUES (
        NEW.id,
        lower(COALESCE(NEW.title, '')),
        lower(COALESCE(NEW.sort_title, ''))
    );

    INSERT INTO media_items_fts(rowid, title, sort_title)
    SELECT rowid, title, sort_title
    FROM media_search_documents
    WHERE item_id = NEW.id;
END;

CREATE TRIGGER media_items_fts_ad
AFTER DELETE ON media_items
BEGIN
    DELETE FROM media_items_fts
    WHERE rowid = (
        SELECT rowid FROM media_search_documents WHERE item_id = OLD.id
    );

    DELETE FROM media_search_documents WHERE item_id = OLD.id;
END;

CREATE TRIGGER media_items_fts_au
AFTER UPDATE OF id, title, sort_title ON media_items
BEGIN
    UPDATE media_search_documents
    SET item_id = NEW.id,
        title = lower(COALESCE(NEW.title, '')),
        sort_title = lower(COALESCE(NEW.sort_title, ''))
    WHERE item_id = OLD.id;

    UPDATE media_items_fts
    SET title = lower(COALESCE(NEW.title, '')),
        sort_title = lower(COALESCE(NEW.sort_title, ''))
    WHERE rowid = (
        SELECT rowid FROM media_search_documents WHERE item_id = NEW.id
    );
END;

INSERT INTO media_search_documents(item_id, title, sort_title)
SELECT id, lower(COALESCE(title, '')), lower(COALESCE(sort_title, ''))
FROM media_items;

INSERT INTO media_items_fts(rowid, title, sort_title)
SELECT rowid, title, sort_title FROM media_search_documents;
