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
  old ID in its namespace. Travel points use 32,768 plus the old ID to fit
  their unsigned 16-bit fields. Each input must fit below its boundary.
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

## Private mixed-mode client test

The optional second pass needs a full rehearsal, the original inputs and
a fresh staging directory. Use the same pack flags as in the first pass.

```sh
go run ./cmd/catalog-pilot -legacy "$OLD" -official "$NEW" -assets -legacy-packs \
    -runtime-from "$PRIVATE/trial/private-catalog.pk3" -out "$PRIVATE/runtime"
```

This targets the official layout with a split item list, a blank object
name index and indexed text tables with an extra numeric row ID. It
verifies both sets of input fingerprints and writes a **different** pack
named `private-runtime.pk3`. Only this second file belongs in a private,
isolated test client's archive folder with `assets.source` set to `mixed`.
Keep the test client disconnected from any server with legacy IDs.
Switch back to `pk2` before changing the base archives. The client has no
fingerprint check at startup. Rebuild both packs after any input update.

- The official item list retains its order. The last part adds only missing
  codes after checking every staged field against the legacy catalog and
  the extension ID rule. The client still takes stack limits from the
  server. Use the first pack for the server baseline export.
- The text adapter combines the official parts and removes their numeric
  row ID for the existing client. Empty translation markers such as
  `NULL` leave the client's own fallback available. Legacy object names,
  equipment names, UI labels and quest text fill absent keys. NPC greetings
  and the quest index both use the merged speech and title file.
  Indexed files with CRLF record endings can contain LF inside language
  fields. The builder folds those breaks to spaces before splitting the
  columns. Explicit markup such as `<br>` still controls line breaks.
- To enable old title sequences, add `-intro-prefix legacy_` to the
  runtime command. Only direct text files in `script/intro/` are copied.
  A conflicting output path stops the build. Select a sequence with the
  prefixed name in the server's `-login-intro` setting. Omitting the option
  leaves the title files alone.
- Art and sound use a file type allowlist. New paths must be absent from
  **every** official base. The pack reader shares names across volumes,
  so two different payloads for one missing path stop the build.
- Without `-gameplay` this is a client catalog test. It does not migrate characters, skills,
  travel, navigation, saved state or gameplay parameters. A successful
  load does not establish that all linked assets exist or render.

Both packs contain private data. Never publish either one.

## Isolated gameplay rehearsal

Use a new output directory. Start in the server directory. The server
source directory must contain a clean set of the supported CSV exports.
Keep the launcher, client profile, data directory and network listener
separate from any existing game. Use loopback for both client and server.

```sh
umask 077
TOOL="$PWD/cmd/catalog-pilot"
go run ./cmd/catalog-pilot -legacy "$OLD" -official "$NEW" -assets -legacy-packs \
    -runtime-from "$PRIVATE/trial/private-catalog.pk3" -gameplay -out "$PRIVATE/game"
python3 -B "$TOOL/stage_data.py" "$SERVER_CSV" "$PRIVATE/game" "$PRIVATE/server"
# Use a separate folder containing the exact official PK2s with only
# the new private-runtime.pk3 beside them.
go run ./cmd/export-navmesh -archives "$TEST_ARCHIVES" -out "$PRIVATE/server/navmesh"
```

Use Python 3.9 or later. Run `python3 -B -m unittest` in the tool directory
to check the staging rules. Unknown files, unknown references outside the
reported gaps and stale source codes in checked tables stop staging.
The server keeps its enabled item set, gameplay values and stack policy.
The client can display additional official items. Do not bulk import its
item table over the server baseline.

The gameplay pack keeps the existing skill pages, combat data, effects,
sound tables, progression, shops, quests, character roster and routes.
Quest IDs stay in the server's numbering. Effect tables retain the
official rows and add missing weapon and shield codes. Each imported
glow profile gets a separate number to preserve its thresholds, and
each imported seal retains all its particle layers. The builder takes
shared IDs from the official base by code and assigns extensions to absent
codes. A split or merged skill family gets a separate group for each
source family to preserve prerequisites. The offline report still flags
ambiguous groups. Review the three files generated alongside this pack.

- `catalog-ids.csv` is the mapping for this build, including isolated groups.
  Never substitute an older offline report.
- `missing-links.csv` records fields zeroed during the rehearsal.
  An old number can point to an unrelated active skill after conversion.
- `summons.csv` records changed command blocks. Only the model references
  in the summon tuples may change in the database. Spawn counts stay local.

The gameplay pack also includes the complete quest detail layout, with
the paper, title and drag area. To use the English reward descriptions
paired with the server, add `-quest-dir "$PRIVATE/staged/quests"` to the
gameplay build, pointing at the matching server quest CSV directory.
For single monster collection objectives the builder also updates the
quantity when the journal and description both specify the same old
count. Other languages and quest progression stay unchanged. A change
to these CSVs requires a fresh runtime build.

The builder restores the map and guide section headers from the split
indexes. Floor scales come from the draw dimensions and tile counts
when both axes agree. The quest guide keeps enabled entries and fills
gaps from enabled legacy rows. With `-quest-dir`, remaining kill and
gather objectives can use exact monster codes with active map entries.
No coordinates are inferred for unlisted targets.

### Disposable PostgreSQL restore

Use a dedicated local cluster without network listeners. Restore a sanitized
snapshot into a fresh database named `opensro_rehearsal`. Preserve sequence
high-water marks, including the shared item serial sequence. Keep a clean
restore for rollback. Stop every process using the copy. Set PGHOST to the
private Unix socket directory and PGPORT to that cluster's port. Check the
data directory and identity before running the transaction.

```sh
cd "$PRIVATE/game"
psql -X -d opensro_rehearsal -c 'SHOW data_directory'
psql -X -d opensro_rehearsal -f "$TOOL/rehearse.sql"
```

The SQL file is a separate operator step. It checks the complete item and
skill identity sets and uses temporary disjoint IDs for permutations. The
`catalog_trial` schema records the mapping, audit and gaps and prevents
reapplication. Missing skill chains become zero. Unrecognized inventory
items receive placeholders above the catalog range so the rows survive
review. These placeholders cannot be used as real items. Never run this
script against an active shard.

Check every projected row against the clean restore, including quantities,
ownership, gear, skills and unchanged fields. Review both gap reports.
Start a private server only with matching staged CSVs, navigation and
database. Test creation, travel, combat and reconnects. Roll back by
stopping the test server and restoring the clean snapshot and its matching
files together. Reapplying a map to converted data cannot undo the changes.

## Before a cutover

Compare the actual exported IDs and codes with the server tables. This
pilot reads the plain skill index. Reconcile alternative indexes, skill
parameters, quests, gates and other dependent tables separately. Review
changes to stack limits, character creation, safe regions and navigation.
Test a restored database with the same client and server reference data.
Require an explicit resolution for unknown records, preserve item instances,
owners, quantities and progression, and rehearse rollback. The pack has
no distribution clearance and must never be served to players.

## Optional weapon and shield model scrolls

For an existing gameplay pack with the complete D17, D18 and D21 model families,
run the following from this directory with the corresponding server mall table.

```sh
python3 -B model_scrolls.py "$PRIVATE/game/private-runtime.pk3" "$SERVER/mall.csv" "$PRIVATE/model-scrolls"
```

The output contains private game tables. Keep it local. Install the new
`zz_model_scrolls.pk3` alongside the runtime pack, with the same base archives.
Rebuild the overlay whenever the source catalog changes. Verify that the underlying
model files, including both hands and the alternate harp, are available.
The generator checks table references only. Each scroll uses the D16 prices.

Back up the database and mall table. Test on a restored copy with the intended
server before deployment. The optional transaction in `model_scrolls.sql`
inserts exactly three items using the D16 row as the template. The reserved
IDs in this overlay are 1900017, 1900018 and 1900021. Check for collisions
with any additional packs. Run once with `psql -X -f model_scrolls.sql` on
the selected database during maintenance, install the matching output
`mall.csv`, and restart the server. Keep the database, shop and client
tables together on rollback.
