# Local development

[Project overview](../README.md) · [Client setup](CLIENT_SETUP.md) ·
[Server reference](../server/README.md) · [Deployment](../deploy/README.md)

## Start the server

Choose one option. Each uses port `15779`. Run the commands from the repository root
in a fresh terminal.

### Temporary world with Go

Use Go 1.25 for a local session that ends when the process stops.

```sh
cd server
go run ./cmd/server -in-memory -addr 127.0.0.1:15779
```

The server listens only on this computer. Accounts, characters and items live in memory.

### PostgreSQL with Docker Compose

[Docker Compose](../docker-compose.yml) builds the Go server and starts PostgreSQL 16.
You don't need a local Go toolchain or a separate database installation.

```sh
docker compose up --build
```

Use this development configuration on a trusted machine. It publishes ports `15779` and
`5432` with development database credentials. See the [deployment guide](../deploy/README.md)
before exposing a server to others. If you run Docker inside LXC, the container needs nesting enabled.

Run `docker compose down` to stop the stack and keep your data. **Adding `-v` deletes
the database volume**, including saved accounts and characters.

### PostgreSQL without Docker

Create an `opensro` database on your local PostgreSQL instance. With the default development
user and password (both `postgres`) on `localhost:5432`, run the following.

```sh
cd server
go run ./cmd/server -addr 127.0.0.1:15779
```

For a different database connection, set the server's `-postgres-dsn` flag.

## Connect a client

Use a [downloaded client](CLIENT_SETUP.md) or open [client/project.godot](../client/project.godot)
in Godot 4.8. For an editor run, put your archives in `client/pk2/` or set the archive paths
[below](#inspect-a-specific-asset). If your Godot executable is named `godot4`, you can also
launch the project from the repository root with `godot4 --path client`.

Wait for `gateway listening` in the server log. Enter `127.0.0.1:15779` on the login screen,
register an account, log in and create a character.

### Why the world may feel empty

The server starts without game data. The client reads your archives for visuals and sound.
The server needs its own [reference tables](../server/README.md#reference-data) for skills,
items, monsters and progression. For example, characters can't level without the EXP table.
Monster AI, aggression, combat and player death are disabled by default.

The [server guide](../server/README.md) lists the switches and export tools.
The [deployment guide](../deploy/README.md) covers importing tables and running a persistent world.

## Inspect a specific asset

For a normal game session, the `pk2` folder is enough. To test a particular archive, set
the corresponding environment variable before launching the client. Each path overrides
the matching archive in the folder.

- `OPENSRO_PK2_PATH` for `Data.pk2`
- `OPENSRO_MAP_PK2_PATH` for `Map.pk2`
- `OPENSRO_MEDIA_PK2_PATH` for `Media.pk2`
- `OPENSRO_PARTICLES_PK2_PATH` for `Particles.pk2`
- `OPENSRO_MUSIC_PK2_PATH` for `Music.pk2`

For pack priority and overlays, see [asset packs](protocol/asset_packs.md).
[World3D](../client/scripts/World3D.gd) also accepts these paths for focused loading tests.

- **A scenery model** — `OPENSRO_BSR_PATH` for a `.bsr` inside the data archive
- **An animated skeleton** — `OPENSRO_BSK_PATH` and `OPENSRO_BAN_PATH` for the skeleton and animation
- **Region terrain** — `OPENSRO_MAPM_PATH` for a `.m` in the map archive
- **A minimap image** — `OPENSRO_MAPM_TEXTURE_PATH` for the matching `.ddj` in the media archive
- **Placed objects** — `OPENSRO_MAPO_PATH` for a region's `.o` in the map archive, with models in the data archive

### Check an archive without starting the client

From `server/`, substitute paths to your own archives. These tools list matching paths,
check scenery textures, check character models and find objects by region, respectively.

```sh
go run ./cmd/pk2list -pk2 "/path/to/Data.pk2" -filter grass
go run ./cmd/audittextures -data "/path/to/Data.pk2"
go run ./cmd/auditcharacters -data "/path/to/Data.pk2"
go run ./cmd/findregionassets -map "/path/to/Map.pk2" -data "/path/to/Data.pk2" -filter jangan
```

`auditcharacters` checks conventional model paths. To check the models that equipment
actually names, see [check_item_requirements.gd](../client/tools/check_item_requirements.gd).
Keep all game files and generated data out of commits.

## Find the implementation notes

| Topic | Where to look |
| --- | --- |
| Archives and scenery | [PK2 directories](protocol/PK2_FORMAT.md), [model references](protocol/BSR_FORMAT.md), [meshes](protocol/BMS_FORMAT.md), [materials](protocol/BMT_FORMAT.md) |
| Characters and equipment | [Item data](protocol/ITEM_FORMAT.md), [equipment slots](protocol/EQUIP_SLOTS.md), [avatars](protocol/avatars.md) |
| Terrain and objects | [Terrain](protocol/MAPM_FORMAT.md), [object placement](protocol/MAPO_FORMAT.md), [additional placements](protocol/MAPO2_FORMAT.md) |
| Routes, bridges and stairs | [Region data](protocol/REGIONINFO_FORMAT.md), [navigation meshes](protocol/NVM_FORMAT.md), [movement](protocol/NAVMESH_MOVEMENT.md) |
| Effects and lighting | [Particles](protocol/EFP_FORMAT.md), [environment](protocol/ENVIRONMENT_FORMAT.md) |
| Earlier experiments | [Progress log](PROGRESS.md), [investigation notes](WORLD_ISSUES.md) |

## Test a change

- **Server.** From `server/`, run `go test -p 1 ./...`. Use a separate `opensro_test` database
  for PostgreSQL tests. See `OPENSRO_TEST_POSTGRES_DSN` in [CI](../.github/workflows/ci.yml).
- **Client.** See [client tools](../client/tools/README.md) for individual scripts and the
  [CI workflow](../.github/workflows/ci.yml) for the complete suite.
- **Native readers.** See the [Rust build and test instructions](../native/README.md).

Read [CONTRIBUTING.md](../CONTRIBUTING.md) before opening a pull request.
If you're working with an AI coding agent, start with [AGENTS.md](../AGENTS.md).
