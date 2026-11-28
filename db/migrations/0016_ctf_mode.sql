-- CTF mode (redesign phase 0): a task can run in 'ctf' mode, which targets a
-- single box and captures flag(s) in the least time/tokens, instead of the
-- default 'pentest' dual-graph exploration. These columns are additive and
-- nullable/defaulted, so every existing task keeps its current behaviour: an
-- unset mode is 'pentest' and the pentest path ignores the flag fields.
--
-- mode          exploration strategy; CHECK keeps it to the two known modes.
-- flag_format   the flag's regex (e.g. 'flag\{[^}]+\}', 'HTB\{[^}]+\}'); the
--               submit_flag tool and flag auto-detection validate against it.
-- flag_hashes   optional known-answer hashes (md5/sha1/sha256 hex of the flag)
--               for blind validation when the literal flag is unknown; JSON
--               array of strings.
-- ctf_category  optional operator hint (web|pwn|crypto|rev|forensics|misc) that
--               seeds deterministic triage; empty = let triage fingerprint it.

ALTER TABLE tasks
    ADD COLUMN IF NOT EXISTS mode         TEXT  NOT NULL DEFAULT 'pentest'
        CHECK (mode IN ('pentest','ctf')),
    ADD COLUMN IF NOT EXISTS flag_format  TEXT  NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS flag_hashes  JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS ctf_category TEXT  NOT NULL DEFAULT '';
