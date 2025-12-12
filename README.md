# Mini Redis

A simple Redis-like server in Go.

---

## Features

- `SET`, `GET`, `DEL`, `HSET`, `HGET`, `PING`, `ECHO`
- Basic interface in browser
- In-memory store

---

## Run

```bash
go run main.go
```

Open browser:

```
http://localhost:9090
```

---

## Example Commands

```
SET foo bar
GET foo
HSET myhash field1 value1
HGET myhash field1
PING
ECHO hello
DEL foo myhash
```
