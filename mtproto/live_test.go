package mtproto

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/IMXD20/gaespagram/schema"
)

func TestLivePing(t *testing.T) {
	if os.Getenv("GAESPAGRAM_LIVE_TEST") != "1" {
		t.Skip("set GAESPAGRAM_LIVE_TEST=1 to test Telegram test DC")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	session, err := Dial(ctx, Options{DC: 2, Test: true})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	value, err := session.Invoke(ctx, &schema.FPing{PingId: 0x12345678})
	if err != nil {
		t.Fatal(err)
	}
	pong, ok := value.(*schema.CPong)
	if !ok || pong.PingId != 0x12345678 {
		t.Fatalf("unexpected pong %#v", value)
	}
	state := session.Auth()
	if state.Key == ([256]byte{}) {
		t.Fatal("empty auth key")
	}
	t.Logf("encrypted ping succeeded with test DC 2")

	// Telegram Desktop publishes 17349 for testing only.
	configRequest := &schema.FInvokeWithLayer{Layer: 237, Query: &schema.FInitConnection{
		ApiId: 17349, DeviceModel: "gaespagram test", SystemVersion: "Go", AppVersion: "0.1",
		SystemLangCode: "en", LangCode: "en", Query: &schema.FHelpGetConfig{},
	}}
	config, err := session.Invoke(ctx, configRequest)
	if err != nil {
		t.Fatalf("help.getConfig: %v", err)
	}
	got, ok := config.(*schema.CConfig)
	if !ok || !got.TestMode || got.ThisDc != 2 || len(got.DcOptions) == 0 {
		t.Fatalf("unexpected config %#v", config)
	}
	t.Logf("help.getConfig succeeded with %d DC options", len(got.DcOptions))

	var wg sync.WaitGroup
	failures := make(chan error, 8)
	for i := int64(1); i <= 8; i++ {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			result, err := session.Invoke(ctx, &schema.FPing{PingId: id})
			if err != nil {
				failures <- err
				return
			}
			pong, ok := result.(*schema.CPong)
			if !ok || pong.PingId != id {
				failures <- fmt.Errorf("unexpected concurrent result %#v", result)
			}
		}(i)
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Error(err)
	}
	if t.Failed() {
		return
	}
	t.Log("concurrent pings succeeded")
	session.Close()
	statePath := filepath.Join(t.TempDir(), "auth.bin")
	if err = SaveAuthState(statePath, state); err != nil {
		t.Fatal(err)
	}
	state, err = LoadAuthState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	state.Salt ^= 1 // A stale salt must be corrected by bad_server_salt.
	resumed, err := Dial(ctx, Options{DC: 2, Test: true, Auth: &state})
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Close()
	value, err = resumed.Invoke(ctx, &schema.FPing{PingId: 0x11223344})
	if err != nil {
		t.Fatal(err)
	}
	pong, ok = value.(*schema.CPong)
	if !ok || pong.PingId != 0x11223344 {
		t.Fatalf("unexpected resumed pong %#v", value)
	}
	if resumed.Auth().Salt == state.Salt {
		t.Fatal("stale salt was not corrected")
	}
	t.Logf("reused authorization key and corrected stale salt successfully")
}
