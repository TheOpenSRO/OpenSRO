# Offline catalog migration rehearsal

This operator tool maps a legacy installation to an official installation.
It has no database connection. It writes a private, inert PK3 to a new
directory. Keep the output outside the repository, installs, distribution
folders and backups shared with players. The output contains game data.

From the server directory, with two read-only archive folders and a private
parent directory, run the following commands.

```sh
go run ./cmd/catalog-pilot -legacy "$OLD" -official "$NEW" -out "$PRIVATE/trial" -legacy-packs -assets
go run ./cmd/catalog-pilot -legacy "$OLD" -official "$NEW" -verify "$PRIVATE/trial/private-catalog.pk3" -legacy-packs -assets
```

Omit `-assets` in both commands for a Media-only rehearsal. Omit
`-legacy-packs` in both to compare just the bases. The official side
always reads the base PK2s. The optional legacy layers use the same archive
order as the game and exclude loose overrides. A layer that hides an active
base ID or changes its code stops the run. Pack resources remain separate.

The tool checks input SHA-256 fingerprints twice during generation. The
pack writer verifies every output entry by reading it back before rename.
`-verify` checks input fingerprints and layer order against a previous run.
A successful exit verifies this step only. Review unresolved references
and gameplay differences before attempting a conversion.

## Reading the pack

All entries live under `opensro/migration/v1/`. Nothing shadows a game
table or path. CSV files use UTF-8. Column numbers refer to zero-based
source fields, including Service.

- `inputs.csv` pins base archives and any included pack layers.
- `ids.csv` gives old ID, code, proposed target ID, match type, number
  reuse and the selected fields that differ. Resolve by table and code
  before using a number. Character, item and gate building IDs share the
  object namespace. Gate points, skills and skill groups have their own.
  A designated return gate stores a building ID.
- `overlays.csv` separates added or changed rows in the legacy layers.
- `differences.csv` records both values of each checked field. The checks
  include type, level requirements, stack size and equipment class where
  applicable. `stack_limits.csv` proposes keeping the old limits at the
  target item IDs. The running game ignores these files.
- `extensions/*.csv` contains headerless, staged rows for absent codes in
  source column order. The provisional extension ID is 1,048,576 plus the
  old ID in its namespace. Each input must fit below that boundary.
  This makes assignments stable across repeated runs of the same source
  even when the official catalog grows. Confirm all storage and wire widths
  before adopting this range.
- `unresolved.csv` records ambiguous groups and missing links. Ambiguous
  IDs or code names within a table halt generation. The last occurrence
  of the same ID and code wins. The pilot handles the ten character attack
  skills, skill chains, groups, prerequisites and teleport objects. Unresolved
  fields in staged rows are blank. Do not import these rows directly.
- With `-assets`, `files.csv` lists differing paths by volume and both
  hashes when present. `blobs/<sha256>` holds one private copy of each
  distinct legacy payload. Identical names in separate volumes stay
  distinct in the index. Official-only paths have no legacy blob.

## Exporting the existing baseline

After verifying a private pack, pass `-stack-baseline "$PRIVATE/trial/private-catalog.pk3"`
to `export-refdata` in items, chargen and mall modes with the full official
item index. This restores the old per-item limits for matched codes with
different caps. The exporter checks the proposed ID, code and current
official limit before accepting the baseline. A missing or changed row
stops the export. Extensions retain their original limit in the staged
rows. OpenFilter category overrides apply at runtime and stay out of the
baseline. Run the export in isolation until the remaining checks pass.

## Before a cutover

Compare the actual exported IDs and codes with the server tables. This
pilot reads the plain skill index. Reconcile alternative indexes, skill
parameters, quests, gates and other dependent tables separately. Review
changes to stack limits, character creation, safe regions and navigation.
Test a restored database with the same client and server reference data.
Require an explicit resolution for unknown records, preserve item instances,
owners, quantities and progression, and rehearse rollback. The pack has
no distribution clearance and must never be served to players.
