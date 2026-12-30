# dedup-file-storage

A file storage service in Go that stores identical content only once.

Users upload, download and delete files over HTTP. The bytes are stored in [SeaweedFS](https://github.com/seaweedfs/seaweedfs), and everything about the files is stored in PostgreSQL. If 100 users upload the same 10 MB file, they get 100 files with 100 IDs, but the storage holds 10 MB, not 1 GB.

- **Content deduplication** with SHA-256, safe when the same content is uploaded and removed at the same time
- **Streaming** uploads and downloads, so memory use doesn't grow with the file size
- **Background cleanup** that removes content once no file uses it, and tries again if the storage is down
- **Tests against the real PostgreSQL and SeaweedFS**, including concurrent uploads and storage failures

## Contents

- [Architecture](#architecture)
- [Why deduplicate on top of Haystack?](#why-deduplicate-on-top-of-haystack)
- [How it works](#how-it-works): [write](#write), [read](#read), [delete](#delete), [cleanup](#cleanup)
- [Design decisions](#design-decisions)
- [Run it](#run-it), [API](#api)
- [Try it](#try-it)
- [Tests](#tests)
- [Project structure](#project-structure)

## Architecture

```mermaid
flowchart LR
    client([Client]) -->|HTTP| handler

    subgraph service [file-service]
        handler[Handler] --> logic[Service]
        job[Cleanup job] --> logic
    end

    logic -->|names, hashes, locks| pg[(PostgreSQL)]
    logic -->|bytes| filer

    subgraph seaweed [SeaweedFS]
        filer[Filer] --> master[Master]
        filer --> volume[(Volume server)]
    end
```

A file and its content are two different things:

```mermaid
erDiagram
    CONTENT ||--o{ FILE : "is used by"
    FILE {
        uuid id PK
        text content_hash FK
        text name
        text content_type
        text status
    }
    CONTENT {
        text hash PK
        bigint size
        timestamptz created_at
    }
```

`cat.png` and `copy-of-cat.png` with the same bytes are two rows in `FILE` and one row in `CONTENT`. The SHA-256 hash is also the name of the bytes in SeaweedFS: `/file/<hash>`.

## Why deduplicate on top of Haystack?

SeaweedFS started as an implementation of [Facebook's Haystack paper](https://www.usenix.org/conference/osdi10/finding-needle-haystack-facebooks-photo-storage) (OSDI 2010). Haystack solves the problem of reading one small file out of billions. An ordinary file system often needs several disk reads for that, because it has to find the file first. Haystack packs many small files into large volume files and keeps their positions in memory, so reading a file takes about one disk read.

Haystack doesn't look at the content, though. If the same photo is uploaded 100 times, it's stored 100 times. This project adds that missing part one level above the storage:

| | Question | Answered by |
|---|---|---|
| Haystack / SeaweedFS | How do I **read** one small file quickly? | volumes and an index in memory |
| This service | How do I avoid **storing** the same content twice? | SHA-256 and PostgreSQL |

What deduplication brings:

- **Less disk space**, depending on how many files are identical
- **Less write traffic**: a duplicate never reaches SeaweedFS
- **Fewer entries in the storage**, so also a smaller index and less to replicate or back up

What it costs:

- Every upload is hashed and written to a temporary file first, because the hash is known only after the last byte. New content is therefore written twice.
- If no two files are identical, it saves nothing.

## How it works

### Write

`POST /files?name=cat.png`

```mermaid
sequenceDiagram
    participant C as Client
    participant S as file-service
    participant P as PostgreSQL
    participant W as SeaweedFS

    C->>S: file (streamed)
    S->>S: write to a temporary file and hash it in one pass
    S->>P: lock this hash
    S->>P: does a file already use this content?
    opt new content
        S->>W: store the bytes under the hash
        S->>P: insert the content
    end
    S->>P: insert the file
    S->>P: release the lock
    S-->>C: 201 and the file ID
```

The bytes are stored **before** the rows are written. A crash in between leaves some unused bytes, but never a file without bytes.

### Read

`GET /files/{id}`

1. Look up the file by its ID and check its status.
2. Open the content in SeaweedFS by its hash.
3. Copy it to the client in small pieces. The file is never completely in memory.

`GET /files/{id}/info` returns only the row, without the bytes.

### Delete

`DELETE /files/{id}`

The file is only marked as `DELETED`. From that moment, nobody can read it. The user gets a fast answer, and doesn't have to wait for SeaweedFS. The bytes stay for now, because another file may use the same content.

### Cleanup

A background job runs every 5 minutes, or as set in `CLEANUP_INTERVAL`:

```mermaid
flowchart TD
    A[Remove files marked as DELETED] --> B[Find contents that no file uses]
    B --> C[Lock the hash]
    C --> D{Still unused?}
    D -->|no| E[Leave it alone]
    D -->|yes| F[Delete the row in CONTENT]
    F --> G[Delete the bytes in SeaweedFS]
    G -->|worked| H[Done]
    G -->|failed| I[Put the row back, the next run tries again]
```

SeaweedFS then frees the disk space itself, when it compacts its volumes.

This is the log from a real run in which SeaweedFS was stopped (hash shortened). After it was started again, the next run removed the content.

```
19:09:32 clean up: removed 1 files and 0 contents
19:09:32 clean up: content 1d171ea9…: storage service unavailable: … no such host
```

## Design decisions

**Order the steps so that a crash wastes space, but never loses data.** A row must never promise bytes that aren't there. That's why an upload writes the bytes first and the row second, while the cleanup does the opposite.

| | First | Then | After a crash in between |
|---|---|---|---|
| Write | bytes | row | unused bytes |
| Cleanup | row | bytes | unused bytes |

**Lock the hash, not a row or a table.** Uploads and the cleanup take a PostgreSQL advisory lock on the content hash. Without it, the cleanup could remove bytes that an upload has just decided to reuse. A row lock isn't enough, because new content has no row yet, and a table lock would make all uploads wait for each other. If the service crashes, PostgreSQL releases the lock by itself.

**Count nothing.** There is no "used by 3 files" counter that could become wrong after a crash. The service asks PostgreSQL whether a file still points to the content, and an index on `FILE.CONTENT_HASH` keeps that fast. The foreign key is a second safety net: PostgreSQL refuses to delete content that a file still uses.

**An error doesn't mean that nothing happened.** SeaweedFS may delete the bytes while its answer gets lost. So an upload reuses content only if a file points to it. Otherwise, it stores the bytes again.

## Run it

You need [Docker](https://docs.docker.com/get-docker/). For development and the tests, you also need Go 1.27.5 or newer.

**1. Get the code**

```sh
git clone https://github.com/FerasHamam/dedup-file-storage.git
cd dedup-file-storage
```

**2. Create a file called `.env`** in this folder:

```sh
POSTGRES_USER=files_user
POSTGRES_PASSWORD=change-me
DATABASE_URL=postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@127.0.0.1:5432/files
SEAWEED_FILER_URL=http://127.0.0.1:8888
CLEANUP_INTERVAL=30s
```

| Setting | Used by | Meaning |
|---|---|---|
| `POSTGRES_USER`, `POSTGRES_PASSWORD` | Docker Compose | the database user that is created on the first start |
| `DATABASE_URL` | `go run` and the tests | how to reach PostgreSQL from your computer |
| `SEAWEED_FILER_URL` | `go run` and the tests | how to reach SeaweedFS from your computer |
| `CLEANUP_INTERVAL` | Docker Compose and `go run` | how often the cleanup runs, for example `30s` or `5m`. Without it, every 5 minutes |

Use only letters, digits, `-` and `_` in the password, because it becomes part of a URL. PostgreSQL reads the user and the password only on the first start, so choose them before step 3. `.env` is ignored by Git, so your password stays on your computer.

Inside Docker, the service uses other addresses (`postgres:5432` and `seaweed-filer:8888`). They are set in `docker-compose.yml`, because they are the same on every computer. So is `LISTEN_ADDR`, the address the service listens on. Without it, that's `127.0.0.1:2020`.

**3. Start everything**

```sh
docker compose up -d --build --wait
curl http://127.0.0.1:2020/health
```

To stop it, run `docker compose down`. Your files are kept. `docker compose down -v` also deletes all files and the database.

**While you change the code**, it's quicker to run the service without Docker. PostgreSQL and SeaweedFS stay in Docker:

```sh
docker compose up -d --wait postgres seaweed-filer
docker compose stop file-service
set -a; source .env; set +a
cd file-service
go run .
```

### API

| Request | Success | Errors |
|---|---|---|
| `POST /files?name=<name>` with the bytes as body and a `Content-Type` | `201`, the ID | `400` if the name, size or type is missing |
| `GET /files/{id}` | `200`, the bytes | `404`, `409` |
| `GET /files/{id}/info` | `200`, name, size, type and date | `404`, `409` |
| `DELETE /files/{id}` | `200`, the deleted file | `404`, `409` |
| `GET /health` | `200` | `503` if PostgreSQL can't be reached |

`409` means that the file exists, but isn't in a state that allows the request. If PostgreSQL or SeaweedFS fails, the answer is `500` with a short message, and the details are only in the log.

## Try it

The waiting times below are for `CLEANUP_INTERVAL=30s`.

**1. Upload the same content under two names**

```sh
echo "same content $(date)" > /tmp/same.txt
HASH=$(shasum -a 256 /tmp/same.txt | cut -d' ' -f1)
CAT=$(curl -s --data-binary @/tmp/same.txt -H "Content-Type: text/plain" "http://127.0.0.1:2020/files?name=cat.txt" | grep -oE '[0-9a-f-]{36}')
DOG=$(curl -s --data-binary @/tmp/same.txt -H "Content-Type: text/plain" "http://127.0.0.1:2020/files?name=dog.txt" | grep -oE '[0-9a-f-]{36}')
echo $CAT $DOG
```

You get two different IDs.

**2. Look into the database.** There are two files, but only one content:

```sh
docker compose exec postgres psql -U files_user -d files -c "SELECT id, name FROM file WHERE content_hash = '$HASH'" -c "SELECT size FROM content WHERE hash = '$HASH'"
```

**3. Delete one of them.** The other one still works after the cleanup:

```sh
curl -X DELETE http://127.0.0.1:2020/files/$CAT
sleep 35
curl http://127.0.0.1:2020/files/$DOG
```

**4. Delete the other one too.** After the next cleanup, SeaweedFS answers `404`, because the bytes are gone:

```sh
curl -X DELETE http://127.0.0.1:2020/files/$DOG
sleep 35
curl -s -o /dev/null -w "%{http_code}\n" http://127.0.0.1:8888/file/$HASH
docker compose logs file-service | grep "clean up"
```

**5. Break the storage.** Upload the content again with step 1, then delete both files while SeaweedFS is down:

```sh
docker compose stop seaweed-filer
curl -X DELETE http://127.0.0.1:2020/files/$CAT
curl -X DELETE http://127.0.0.1:2020/files/$DOG
sleep 35
docker compose logs --tail 5 file-service
docker compose start seaweed-filer
sleep 45
curl -s -o /dev/null -w "%{http_code}\n" http://127.0.0.1:8888/file/$HASH
```

The log shows the failed cleanup, and at the end you get `404`: the job has finished its work by itself.

## Tests

Most tests use the real PostgreSQL and SeaweedFS from Docker. Stop the service first, so that its cleanup job doesn't get in their way:

```sh
docker compose up -d --wait postgres seaweed-filer
docker compose stop file-service
set -a; source .env; set +a
cd file-service
go vet ./...
go test -race -count=1 ./...
```

Afterwards, `docker compose start file-service` starts the service again.

The tests use the same database as the service. They remove their own data, and running the cleanup also removes files that are already marked as deleted.

Some that are worth reading:

| Test | What it proves |
|---|---|
| `TestUploadSameContentAtTheSameTime` | 10 uploads of the same new content at once store it exactly once |
| `TestCleanUpWhileUploading` | uploads, downloads, deletes and cleanups of the same content at once never break a file |
| `TestCleanUpKeepsSharedContent` | deleting one file doesn't damage another with the same content |
| `TestCleanUpTriesAgain` | a cleanup that fails is finished by the next one |
| `TestUploadAfterLostAnswer` | content is stored again if it's unclear whether its bytes still exist |
| `TestSpoolRemovesFileWhenReadingFails` | a broken upload leaves no temporary file behind |

## Project structure

```
DBCreate/                 the tables, created on the first start
docker-compose.yml        PostgreSQL, SeaweedFS and the service
file-service/
  main.go                 reads the settings and connects the parts
  internal/files/         handler, service, repository, cleanup job
  internal/storage/       the Storage interface and its SeaweedFS client
  internal/health/        GET /health
  internal/web/           JSON answers
```
