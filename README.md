# gaespagram

A lightweight Go client for Telegram's **MTProto API**. Use the direct `telegram.Client` methods for common tasks, or call generated Telegram TL requests when you need a lower-level feature. The library supports bot and user accounts, streaming transfers, and update synchronization.

**[Browse the API documentation](https://gaespagram-api-docs.comharp.workers.dev)** · [Source module](https://github.com/IMXD20/gaespagram)

> **Status:** early-stage software. The module path is `github.com/IMXD20/gaespagram`, and APIs and performance may change. Telegram controls account permissions, rate limits, and which methods bots can use.

## Contents

- [Getting started](#getting-started)
- [Authentication and sessions](#authentication-and-sessions)
- [Messages and chats](#messages-and-chats)
- [Files and transfer workers](#files-and-transfer-workers)
- [Updates and handlers](#updates-and-handlers)
- [API overview](#api-overview)
- [Raw MTProto and TL schema](#raw-mtproto-and-tl-schema)
- [Benchmarks](#benchmarks)
- [Development](#development)

## Getting started

**Requirements:** Go 1.23 or newer, Telegram application API ID and hash, and a user account or bot token. Obtain application credentials from [my.telegram.org](https://my.telegram.org/); bot tokens come from BotFather. Store credentials outside source control.

The module path is `github.com/IMXD20/gaespagram`. For a local checkout, replace `../gaespagram` with its local path:

```sh
go mod init example.com/myapp
go mod edit -require=github.com/IMXD20/gaespagram@v0.0.0 -replace=github.com/IMXD20/gaespagram=../gaespagram
go mod tidy
```

Add imports before running `go mod tidy`. To install from the private GitHub repository, configure Git authentication with access to the repository, set `GOPRIVATE=github.com/IMXD20/gaespagram`, and run `go get github.com/IMXD20/gaespagram/telegram`.

### Connect a bot and send a message

Set `TELEGRAM_API_ID`, `TELEGRAM_API_HASH`, `TELEGRAM_BOT_TOKEN`, and `TELEGRAM_TARGET` in your environment. The target can be an accessible username such as `@example`. A bot can only message accounts or chats where Telegram permits it; the recipient may need to start the bot first.

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"
    "strconv"
    "time"

    "github.com/IMXD20/gaespagram/telegram"
)

func main() {
    apiID, err := strconv.ParseInt(os.Getenv("TELEGRAM_API_ID"), 10, 32)
    if err != nil || apiID <= 0 {
        log.Fatal("set TELEGRAM_API_ID to a positive integer")
    }
    apiHash := os.Getenv("TELEGRAM_API_HASH")
    token := os.Getenv("TELEGRAM_BOT_TOKEN")
    target := os.Getenv("TELEGRAM_TARGET")
    if apiHash == "" || token == "" || target == "" {
        log.Fatal("set TELEGRAM_API_HASH, TELEGRAM_BOT_TOKEN and TELEGRAM_TARGET")
    }

    ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
    defer cancel()
    client, err := telegram.Open(ctx, telegram.Options{
        APIID: int32(apiID), APIHash: apiHash,
        AuthFile: "session.bin",
        TransferWorkers: 4,
    })
    if err != nil { log.Fatal(err) }
    defer client.Close()

    if !client.Authorized() {
        if _, err := client.SignInBot(token); err != nil { log.Fatal(err) }
    }
    if err := client.SendText(target, "Hello from gaespagram!"); err != nil {
        log.Fatal(err)
    }
    fmt.Println("Message sent")
}
```

This talks to the **MTProto API**, not Telegram's HTTP Bot API. Methods are called directly on `client`.
High-level methods return readable package-owned Go values and keep Telegram's complete response in `Raw`. The convenience fields cover common use; `Raw` preserves media, flags, nested objects, future fields, and the original constructor without loss. Collections use `ListResult[T]`, which has `Items` and the complete response in `Raw`.

```go
contacts, err := client.GetContacts()
if err != nil { return err }
for _, user := range contacts.Items {
    fmt.Println(user.ID, user.FirstName)
}
// Full contacts response, including fields outside User:
fmt.Printf("Telegram response: %T\n", contacts.Raw)
```

For example, messages expose common fields directly while retaining each full message constructor and the full page response:

```go
me, err := client.GetMe()
if err != nil { return err }
fmt.Printf("%s (@%s)\n", me.FirstName, me.Username)

page, err := client.GetHistory(telegram.Username("@example"), telegram.HistoryOptions{Limit: 20})
if err != nil { return err }
for _, message := range page.Items {
    fmt.Println(message.ID, message.Text)
}
```

Message sending methods return the resulting message data when Telegram includes it in the response. `Message` includes IDs, text, sender and peer IDs, edit time, views, forwards, album grouping, and formatting entities; media messages set `HasMedia`. The `Raw` field keeps the full response, including message media, replies, markup, reactions, and fields that have no convenience field yet.

```go
sent, err := client.SendMessage(telegram.Username("@example"), "Hello **there**")
if err != nil { return err }
if sent.HasMessage {
    fmt.Printf("message %d from %d: %s\n", sent.Message.ID, sent.Message.FromID, sent.Message.Text)
    fmt.Printf("full message constructor: %T\n", sent.Message.Raw)
    for _, entity := range sent.Message.Entities {
        fmt.Printf("format %s at %d for %d chars\n", entity.Type, entity.Offset, entity.Length)
    }
}
```

Telegram may return only an acknowledgement for some methods, so `HasMessage` is false when the response contains no message object; `sent.Raw` still contains the complete acknowledgement. Methods that send multiple messages return `[]Message`, with each item's original message in `Raw`.

Mutations that do not create a message or a specific resource return `ActionResult`. It reports success, message IDs, and update counts, and exposes the complete response through `Raw` (or `RawUpdates` / `RawAffected` for typed access). Delete responses expose `Pts` and `PtsCount`; `PtsCount` is Telegram's update-state count, not a deleted-message count.

## Authentication and sessions

- `SignInBot(token)` signs in a bot. `Authorized()` reports whether the client has an authorized session.
- For a user account, call `SendCode(phone)`, inspect the returned `telegram.SentCode`, and pass the phone code hash and received code to `SignIn(phone, hash, code)`. If Telegram requires two-step verification, use `CheckPassword(password)`. Account signup and email verification have separate methods.
- `AuthFile` persists the authorization key and salt. An existing session is loaded and checked by `Open`; a restored state selects its saved test or production DC. The file contains sensitive key material in plaintext: restrict its permissions and keep it out of source control. `LogOut(ctx)` removes the configured auth file.
- `GetActiveSessions()`, `TerminateSession(hash)`, and `TerminateAllOtherSessions()` manage account authorizations. Revoking other sessions is destructive.

`Options.Test` selects Telegram's test network for a new session. `Options.DC` defaults to 2. `Options.RequestTimeout` defaults to 30 seconds for short, context-free high-level methods. For long-running operations, use methods that accept a context; cancellation stops waiting and cannot undo an operation already received by Telegram.

## Messages and chats

The following examples assume an open, authenticated `client` and handle errors at the call site.

```go
// Send text with optional message settings.
err := client.SendText("@example", "Hello!", telegram.MessageOptions{
    DisableLinkPreview: true,
})
if err != nil { return err }

// Read a page into lightweight summaries.
messages, err := client.GetHistorySummaries("@example", telegram.HistoryOptions{Limit: 20})
if err != nil { return err }
for _, message := range messages {
    fmt.Printf("%d: %s\n", message.ID, message.Text)
}

// Other common calls.
if err := client.EditText("@example", messageID, "Updated text"); err != nil { return err }
if _, err := client.React("@example", messageID, "👍"); err != nil { return err }
if err := client.DeleteMessage("@example", messageID, true); err != nil { return err }
```

Targets can be usernames, numeric IDs, or resolved TL peers. `telegram.Username(name)`, `telegram.PeerID(id)`, and `telegram.InputPeer(peer)` make the intended form explicit. User and channel numeric IDs require an access hash previously learned by the client, for example via a username lookup or a received entity; an unknown ID returns `telegram.ErrPeerNotCached`. Basic group IDs can be represented directly. See [telegram/peers.go](telegram/peers.go) for resolution rules.

The context-free convenience methods return package-owned Go values. Use their `Context` variants when you need caller-controlled cancellation or access to the full generated TL result. `Client.Invoke` remains the direct entry point for raw MTProto requests.

## Files and transfer workers

```go
// A convenience method opens the file and determines its size.
_, err := client.SendDocumentFile("@example", "./report.pdf", "Latest report")
if err != nil { return err }

// Use an explicit context for a potentially long upload.
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
defer cancel()
_, err = client.SendDocumentFileContext(ctx, "@example", "./archive.zip", "Archive")
if err != nil { return err }
```

`SendPhotoFile` and `SendPhotoFileContext` provide the corresponding photo helpers. `SendDocument`, `SendPhoto`, `SendVideo`, `SendAudio`, and `SendVoice` accept an `io.Reader` and declared size. `UploadFile` and `DownloadFile` are lower-level streaming operations; `DownloadFile` takes a TL file location obtained from the document or photo metadata. The library does not transcode media.

Set `Options.TransferWorkers` when opening the client. It defaults to **4**, accepts **1–32**, and controls concurrent file-part requests for uploads and downloads. Uploads read sequentially and use a bounded set of reusable buffers. Downloads also reuse per-worker part buffers and receive storage for direct file responses. File-part flood waits are retried until they succeed or the context ends. Use a deadline appropriate for the transfer. More workers can increase throughput and working memory, and Telegram may rate-limit requests.

## Updates and handlers

Choose **one** consumer for a client's updates: `Updates()`, `RunHandlers`, or `StartUpdateSync`. The handler registry runs callbacks synchronously, so a slow callback delays the consumer.

```go
handlers := telegram.NewUpdateHandlers()
handlers.AddUpdateHandler(func(ctx context.Context, update schema.TUpdate) {
    fmt.Printf("received %T\n", update)
})
// Blocks until the context is canceled or the update stream closes.
if err := client.RunHandlers(ctx, handlers); err != nil && !errors.Is(err, context.Canceled) {
    return err
}
```

Import `github.com/IMXD20/gaespagram/schema` for the update type and `errors` for cancellation handling. For checkpointed processing, use `StartUpdateSync(ctx, initialState)` and save each event's state **after** durable handling, then call `event.Ack()`. Use `SaveUpdateState` and `LoadUpdateState` to persist and restore the checkpoint. An interrupted handler may receive an event again; gap events require application attention. See [telegram/updates.go](telegram/updates.go) and [telegram/update_store.go](telegram/update_store.go).

## API overview

| Area | Examples |
|---|---|
| Messages | `SendText`, `SendMessage`, `EditText`, `DeleteMessages`, `ForwardMessages`, `GetHistorySummaries` |
| Media and files | `SendPhotoFile`, `SendDocumentFile`, `SendVideo`, `UploadFile`, `DownloadFile` |
| Chats and members | `GetDialogs`, `GetChat`, `JoinChat`, `LeaveChat`, `GetChatMembers`, `BanChatMember` |
| Polls and reactions | `SendPoll`, `VotePoll`, `React`, `ClearReaction` |
| Bots and inline | `AnswerCallbackQuery`, `InlineResults`, `SendInlineBotResult`, `AnswerInlineQuery` |
| Stories | `GetStories`, `GetChatActiveStories`, `PostStory`, `EditStory`, `DeleteStories` |
| Sessions | `GetActiveSessions`, `TerminateSession`, `TerminateAllOtherSessions` |
| Raw API | `Invoke(ctx, request)` with generated `schema.F...` requests |

Some advanced operations still use generated TL objects. Method availability also depends on the account type and Telegram permissions. Browse the [live API documentation](https://gaespagram-api-docs.comharp.workers.dev), the [client source](telegram/), or run the [local docs site](docs-site/) for the catalog of high-level methods:

```sh
cd docs-site
bun install
bun run dev
```

## Raw MTProto and TL schema

The [`schema`](schema/) package contains generated constructors (`C...`), request methods (`F...`), and TL sum types (`T...`) for Telegram layer 237. Invoke a generated request directly:

```go
result, err := client.Invoke(ctx, &schema.FHelpGetConfig{})
if err != nil { return err }
config, ok := result.(*schema.CConfig)
if !ok { return fmt.Errorf("unexpected config result %T", result) }
fmt.Println(config.ThisDc)
```

The [`tl`](tl/) package encodes and decodes wire types; decoded `bytes` can refer to the input buffer, so keep it unchanged while those fields are in use. The [`mtproto`](mtproto/) package provides lower-level sessions and transport. The checked-in TL definitions under [schema/definitions](schema/definitions/) include their upstream notices.

To regenerate after changing the definitions:

```sh
go generate ./schema
go test ./...
```

The generator supports the checked-in Telegram schema syntax; it is not a general parser for every possible TL dialect. A large generated schema does not mean every type appears in every binary: Go's linker removes unreachable code, although importing and using functionality can increase size.

## Benchmarks

The following are live Telegram transfers measured on **25 December 2026** with the current transfer implementation. Each worker count was tested once on the same GitHub Codespace: 4 vCPUs, AMD EPYC 7763, 16 GiB RAM, Linux/amd64, Go 1.27.1. Each run uploaded 500 MiB (524,288,000 bytes) and downloaded that same file with SHA-256 verification. The upload input was generated in memory; downloads were hashed rather than written to disk. Results include network and Telegram rate-limit effects and can vary considerably.

![Upload and download throughput and RAM traces for four and eight workers](benchmarks/transfer-comparison.png)

| Workers | Upload time | Upload speed | Upload peak RSS | Upload allocation | Download time | Download speed | Download peak RSS | Download allocation |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 4 | 29.25 s | 17.10 MiB/s | 19.36 MiB | 9.57 MiB | 28.11 s | 17.79 MiB/s | 20.62 MiB | 6.98 MiB |
| 8 | 26.02 s | 19.22 MiB/s | 24.07 MiB | 13.51 MiB | 27.98 s | 17.87 MiB/s | 25.18 MiB | 9.08 MiB |

The sampled RSS is the **whole process's resident memory**, including the Go runtime, not just library buffers. The download follows the upload in the same process, so its starting RSS can include retained memory. Peaks are the highest 250 ms samples, not exact instantaneous maxima. Cumulative allocation counts all Go allocations throughout a phase, including memory later freed; it is **not** peak RAM. These runs do not establish a guaranteed memory ceiling or prove that 8 workers is always faster.

An earlier 4-worker run allocated 512.18 MiB cumulatively during download; the current run allocated 6.98 MiB, a 98.6% reduction. Peak RSS was 20.59 MiB previously and 20.62 MiB in the current run, so this measurement does not show a meaningful reduction in whole-process peak RAM. Raw samples: [4 workers](benchmarks/transfer-memory.log), [8 workers](benchmarks/transfer-memory-8.log). Regenerate the graph with `python benchmarks/plot.py` after installing the optional Pillow package.

### Local microbenchmarks

These single-run Go microbenchmarks were measured on the same Codespace, separately from the network transfers. They characterize the specific operations in the test, not end-to-end message throughput.

| Benchmark | Work per operation | Time | Allocation |
|---|---|---:|---:|
| `BenchmarkRequestCodec` | Encode and decode one small `messages.getMessagesViews` request | 370.1 ns/op | 248 B/op, 8 allocs/op |
| `BenchmarkSeal` | Construct and encrypt an MTProto packet with a 64-byte body | 2,307 ns/op | 704 B/op, 4 allocs/op |
| `BenchmarkDownloadPacket/allocate` | Read, decode and copy a 512 KiB framed file response with a fresh packet buffer | 110,870 ns/op | 532,597 B/op, 4 allocs/op |
| `BenchmarkDownloadPacket/reuse` | Same operation with a reusable packet buffer | 30,727 ns/op | 120 B/op, 3 allocs/op |

`BenchmarkDownloadPacket` uses an in-memory framed response and does not include encryption, networking or the complete download. `BenchmarkSeal` calls the standalone packet function; the active session's reusable send buffer is a separate path. Run these again with `go test ./schema ./mtproto -run '^$' -bench 'BenchmarkRequestCodec|BenchmarkSeal|BenchmarkDownloadPacket' -benchmem`.

### Reproduce the transfer test

`cmd/transferbench` sends a zero-filled document to a **private user chat**, downloads the same document, verifies SHA-256, and prints transfer metrics plus Linux RSS samples every 250 ms. It creates a fresh in-memory authorization each run. The target must already be allowed to receive messages from the bot. This test sends a real message and consumes network bandwidth.

From a Linux machine with the checkout and Go installed:

```bash
# Read secrets without echoing them or placing their values in shell history.
read -rs -p 'Bot token: ' BOT_TOKEN; echo
read -rs -p 'API hash: ' API_HASH; echo
read -r -p 'API ID: ' API_ID
read -r -p 'Recipient user ID: ' CHAT_ID
printf '%s\n%s\n' "$BOT_TOKEN" "$API_HASH" | \
  go run ./cmd/transferbench -api-id "$API_ID" -chat "$CHAT_ID" -workers 4 -size-mib 500 > transfer-4.log
printf '%s\n%s\n' "$BOT_TOKEN" "$API_HASH" | \
  go run ./cmd/transferbench -api-id "$API_ID" -chat "$CHAT_ID" -workers 8 -size-mib 500 > transfer-8.log
unset BOT_TOKEN API_HASH
```

Run tests sequentially for an easier comparison. Each log contains `PHASE`, `SAMPLE`, and `RESULT` lines; no credentials are written to the log. RSS collection uses `/proc/self/status`; on other operating systems it reports zero. Each result is one run, not a statistical performance guarantee.

## Development

```sh
go test ./...
go test -race ./mtproto ./telegram  # requires a working C compiler and cgo
go test ./schema ./mtproto -run '^$' -bench . -benchmem
go generate ./schema
```

For opt-in test-DC integration tests, set `GAESPAGRAM_LIVE_TEST=1` and run `go test ./telegram ./mtproto -run TestLive -v`. Successful login tests require credentials for an account you control. See the test files for their exact prerequisites.

## Attribution

The generated schema definitions are derived from [PyroTGFork](https://github.com/TelegramPlayground/PyroTGFork); their notices and licenses are included in [schema/definitions](schema/definitions/).
