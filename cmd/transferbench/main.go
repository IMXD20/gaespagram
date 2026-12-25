// Command transferbench measures a live Telegram file round trip.
// It sends one document to the supplied chat. Credentials are read from stdin.
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/IMXD20/gaespagram/schema"
	"github.com/IMXD20/gaespagram/telegram"
)

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func rss() int64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				return 0
			}
			n, _ := strconv.ParseInt(fields[1], 10, 64)
			return n * 1024
		}
	}
	return 0
}

func monitor(done <-chan struct{}, result chan<- int64) {
	start := time.Now()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	var peak int64
	for {
		n := rss()
		if n > peak {
			peak = n
		}
		fmt.Printf("SAMPLE %.3f %.3f\n", time.Since(start).Seconds(), float64(n)/1048576)
		select {
		case <-done:
			result <- peak
			return
		case <-ticker.C:
		}
	}
}

func run() error {
	workers := flag.Int("workers", 4, "parallel transfer workers")
	mebibytes := flag.Int("size-mib", 500, "file size in MiB")
	chat := flag.Int64("chat", 0, "recipient's numeric user ID")
	apiID := flag.Int("api-id", 0, "Telegram application API ID")
	flag.Parse()
	if *chat <= 0 || *apiID <= 0 || *apiID > 1<<31-1 || *mebibytes <= 0 || *mebibytes > 2048 {
		return fmt.Errorf("provide a positive -chat and -api-id, and -size-mib between 1 and 2048")
	}
	// Supply the bot token and API hash as two newline-separated stdin values.
	scanner := bufio.NewScanner(os.Stdin)
	if !scanner.Scan() {
		return fmt.Errorf("read bot token from stdin")
	}
	token := strings.TrimSpace(scanner.Text())
	if !scanner.Scan() {
		return fmt.Errorf("read API hash from stdin")
	}
	apiHash := strings.TrimSpace(scanner.Text())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	client, err := telegram.Open(ctx, telegram.Options{APIID: int32(*apiID), APIHash: apiHash, TransferWorkers: *workers})
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	defer client.Close()
	if _, err := client.SignInBot(token); err != nil {
		return fmt.Errorf("sign in: %w", err)
	}
	resolved, err := client.ResolvePeer(*chat)
	var peer schema.TInputPeer
	if err == nil {
		switch resolved.Type {
		case telegram.ChatPrivate:
			peer = &schema.CInputPeerUser{UserId: resolved.ID, AccessHash: resolved.AccessHash}
		case telegram.ChatGroup:
			peer = &schema.CInputPeerChat{ChatId: resolved.ID}
		case telegram.ChatSupergroup, telegram.ChatChannel:
			peer = &schema.CInputPeerChannel{ChannelId: resolved.ID, AccessHash: resolved.AccessHash}
		}
	}
	if err != nil {
		peer = &schema.CInputPeerUser{UserId: *chat}
	}
	size := int64(*mebibytes) * 1048576
	name := fmt.Sprintf("gaespagram-benchmark-%d-workers.bin", *workers)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	stop, result := make(chan struct{}), make(chan int64, 1)
	fmt.Println("PHASE upload")
	go monitor(stop, result)
	start := time.Now()
	file, err := client.UploadFile(ctx, io.LimitReader(zeroReader{}, size), size, name)
	elapsed := time.Since(start)
	close(stop)
	peak := <-result
	runtime.ReadMemStats(&after)
	fmt.Printf("RESULT upload bytes=%d seconds=%.3f MiBps=%.3f allocated_MiB=%.2f heap_MiB=%.2f peak_rss_MiB=%.2f\n", size, elapsed.Seconds(), float64(size)/1048576/elapsed.Seconds(), float64(after.TotalAlloc-before.TotalAlloc)/1048576, float64(after.HeapAlloc)/1048576, float64(peak)/1048576)
	if err != nil {
		return fmt.Errorf("upload: %w", err)
	}
	media := &schema.CInputMediaUploadedDocument{File: file.Raw, ForceFile: true, MimeType: "application/octet-stream", Attributes: []schema.TDocumentAttribute{&schema.CDocumentAttributeFilename{FileName: name}}}
	var random [8]byte
	if _, err = rand.Read(random[:]); err != nil {
		return fmt.Errorf("random message ID: %w", err)
	}
	value, err := client.Invoke(ctx, &schema.FMessagesSendMedia{Peer: peer, Media: media, Message: "gaespagram transfer benchmark", RandomId: int64(binary.LittleEndian.Uint64(random[:]))})
	if err != nil {
		return fmt.Errorf("send: %w", err)
	}
	u, ok := value.(schema.TUpdates)
	if !ok {
		return fmt.Errorf("unexpected send result %T", value)
	}
	updates, ok := u.(*schema.CUpdates)
	if !ok {
		return fmt.Errorf("unexpected send updates %T", u)
	}
	var doc *schema.CDocument
	for _, update := range updates.Updates {
		if next, ok := update.(*schema.CUpdateNewMessage); ok {
			if message, ok := next.Message.(*schema.CMessage); ok && message.Media != nil {
				if attachment, ok := (*message.Media).(*schema.CMessageMediaDocument); ok && attachment.Document != nil {
					doc, _ = (*attachment.Document).(*schema.CDocument)
				}
			}
		}
	}
	if doc == nil {
		return fmt.Errorf("sent document missing in updates")
	}
	expected := sha256.New()
	if _, err := io.CopyN(expected, zeroReader{}, size); err != nil {
		return err
	}
	actual := sha256.New()
	runtime.GC()
	runtime.ReadMemStats(&before)
	stop, result = make(chan struct{}), make(chan int64, 1)
	fmt.Println("PHASE download")
	go monitor(stop, result)
	start = time.Now()
	n, err := client.DownloadFile(ctx, actual, &schema.CInputDocumentFileLocation{Id: doc.Id, AccessHash: doc.AccessHash, FileReference: doc.FileReference})
	elapsed = time.Since(start)
	close(stop)
	peak = <-result
	runtime.ReadMemStats(&after)
	verified := n == size && string(actual.Sum(nil)) == string(expected.Sum(nil))
	fmt.Printf("RESULT download bytes=%d seconds=%.3f MiBps=%.3f allocated_MiB=%.2f heap_MiB=%.2f peak_rss_MiB=%.2f verified=%t\n", n, elapsed.Seconds(), float64(n)/1048576/elapsed.Seconds(), float64(after.TotalAlloc-before.TotalAlloc)/1048576, float64(after.HeapAlloc)/1048576, float64(peak)/1048576, verified)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	if !verified {
		return fmt.Errorf("download checksum mismatch")
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
