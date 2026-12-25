export const REPO_URL = 'https://github.com/IMXD20/gaespagram';
export const MODULE_PATH = 'github.com/IMXD20/gaespagram';
export const INSTALL_CMD = 'go get github.com/IMXD20/gaespagram/telegram';

export const CATEGORY_SUMMARIES: Record<string, string> = {
  'Core & targets': 'Resolve usernames, numeric peers, dialogs, chats, and your own account.',
  'Authentication & sessions': 'Sign in as a bot or user, handle 2FA, and manage active authorizations.',
  'Messages & history': 'Send, edit, forward, pin, delete, and paginate message history.',
  'Media & file transfer': 'Stream documents, photos, video, audio, voice notes, albums, and stickers.',
  'Chats & groups': 'Create groups and channels, edit titles/metadata, and manage forum topics.',
  'Membership & moderation': 'Query participants, ban, mute, promote admins, and inspect recent actions.',
  Invites: 'Create, export, revoke, inspect, and join chats via invite links.',
  'Contacts & profiles': 'Manage contacts, blocks, birthdate, profile bio, username, and online status.',
  'Polls & reactions': 'Send polls, cast votes, and set or clear message emoji reactions.',
  'Search & discussion': 'Search messages globally or per chat, and read channel discussion threads.',
  'Inline bots': 'Query inline bots, answer callbacks, inline queries, and Web App requests.',
  Stories: 'Check posting limits, post, edit, forward, archive, read, and delete stories.',
  'Other convenience': 'Send locations, contact cards, and animated dice messages.',
};

export const QUICKSTART_SNIPPET = `ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
defer cancel()

client, err := telegram.Open(ctx, telegram.Options{
    APIID:           apiID,
    APIHash:         apiHash,
    AuthFile:        "session.bin",
    TransferWorkers: 4,
})
if err != nil {
    return err
}
defer client.Close()

if !client.Authorized() {
    if _, err := client.SignInBot(token); err != nil {
        return err
    }
}

return client.SendText(telegram.Username("@example"), "Hello from gaespagram!")`;

export const LOCAL_INSTALL_CMD = `go mod init example.com/myapp
go mod edit -require=github.com/IMXD20/gaespagram@v0.0.0 -replace=github.com/IMXD20/gaespagram=../gaespagram
go mod tidy`;

export const PRIVATE_INSTALL_CMD = `GOPRIVATE=github.com/IMXD20/gaespagram go get github.com/IMXD20/gaespagram/telegram`;

export const BOT_FULL_EXAMPLE = `package main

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
        APIID:           int32(apiID),
        APIHash:         apiHash,
        AuthFile:        "session.bin",
        TransferWorkers: 4,
    })
    if err != nil {
        log.Fatal(err)
    }
    defer client.Close()

    if !client.Authorized() {
        if _, err := client.SignInBot(token); err != nil {
            log.Fatal(err)
        }
    }
    if err := client.SendText(target, "Hello from gaespagram!"); err != nil {
        log.Fatal(err)
    }
    fmt.Println("Message sent")
}`;

export const USER_AUTH_EXAMPLE = `sent, err := client.SendCode("+15551234567")
if err != nil {
    return err
}

// Prompt the user for the verification code delivered by Telegram.
result, err := client.SignIn("+15551234567", sent.PhoneCodeHash, code)
if err != nil {
    return err
}

// If two-step verification is enabled, complete login with CheckPassword.
// You can retrieve the hint with client.GetPasswordHint().
if hint, err := client.GetPasswordHint(); err == nil && hint != nil {
    fmt.Println("Password hint:", *hint)
}
result, err = client.CheckPassword(password)
if err != nil {
    return err
}
_ = result`;

export type OptionRow = {
  field: string;
  type: string;
  defaultVal: string;
  description: string;
};

export const CLIENT_OPTIONS: OptionRow[] = [
  {
    field: 'APIID',
    type: 'int32',
    defaultVal: 'Required',
    description: 'Telegram application API ID from my.telegram.org. Must be greater than zero.',
  },
  {
    field: 'APIHash',
    type: 'string',
    defaultVal: '""',
    description: 'Telegram application API hash. Required for account login flows.',
  },
  {
    field: 'DC',
    type: 'int',
    defaultVal: '2',
    description: 'Initial data center. When Auth is provided, Auth.DC takes precedence if positive.',
  },
  {
    field: 'Test',
    type: 'bool',
    defaultVal: 'false',
    description: 'Selects Telegram test network for new sessions. Restored sessions keep their saved network.',
  },
  {
    field: 'Auth',
    type: '*mtproto.AuthState',
    defaultVal: 'nil',
    description: 'In-memory authorization state. When supplied, its Test setting selects the network.',
  },
  {
    field: 'AuthFile',
    type: 'string',
    defaultVal: '""',
    description: 'Path used to persist the authorization key and salt. Stored in plaintext—restrict file permissions.',
  },
  {
    field: 'Addresses',
    type: 'map[int]string',
    defaultVal: 'nil',
    description: 'Optional DC ID to host:port address overrides.',
  },
  {
    field: 'DeviceModel',
    type: 'string',
    defaultVal: '"gaespagram"',
    description: 'Client device model sent during session initialization.',
  },
  {
    field: 'SystemVersion',
    type: 'string',
    defaultVal: 'runtime.GOOS',
    description: 'Operating system identifier reported to Telegram.',
  },
  {
    field: 'AppVersion',
    type: 'string',
    defaultVal: '"0.1"',
    description: 'Application version string reported to Telegram.',
  },
  {
    field: 'LangCode',
    type: 'string',
    defaultVal: '"en"',
    description: 'Language code reported to Telegram.',
  },
  {
    field: 'PingInterval',
    type: 'time.Duration',
    defaultVal: 'Library default',
    description: 'Interval between keepalive pings on the active connection.',
  },
  {
    field: 'PingTimeout',
    type: 'time.Duration',
    defaultVal: 'Library default',
    description: 'Maximum time to wait for a keepalive pong response.',
  },
  {
    field: 'RequestTimeout',
    type: 'time.Duration',
    defaultVal: '30s',
    description: 'Timeout applied to short, context-free high-level methods. Must not be negative.',
  },
  {
    field: 'TransferWorkers',
    type: 'int',
    defaultVal: '4 (max 32)',
    description: 'Concurrent file-part requests for uploads and downloads. Accepts 1–32.',
  },
];

export type CodeExample = {
  id: string;
  title: string;
  category: string;
  summary: string;
  note?: string;
  imports?: string;
  code: string;
  sampleOutput?: string;
  relatedMethods: string[];
};

export const CODE_EXAMPLES: CodeExample[] = [
  {
    id: 'messages-and-history',
    title: 'Send messages & read history',
    category: 'Messages',
    summary:
      'Use package-owned Go types to send text with options, read lightweight history summaries, edit, react, and delete.',
    code: `// Send text with optional message settings.
err := client.SendText("@example", "Hello!", telegram.MessageOptions{
    DisableLinkPreview: true,
})
if err != nil {
    return err
}

// Read a page into package-owned Message values.
page, err := client.GetHistory(telegram.Username("@example"), telegram.HistoryOptions{Limit: 20})
if err != nil {
    return err
}
for _, message := range page.Items {
    fmt.Println(message.ID, message.Text)
}

// Or fetch lightweight summaries.
summaries, err := client.GetHistorySummaries("@example", telegram.HistoryOptions{Limit: 20})
if err != nil {
    return err
}
for _, item := range summaries {
    fmt.Printf("%d: %s\\n", item.ID, item.Text)
}

// Edit, react, and delete.
if err := client.EditText("@example", messageID, "Updated text"); err != nil {
    return err
}
if _, err := client.React("@example", messageID, "👍"); err != nil {
    return err
}
if err := client.DeleteMessage("@example", messageID, true); err != nil {
    return err
}`,
    relatedMethods: [
      'SendText',
      'SendMessage',
      'GetHistory',
      'GetHistorySummaries',
      'EditText',
      'React',
      'DeleteMessage',
    ],
  },
  {
    id: 'streaming-files',
    title: 'Upload & download large files with progress',
    category: 'Files & Media',
    summary:
      'Use UploadFile and DownloadFile with a context.Context and an optional TransferProgressCallback. The callback receives TransferProgress{Transferred, Total}, where Total is 0 when the download size is unknown.',
    note: 'Set Options.TransferWorkers (1–32, default 4) when calling telegram.Open. Uploads read sequentially with bounded reusable buffers; file-part flood waits retry until success or context cancellation.',
    code: `ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
defer cancel()

const mib = 1 << 20
var printProgress telegram.TransferProgressCallback = func(p telegram.TransferProgress) {
    if p.Total > 0 {
        fmt.Printf("%.1f / %.1f MiB (%.0f%%)\\n",
            float64(p.Transferred)/mib,
            float64(p.Total)/mib,
            float64(p.Transferred)*100/float64(p.Total),
        )
        return
    }
    fmt.Printf("%.1f MiB / unknown\\n", float64(p.Transferred)/mib)
}

// Upload a file with progress reporting (Total is known).
source, err := os.Open("./archive.bin")
if err != nil {
    return err
}
defer source.Close()

info, err := source.Stat()
if err != nil {
    return err
}

inputFile, err := client.UploadFile(ctx, source, info.Size(), filepath.Base(source.Name()), printProgress)
if err != nil {
    return err
}
fmt.Printf("Uploaded %s (%d bytes; input file %T)\n", inputFile.Name, inputFile.Size, inputFile.Raw)

// Download a file with progress reporting (Total is 0 if size is unknown).
destination, err := os.Create("./downloaded.bin")
if err != nil {
    return err
}
defer destination.Close()

if _, err := client.DownloadFile(ctx, destination, location, printProgress); err != nil {
    return err
}`,
    sampleOutput: `# UploadFile (total known)
125.0 / 500.0 MiB (25%)
250.0 / 500.0 MiB (50%)
375.0 / 500.0 MiB (75%)
500.0 / 500.0 MiB (100%)

# DownloadFile (total unknown)
125.0 MiB / unknown
250.0 MiB / unknown
375.0 MiB / unknown
500.0 MiB / unknown`,
    relatedMethods: [
      'SendDocumentFile',
      'SendPhotoFile',
      'SendDocument',
      'SendPhoto',
      'SendVideo',
      'SendAudio',
      'SendVoice',
    ],
  },
  {
    id: 'update-handlers',
    title: 'Handle real-time updates',
    category: 'Updates',
    summary:
      'Register synchronous callbacks on UpdateHandlers and block with RunHandlers until the context is canceled or the stream closes.',
    note: 'Choose only one update consumer per client: Updates(), RunHandlers, or StartUpdateSync. Slow callbacks block subsequent updates.',
    imports: 'errors, fmt, github.com/IMXD20/gaespagram/schema',
    code: `handlers := telegram.NewUpdateHandlers()
handlers.AddUpdateHandler(func(ctx context.Context, update schema.TUpdate) {
    fmt.Printf("received %T\\n", update)
})

// Blocks until ctx is canceled or the update stream closes.
if err := client.RunHandlers(ctx, handlers); err != nil && !errors.Is(err, context.Canceled) {
    return err
}`,
    relatedMethods: ['GetDialogs', 'GetMe'],
  },
  {
    id: 'checkpointed-sync',
    title: 'Checkpointed update sync',
    category: 'Updates',
    summary:
      'Load the last durable checkpoint, start StartUpdateSync, persist each event state after handling it durably, and acknowledge the event.',
    note: 'An interrupted handler may observe an event again after restart. Check gap events in your application logic.',
    code: `var initial *telegram.UpdateState
if saved, err := telegram.LoadUpdateState("updates.json"); err == nil {
    initial = &saved
}

stream, err := client.StartUpdateSync(ctx, initial)
if err != nil {
    return err
}
defer stream.Close()

for event := range stream.Events() {
    // Handle event durably before saving its checkpoint.
    if err := processEvent(event); err != nil {
        return err
    }
    if err := telegram.SaveUpdateState("updates.json", event.State); err != nil {
        return err
    }
    event.Ack()
}
return stream.Err()`,
    relatedMethods: ['GetHistory', 'GetMessages'],
  },
  {
    id: 'raw-mtproto',
    title: 'Invoke raw MTProto layer 237 requests',
    category: 'Raw TL',
    summary:
      'When a Telegram method has no high-level wrapper yet, invoke generated schema.F... requests directly via Client.Invoke.',
    imports: 'fmt, github.com/IMXD20/gaespagram/schema',
    code: `result, err := client.Invoke(ctx, &schema.FHelpGetConfig{})
if err != nil {
    return err
}

config, ok := result.(*schema.CConfig)
if !ok {
    return fmt.Errorf("unexpected config result %T", result)
}

fmt.Println("Connected to DC:", config.ThisDc)`,
    relatedMethods: ['ResolvePeer', 'GetMe'],
  },
  {
    id: 'polls-and-reactions',
    title: 'Polls, voting & reactions',
    category: 'Interactive',
    summary:
      'Send a poll, cast votes by option index, and set or clear emoji reactions on any accessible message.',
    code: `// Send a poll to a chat or channel.
_, err := client.SendPoll("@example", "Next release priority?", []string{
    "Streaming API",
    "More examples",
    "Schema docs",
})
if err != nil {
    return err
}

// Vote for the first option (zero-indexed).
if _, err := client.VotePoll("@example", pollMessageID, 0); err != nil {
    return err
}

// React to a message, then clear the reaction.
if _, err := client.React("@example", messageID, "🔥"); err != nil {
    return err
}
if _, err := client.ClearReaction("@example", messageID); err != nil {
    return err
}`,
    relatedMethods: ['SendPoll', 'VotePoll', 'React', 'ClearReaction', 'SetReaction'],
  },
  {
    id: 'sessions-and-logout',
    title: 'Inspect & manage active sessions',
    category: 'Auth & Sessions',
    summary:
      'Audit authorized devices on the account, revoke a single session by hash, or log out and remove the configured AuthFile.',
    note: 'TerminateAllOtherSessions is destructive and disconnects every other authorized client on the account.',
    code: `sessions, err := client.GetActiveSessions()
if err != nil {
    return err
}

for _, s := range sessions {
    fmt.Printf("session=%d app=%s device=%s\\n", s.Hash, s.AppName, s.DeviceModel)
}

// Revoke a specific session by hash.
if err := client.TerminateSession(targetHash); err != nil {
    return err
}

// Or log out the current client (removes AuthFile if configured).
if _, err := client.LogOut(ctx); err != nil {
    return err
}`,
    relatedMethods: [
      'GetActiveSessions',
      'TerminateSession',
      'TerminateAllOtherSessions',
      'SignInBot',
      'SendCode',
      'SignIn',
      'CheckPassword',
    ],
  },
  {
    id: 'targets-and-peers',
    title: 'Explicit peer targeting',
    category: 'Targets',
    summary:
      'Pass strings, numeric IDs, or resolved TL peers—or wrap them with Username, PeerID, and InputPeer to make intent explicit.',
    note: 'User and channel numeric IDs require an access hash previously learned in the current session; unknown IDs return telegram.ErrPeerNotCached.',
    code: `// Resolve and cache a username once ("me" and "self" resolve locally).
peer, err := client.ResolveUsername("@example")
if err != nil {
    return err
}

// Explicit target helpers work across high-level Client methods.
me, err := client.GetMe()
if err != nil {
    return err
}
fmt.Printf("Signed in as %s (@%s)\\n", me.FirstName, me.Username)

// Target by username, Bot API numeric ID (positive user, -chatID basic group,
// -1000000000000-channelID for channels/supergroups), or raw input peer.
_ = client.SendText(telegram.Username("@example"), "By username")
_ = client.SendText(telegram.PeerID(me.ID), "By numeric user ID")
// telegram.InputPeer(rawInputPeer) is also accepted directly.
_ = peer`,
    relatedMethods: ['ResolveUsername', 'ResolvePeer', 'GetMe', 'GetUser', 'GetChat'],
  },
];

export type TransferBenchmark = {
  workers: number;
  uploadTimeSec: number;
  uploadSpeedMiBs: number;
  uploadPeakRSSMiB: number;
  uploadAllocMiB: number;
  downloadTimeSec: number;
  downloadSpeedMiBs: number;
  downloadPeakRSSMiB: number;
  downloadAllocMiB: number;
};

export const TRANSFER_BENCHMARKS: TransferBenchmark[] = [
  {
    workers: 4,
    uploadTimeSec: 29.25,
    uploadSpeedMiBs: 17.1,
    uploadPeakRSSMiB: 19.36,
    uploadAllocMiB: 9.57,
    downloadTimeSec: 28.11,
    downloadSpeedMiBs: 17.79,
    downloadPeakRSSMiB: 20.62,
    downloadAllocMiB: 6.98,
  },
  {
    workers: 8,
    uploadTimeSec: 26.02,
    uploadSpeedMiBs: 19.22,
    uploadPeakRSSMiB: 24.07,
    uploadAllocMiB: 13.51,
    downloadTimeSec: 27.98,
    downloadSpeedMiBs: 17.87,
    downloadPeakRSSMiB: 25.18,
    downloadAllocMiB: 9.08,
  },
];

export type MicroBenchmark = {
  name: string;
  work: string;
  timeNs: string;
  alloc: string;
  note?: string;
};

export const MICRO_BENCHMARKS: MicroBenchmark[] = [
  {
    name: 'BenchmarkRequestCodec',
    work: 'Encode and decode one small messages.getMessagesViews request',
    timeNs: '370.1 ns/op',
    alloc: '248 B/op, 8 allocs/op',
  },
  {
    name: 'BenchmarkSeal',
    work: 'Construct and encrypt an MTProto packet with a 64-byte body',
    timeNs: '2,307 ns/op',
    alloc: '704 B/op, 4 allocs/op',
  },
  {
    name: 'BenchmarkDownloadPacket/allocate',
    work: 'Read, decode, and copy a 512 KiB framed file response with a fresh buffer',
    timeNs: '110,870 ns/op',
    alloc: '532,597 B/op, 4 allocs/op',
  },
  {
    name: 'BenchmarkDownloadPacket/reuse',
    work: 'Same 512 KiB operation with a reusable packet buffer',
    timeNs: '30,727 ns/op',
    alloc: '120 B/op, 3 allocs/op',
    note: '3.6× faster · 99.98% less allocated per op',
  },
];

export const REPO_PACKAGES = [
  {
    name: 'telegram',
    role: 'High-level reconnecting client, auth/sessions, messages, streaming transfers, peer cache, and update sync.',
  },
  {
    name: 'schema',
    role: 'Generated constructors (C...), request methods (F...), and sum types (T...) for Telegram layer 237.',
  },
  {
    name: 'tl',
    role: 'Wire-level TL encoder and decoder. Decoded bytes may alias the input buffer.',
  },
  {
    name: 'mtproto',
    role: 'Low-level encrypted MTProto session, packet framing, and transport.',
  },
  {
    name: 'cmd/tlgen',
    role: 'Code generator producing the checked-in Go schema types from schema/definitions.',
  },
  {
    name: 'cmd/transferbench',
    role: 'Reproducible live Telegram upload/download benchmark with SHA-256 verification and Linux RSS sampling.',
  },
];

export const REPRODUCE_BENCH_CMD = `go test ./schema ./mtproto -run '^$' -bench 'BenchmarkRequestCodec|BenchmarkSeal|BenchmarkDownloadPacket' -benchmem`;
