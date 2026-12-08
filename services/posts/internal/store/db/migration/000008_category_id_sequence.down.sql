-- Nothing to undo: the sequence is derived from the data, not the other way
-- round. Rewinding it would only re-create the collision this migration exists
-- to prevent.
SELECT 1;
