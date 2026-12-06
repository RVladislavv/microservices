# Go 1.26 в этом репозитории

Проект рассчитан на **Go 1.26.0** (`go.work`). Системный Homebrew Go (1.27+) ломает `golangci-lint` (export data version).

## Что уже настроено

| Файл | Назначение |
|------|------------|
| `go.work` | `toolchain go1.26.0` — `go` сам подтягивает SDK |
| `Taskfile.yaml` | `GOTOOLCHAIN=go1.26.0` для `task format`, `task lint`, `go install` в bin/ |
| `.envrc` | `direnv allow` в этой папке |
| `.mise.toml` / `.tool-versions` | `mise install` / `asdf install` в этой папке |

## Быстрая проверка

```bash
cd microservices
go version          # ожидается go1.26.0 (после первого скачивания toolchain)
task lint
```

Первый запуск может скачать `go1.26.0` в `~/go/pkg/mod/golang.org/toolchain/...`.

## Терминал без direnv/mise

```bash
export GOTOOLCHAIN=go1.26.0
```

Только в сессии, где работаешь с курсом; на работе в других репо переменная не нужна.