# Verify SDK behavior

[All guides](../README.md) · [Compatibility](compatibility.md) · [Endpoint index](../../feature.md)

The repository tests use synthetic credentials, fixtures and local HTTP
servers. They cover the SDK's request and response handling. Actual delivery,
client display, authentication, directory changes and plugin behavior require
[checks against your deployment](compatibility.md).

## Run the tests

From the SDK repository root, use an installed Go toolchain with dependencies
available locally. No Youdu account is required.

```sh
export GOTOOLCHAIN=local
go version
go test -count=1 -v -run '^TestMigrationExample$' .
go test -count=1 -race ./...
go vet ./...
make check-mod
go -C internal/tools mod tidy -diff
```

The [test workflow](../../.github/workflows/test.yml) covers Go 1.26.0,
1.26.x and 1.27.x. Check the runs for the revision you use.
The [lint workflow](../../.github/workflows/lint.yml) runs `make lint` with
the [pinned tools](../../internal/tools/go.mod) and [lint configuration](../../.golangci.yml).
That command can tidy both modules. Inspect any resulting changes.

## Historical baseline

The [test matrix](https://github.com/addcnos/youdu/actions/runs/50283222665)
and [lint run](https://github.com/addcnos/youdu/actions/runs/50283222623)
passed for [`c831517`](https://github.com/addcnos/youdu/commit/c831517a6308a105b1b0d8edc56a180d26509f23).
That revision predates the migration checks. The subsequent local migration
check recorded 763 passing cases per toolchain, including subtests and four
examples, on Go 1.26.0, 1.26.12 and 1.27.5. Treat those counts as historical.

## What the checks cover

| Area | Evidence |
| --- | --- |
| Client and public API | `TestPublicAPI` checks ten service fields and the removal of 47 flat client methods. `TestClientOptions` checks construction and option validation. |
| Getting started | [TestMigrationExample](../../example_migration_test.go) checks the root README's first Go example and runs the lookup and send flow against a mock server. |
| Outbound API | [46 distinct HTTP paths](../../feature.md) with their methods, SDK entry points and protocol tests. The v2 [baseline](https://github.com/addcnos/youdu/tree/386068a892e6cf50d64da49d62fa51886bae5955) had 34 paths. |
| Messages | Nine application content types and five session types share two send endpoints. See [content coverage](../../feature.md#message-content). |
| Token and retry behavior | `TestTokenProvider`, `TestRetryPolicy` and `TestUserStateDelete` exercise refresh, invalidation, retry limits and GET writes. |
| Files | `TestMediaUpload`, `TestMediaDownload`, `TestUserAvatar` and `TestMenuArchive` cover transfers, bounds, invalid responses and archive parsing. |
| Callbacks | [Four callback categories](../../feature.md#callbacks) cover signature validation, typed parsing and reply bodies. Inbound events are counted separately from outbound requests. |

## Reconcile the endpoint list

[The manifest](../../internal/testdata/v3-endpoints.txt) stores one row per unique
path. Each row records the HTTP method, path, service methods and test names.
Aliases share a path with alias lookup. Group listing and filtering also
share a path. Local ZIP parsing creates no additional request.

`TestMigrationExample` compares the manifest to the five-column rows in
[feature.md](../../feature.md). The protocol tests in that table exercise
the actual requests. For a new endpoint, update its test, manifest entry,
coverage row, guide link and expected path count together.

## Record deployment results

Use dedicated test accounts. Record the server version, plugin configuration,
redacted field names, status codes and observable results. Exclude raw
requests, passwords, keys, tokens, personal details and message bodies.
The repository's offline tests make no claim about a particular live installation.
