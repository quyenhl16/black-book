# black-book

Simple Go project structure for easy development and scaling.

## Folder structure

```text
black-book/
+-- cmd/
|   +-- black-book/
|       +-- main.go
+-- internal/
|   +-- app/
|       +-- app.go
+-- pkg/
|   +-- hrw/
|   |   +-- hrw.go
|   |   +-- hrw_test.go
|   +-- README.md
+-- configs/
|   +-- config.example.yaml
+-- docs/
|   +-- README.md
+-- scripts/
|   +-- README.md
+-- test/
|   +-- README.md
+-- go.mod
+-- README.md
```

## Run

```bash
go run ./cmd/black-book
```

## Packages

See package index in `pkg/README.md`.
