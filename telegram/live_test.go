package telegram

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/IMXD20/gaespagram/schema"
)

func TestLiveClient(t *testing.T) {
	if os.Getenv("GAESPAGRAM_LIVE_TEST") != "1" {
		t.Skip("set GAESPAGRAM_LIVE_TEST=1 for Telegram test DC")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c, err := Open(ctx, Options{APIID: 17349, APIHash: "344583e45741c457fe1862106095a5eb", DC: 2, Test: true})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	result, err := c.Invoke(ctx, &schema.FHelpGetConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := result.(*schema.CConfig); !ok {
		t.Fatalf("config: %T", result)
	}
	c.mu.Lock()
	initial := c.session
	c.mu.Unlock()
	if err = c.migrate(ctx, initial, 1); err != nil {
		t.Fatalf("migrate to test DC 1: %v", err)
	}
	result, err = c.Invoke(ctx, &schema.FHelpGetConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if result.(*schema.CConfig).ThisDc != 1 {
		t.Fatalf("migration reached DC %d", result.(*schema.CConfig).ThisDc)
	}
	c.mu.Lock()
	original := c.session
	c.mu.Unlock()
	original.Close()
	deadline := time.After(20 * time.Second)
	for {
		c.mu.Lock()
		current := c.session
		c.mu.Unlock()
		if current != original && alive(current) {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-deadline:
			t.Fatal("client did not reconnect")
		case <-time.After(20 * time.Millisecond):
		}
	}
	result, err = c.Invoke(ctx, &schema.FPing{PingId: 998})
	if err != nil {
		t.Fatal(err)
	}
	if result.(*schema.CPong).PingId != 998 {
		t.Fatal("wrong pong after reconnect")
	}
	_, err = c.SignInBotContext(ctx, "invalid-token-for-integration-test")
	var rpc *schema.RPCError
	if !errors.As(err, &rpc) {
		t.Fatalf("expected login rejection, got %v", err)
	}
	if c.Authorized() {
		t.Fatal("invalid bot token was authorized")
	}
	state := c.Auth()
	if err = c.Close(); err != nil {
		t.Fatal(err)
	}
	// The saved state must restore both the migrated DC and test network even
	// when neither is separately specified in Options.
	restored, err := Open(ctx, Options{APIID: 17349, Auth: &state})
	if err != nil {
		t.Fatalf("restore in-memory test session: %v", err)
	}
	defer restored.Close()
	result, err = restored.Invoke(ctx, &schema.FHelpGetConfig{})
	if err != nil {
		t.Fatal(err)
	}
	config, ok := result.(*schema.CConfig)
	if !ok || config.ThisDc != 1 || !config.TestMode {
		t.Fatalf("restored wrong test DC: %#v", result)
	}
	t.Logf("live config, DC migration, reconnect, restored test session, ping, and rejected bot login succeeded")
}

// TestLiveBotLogin uses a caller-owned bot token from a local file. It creates
// and then logs out its own test-DC session without sending messages.
func TestLiveBotLogin(t *testing.T) {
	if os.Getenv("GAESPAGRAM_LIVE_TEST") != "1" {
		t.Skip("set GAESPAGRAM_LIVE_TEST=1")
	}
	path := os.Getenv("GAESPAGRAM_TEST_BOT_TOKEN_FILE")
	if path == "" {
		t.Skip("set GAESPAGRAM_TEST_BOT_TOKEN_FILE to a test-DC bot token file")
	}
	tokenBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimSpace(string(tokenBytes))
	if token == "" {
		t.Fatal("bot token file is empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	authPath := filepath.Join(t.TempDir(), "auth.bin")
	opts := Options{APIID: 17349, APIHash: "344583e45741c457fe1862106095a5eb", DC: 2, Test: true, AuthFile: authPath}
	client, err := Open(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.SignInBotContext(ctx, token)
	if err != nil {
		client.Close()
		t.Fatal(err)
	}
	if _, ok := result.(*schema.CAuthAuthorization); !ok || !client.Authorized() {
		client.Close()
		t.Fatalf("unexpected authorization result %T", result)
	}
	stream, err := client.StartUpdateSync(ctx, nil)
	if err != nil {
		client.Close()
		t.Fatal(err)
	}
	var checkpoint UpdateState
	select {
	case event := <-stream.Events():
		if event.Err != nil {
			t.Fatal(event.Err)
		}
		checkpoint = event.State
		event.Ack()
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	stream.Close()
	if err = client.Close(); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		restored.LogOut(cleanupCtx)
		restored.Close()
	}()
	if !restored.Authorized() {
		t.Fatal("restored session is not authorized")
	}
	stream, err = restored.StartUpdateSync(ctx, &checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	select {
	case event := <-stream.Events():
		if event.Err != nil {
			t.Fatal(event.Err)
		}
		event.Ack()
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	t.Log("bot authorization, restored session, update state and difference succeeded")
}
