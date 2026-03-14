# loglint

`loglint` — кастомный линтер для Go, который проверяет лог-сообщения по правилам из тестового задания:

- сообщение начинается со строчной буквы;
- сообщение написано только на английском;
- сообщение не содержит спецсимволы или эмодзи;
- лог не содержит потенциально чувствительные данные.

Линтер поддерживает:

- `log/slog`
- `go.uber.org/zap`
- запуск как standalone-анализатор;
- подключение как **module plugin** для `golangci-lint`;
- настройку через конфиг;
- SuggestedFixes для безопасных автоисправлений;
- кастомные паттерны для поиска секретов;
- CI через GitHub Actions.

## Структура проекта

```text
.
├── .github/workflows/ci.yml
├── analyzer/
│   ├── analyzer.go
│   ├── analyzer_test.go
│   ├── rules_test.go
│   └── settings.go
├── cmd/loglint/main.go
├── plugin.go
├── testdata/src/loglint/loglint.go
├── .custom-gcl.yml.example
├── .golangci.yml.example
├── .loglint.yml.example
└── README.md
```

## Как это работает

Линтер построен на `golang.org/x/tools/go/analysis`.

1. `golangci-lint` или standalone-драйвер загружает пакет.
2. Анализатор проходит по AST и ищет вызовы логгеров.
3. Для каждого вызова он определяет:
   - относится ли вызов к `slog` или `zap`;
   - где именно находится message-аргумент;
   - можно ли вычислить сообщение как константную строку.
4. После этого применяются проверки.
5. Для безопасных случаев линтер прикладывает `SuggestedFixes`.

## Какие вызовы покрываются

### `log/slog`

- `slog.Info/Error/Warn/Debug`
- `(*slog.Logger).Info/Error/Warn/Debug`
- `*Context`-варианты
- `Log` и `LogAttrs`

### `zap`

- `(*zap.Logger).Info/Debug/Warn/Error/Fatal/Panic/DPanic`
- `(*zap.SugaredLogger).Info* / Warn* / Error* / ...`
- `Infof`, `Infow` и похожие методы

## Автоисправления

Автофикс включён только там, где он относительно безопасен:

- перевод первой буквы в lowercase;
- удаление неанглийских букв;
- удаление спецсимволов/эмодзи.

Для чувствительных данных автофикс **не делается**, потому что автоматическая замена может исказить смысл лога.

## Локальный запуск как standalone

```bash
go mod tidy
go build ./...
go test ./...
go run ./cmd/loglint ./...
```

## Подключение к golangci-lint

Сейчас `golangci-lint` рекомендует использовать **Module Plugin System**, а не старый Go Plugin System.

### 1. Подготовить конфиг сборки кастомного бинаря

Создай `.custom-gcl.yml`:

```yaml
version: v2.11.3
name: custom-gcl
plugins:
  - module: github.com/example/loglint
    path: .
```

### 2. Подготовить `.golangci.yml`

```yaml
version: "2"
linters:
  default: none
  enable:
    - loglint
  settings:
    custom:
      loglint:
        type: module
        description: checks log messages and sensitive data leaks
        settings:
          config: .loglint.yml
          enable_autofix: true
```

### 3. Собрать кастомный golangci-lint

```bash
golangci-lint custom
./custom-gcl run ./...
```

## Конфигурация `loglint`

Поддерживается внешний конфиг `.loglint.yml`:

```yaml
check_lowercase: true
check_english: true
check_special: true
check_sensitive: true
enable_autofix: true
allowed_runes: " "
sensitive_keywords:
  - password
  - token
  - api_key
  - client_secret
sensitive_patterns:
  - '(?i)private[ _-]?key'
  - '(?i)session[ _-]?id'
```

### Значения

- `check_lowercase` — проверка lowercase в начале сообщения.
- `check_english` — запрет неанглийских букв.
- `check_special` — запрет спецсимволов и эмодзи.
- `check_sensitive` — поиск потенциальных секретов.
- `enable_autofix` — включение SuggestedFixes.
- `allowed_runes` — список разрешённых дополнительных символов.
- `sensitive_keywords` — кастомные ключевые слова.
- `sensitive_patterns` — regex-паттерны для чувствительных данных.

## Примеры

### Плохо

```go
slog.Info("Starting server")
slog.Error("ошибка подключения")
logger.Warn("server started!!!")
logger.Info("user password: " + password)
```

### Хорошо

```go
slog.Info("starting server")
slog.Error("failed to connect to database")
logger.Warn("server started")
logger.Info("user authenticated successfully")
```

## Ограничения

- Для lowercase / English / specials линтер умеет надёжно проверять в первую очередь **константные строковые сообщения**.
- Для поиска секретов анализируется не только message, но и другие аргументы лог-вызова.
- Очень сложные динамические выражения могут давать false negative или false positive — это нормальный компромисс для тестового задания.

## Что можно улучшить дальше

- добавить отдельные диагностические сообщения для конкретного найденного секрета;
- сделать более умный autocorrect для переводов и эмодзи;
- добавить поддержку других логгеров;
- добавить golden-тесты для SuggestedFixes.
