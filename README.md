# Backyard Backup CLI

A versatile command-line utility for backing up databases (PostgreSQL, MySQL, SQLite, and the NoSQL stores MongoDB & Redis) to various storage backends (Local, AWS S3) with support for compression, scheduling, and rich Slack notifications.

## Features

-   **SQL databases**: PostgreSQL, MySQL, SQLite.
-   **NoSQL databases**: MongoDB, **Redis** 🆕.
-   **Storage**: Local Filesystem, AWS S3 (with static credentials).
-   **Compression**: Automatic Gzip compression.
-   **Scheduling**: Cron-based scheduling for recurring backups.
-   **Slack bot notifications** 🆕: rich Block Kit reports (status, database, storage, size,
    duration, destination) on **both success and failure**.
-   **Config**: Simple YAML-based configuration.

### Redis (NoSQL) backups

Redis is backed up **logically** over the native protocol — the tool `SCAN`s every key and
serializes it with `DUMP` (preserving type and TTL) into a portable snapshot. `restore` replays
them with `RESTORE`, so it works against a **live server** without stopping it or swapping RDB
files. No external CLI is required for Redis — it uses the `go-redis` client directly.

## Prerequisites

Ensure you have the command-line tools installed for your database(s):

-   **PostgreSQL**: `pg_dump`, `psql` (Install: `brew install libpq`)
-   **MySQL**: `mysqldump`, `mysql`
-   **MongoDB**: `mongodump`, `mongorestore` (Install: `brew install mongodb-database-tools`)
-   **SQLite**: `sqlite3`
-   **Redis**: _none_ — backups use the native protocol via the built-in client.

## Installation

Clone the repository and build:

```bash
git clone https://github.com/saurabhdhingra/backyard-backup.git
cd backyard-backup
go mod tidy
go build -o dbbackup
```

## Configuration

Copy the example configuration:

```bash
cp config.yaml.example config.yaml
```

Edit `config.yaml` with your credentials. You can use standard fields (`host`, `user`, etc.) or a raw connection string (`dsn`).

### Example (PostgreSQL + S3)

```yaml
database:
  type: postgres
  dsn: "postgresql://user:pass@host:5432/db?sslmode=require"

storage:
  type: s3
  bucket: "my-backups"
  region: "us-east-1"
  access_key: "AWS_ACCESS_KEY"
  secret_key: "AWS_SECRET_KEY"

backup:
  compression: true
  schedule: "@daily"

notify:
  enabled: true
  slack_webhook: "https://hooks.slack.com/..."
```

### Slack notifications

1. In your Slack workspace, create an **Incoming Webhook** (Slack App → *Incoming Webhooks* →
   *Add New Webhook to Workspace*) and copy the URL.
2. Put it under `notify.slack_webhook` and set `notify.enabled: true`.

Every backup then posts a formatted **Block Kit** report to the channel — it shows as the
*Backyard Backup* bot (💾) and includes the status, database, storage backend, artifact size,
duration, and destination. **Failures are reported too**, with the error, so you find out when a
backup breaks instead of discovering it during a restore.

## Usage

### Backup
Run an immediate backup:
```bash
./dbbackup backup
```

### Restore
Restore from a specific backup file in your storage:
```bash
./dbbackup restore --file db_20240101.sql.gz
```
*Note: If using local storage, provide the filename relative to the backup directory configured.*

### Schedule
Start the scheduler process:
```bash
./dbbackup schedule
```

## Acknowledgement
https://roadmap.sh/projects/database-backup-utility

## License
MIT
