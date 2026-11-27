# Capture the Map

Capture the Map is a tile-claiming game built to learn how databases handle writes, viewport reads, partitioning, and eventually sharding. Each coordinate on the 256 × 256 board has at most one owner. If Iris captures Amber’s tile at (127, 128), the owner changes and the number of tiles stays the same.

## Run the API

You’ll need Go, Docker, and a terminal. Run Go commands from the directory containing `main.go` and `go.mod`.

**Existing lab setup.** If you already have the `capture-map-lab` and `capture-map-forwarder` containers from the walkthrough, start them and reuse your board:

```sh
docker start capture-map-lab capture-map-forwarder
```

**Fresh setup.** On a fresh machine, publish the database port when creating the container. This gives Go the same connection address in one step:

```sh
docker run -d --name capture-map-lab \
  -p 127.0.0.1:5433:5432 \
  -e POSTGRES_PASSWORD=maplab \
  -v capture-map-data:/var/lib/postgresql/data \
  postgres:16
```

Once PostgreSQL is ready, open a SQL shell:

```sh
docker exec -it capture-map-lab psql -U postgres -d postgres
```

For a fresh board, run the following in that shell. The two sample tiles sit on opposite sides of the boundary used in the partitioning exercise.

```sql
CREATE TABLE tiles (
    x integer,
    y integer,
    team text NOT NULL,
    PRIMARY KEY (x, y)
);

INSERT INTO tiles (x, y, team) VALUES
    (127, 128, 'amber'),
    (128, 128, 'jade');
```

In your project terminal, start the server:

```sh
export DATABASE_URL='postgres://postgres:maplab@127.0.0.1:5433/postgres?sslmode=disable'
go run .
```

Go creates a shared connection pool with pgx and pings PostgreSQL at startup. When you see `Connected to PostgreSQL`, open [the board API](http://localhost:8080/tiles).

## Read and claim tiles

| Endpoint | Status | Behaviour |
| --- | --- | --- |
| `GET /health` | Working | Returns a short message from the HTTP server. |
| `GET /tiles` | Working | Reads claimed tiles from PostgreSQL and returns JSON ordered by x, then y. |
| `POST /claim` | Current exercise | Accepts a tile as JSON and inserts or updates its owner. |

Once the claim handler is wired up, try a takeover:

```sh
curl -i http://localhost:8080/claim \
  -H 'Content-Type: application/json' \
  -d '{"x":127,"y":128,"team":"iris"}'

curl http://localhost:8080/tiles
```

Expect the claim to return HTTP 204 with an empty body. In the tile list, (127, 128) should now belong to Iris. The primary key identifies the tile, so the same SQL statement handles both an empty square and an occupied one:

```sql
INSERT INTO tiles (x, y, team)
VALUES ($1, $2, $3)
ON CONFLICT (x, y) DO UPDATE
SET team = EXCLUDED.team;
```

Go supplies the three parameters. On a conflict, `EXCLUDED.team` holds the incoming claim’s team.

## Experiment with partition pruning

The API currently reads the plain `tiles` table. The SQL lab uses a separate `tiles_partitioned` table in the same database. If you created west and east during the walkthrough, skip straight to the query plans. For a fresh lab, run this once in `psql`:

```sql
CREATE TABLE tiles_partitioned (LIKE tiles INCLUDING ALL)
PARTITION BY RANGE (x);

CREATE TABLE tiles_west PARTITION OF tiles_partitioned
FOR VALUES FROM (0) TO (128);

CREATE TABLE tiles_east PARTITION OF tiles_partitioned
FOR VALUES FROM (128) TO (256);

INSERT INTO tiles_partitioned (x, y, team)
SELECT x, y, team FROM tiles;
```

That last statement copies the board as it exists at that moment. Later claims through the API update `tiles`. To see where PostgreSQL placed each copied row, run:

```sql
SELECT x, y, team, tableoid::regclass AS stored_in
FROM tiles_partitioned
ORDER BY x, y;
```

Now ask which partitions a viewport needs:

```sql
EXPLAIN (COSTS OFF)
SELECT x, y, team FROM tiles_partitioned
WHERE x BETWEEN 112 AND 127 AND y BETWEEN 120 AND 135;
```

Look for `tiles_west` in the plan. Change the upper x bound from 127 to 128 and run it again. SQL’s `BETWEEN` includes 128, which is the first column in east, so both partitions appear. Compare the partition names even if PostgreSQL chooses a different scan type on your machine.

## Next experiments

- Add viewport bounds to `GET /tiles` so the game can request just the visible rectangle.
- Draw those tiles in a browser and send a claim when a player clicks a square.
- Revisit sharding by placing west and east on independent PostgreSQL instances. Use the same two viewport queries to work out when Go needs to contact one database or both.
