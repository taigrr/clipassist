package watcher

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/taigrr/clipassist/matchers"
	"golang.design/x/clipboard"
)

func resetClipRing() {
	clipLock.Lock()
	defer clipLock.Unlock()

	for i := range clipRing {
		clipRing[i] = ""
	}
	current = 0
}

func TestClipRingInit(t *testing.T) {
	if len(clipRing) != clipRingSize {
		t.Errorf("expected clipRing length %d, got %d", clipRingSize, len(clipRing))
	}
}

func TestGetClipAtIndex_Empty(t *testing.T) {
	resetClipRing()

	got := GetClipAtIndex(0)
	if got != "" {
		t.Errorf("expected empty string, got %q", got)
	}
}

func TestGetClipAtIndex_Wraps(t *testing.T) {
	resetClipRing()
	storeClip("wrapped")

	got := GetClipAtIndex(clipRingSize + 1)
	if got != "wrapped" {
		t.Errorf("expected %q at wrapped index, got %q", "wrapped", got)
	}
}

func TestGetClipAtIndex_NegativeWraps(t *testing.T) {
	resetClipRing()
	storeClip("wrapped")

	got := GetClipAtIndex(-49)
	if got != "wrapped" {
		t.Errorf("expected %q at negative wrapped index, got %q", "wrapped", got)
	}
}

func TestClipRingStorage(t *testing.T) {
	resetClipRing()

	entries := []string{"first", "second", "third"}
	for _, entry := range entries {
		storeClip(entry)
	}

	if GetClipAtIndex(1) != "first" {
		t.Errorf("expected %q at index 1, got %q", "first", GetClipAtIndex(1))
	}
	if GetClipAtIndex(2) != "second" {
		t.Errorf("expected %q at index 2, got %q", "second", GetClipAtIndex(2))
	}
	if GetClipAtIndex(3) != "third" {
		t.Errorf("expected %q at index 3, got %q", "third", GetClipAtIndex(3))
	}
}

func TestClipRingOverflow(t *testing.T) {
	resetClipRing()

	for i := range clipRingSize + 5 {
		storeClip(string(rune('A' + i%26)))
	}

	clipLock.RLock()
	gotCurrent := current
	clipLock.RUnlock()

	if gotCurrent != 5 {
		t.Errorf("expected current to be 5 after overflow, got %d", gotCurrent)
	}

	// Index 1 should have the 51st entry (index 50 in 0-based, 50%26 = 24 = 'Y')
	got := GetClipAtIndex(1)
	expected := string(rune('A' + 50%26))
	if got != expected {
		t.Errorf("expected %q at index 1 after overflow, got %q", expected, got)
	}
}

func TestConcurrentStoreAndGet(t *testing.T) {
	resetClipRing()

	var waitGroup sync.WaitGroup
	for i := range 100 {
		waitGroup.Add(2)
		go func(value int) {
			defer waitGroup.Done()
			storeClip(string(rune('A' + value%26)))
		}(i)
		go func(index int) {
			defer waitGroup.Done()
			_ = GetClipAtIndex(index)
		}(i)
	}
	waitGroup.Wait()
}

func TestRunClipboardWatchReturnsWhenWatchCloses(t *testing.T) {
	watch := make(chan clipboard.Data)
	close(watch)

	done := make(chan struct{})
	go func() {
		runClipboardWatch(context.Background(), watch)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(100 * time.Millisecond):
		t.Fatal("expected runClipboardWatch to return when watch channel closes")
	}
}

func TestClipRingSize(t *testing.T) {
	if clipRingSize != 50 {
		t.Errorf("expected clipRingSize to be 50, got %d", clipRingSize)
	}
}

func TestWriteToClipReturnsClipboardError(t *testing.T) {
	wantErr := errors.New("clipboard unavailable")

	oldWriteClipboard := writeClipboard
	writeClipboard = func(ctx context.Context, format clipboard.Format, data []byte, opts ...clipboard.Option) (<-chan struct{}, error) {
		if ctx == nil {
			t.Fatal("expected non-nil context")
		}
		if format != clipboard.FmtText {
			t.Fatalf("expected FmtText, got %v", format)
		}
		if string(data) != "hello" {
			t.Fatalf("expected clipboard text %q, got %q", "hello", string(data))
		}
		if len(opts) != 0 {
			t.Fatalf("expected no clipboard options, got %d", len(opts))
		}
		return nil, wantErr
	}
	defer func() {
		writeClipboard = oldWriteClipboard
	}()

	if err := WriteToClip("hello"); !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}

// Exercise the event loop without initializing or changing the system clipboard.
func TestRunClipboardWatchStoresAndDispatchesEvents(t *testing.T) {
	resetClipRing()
	t.Cleanup(resetClipRing)
	entries := []string{"first", "日本語 🦊\nsecond", "", "first"}
	dispatched := make(chan string, len(entries))
	const matcherID = "watcher-event-regression"
	matchers.Add(matchers.Matcher{
		ID:       matcherID,
		Regex:    regexp.MustCompile(`(?s).*`),
		FullText: true,
		F:        func(text string) { dispatched <- text },
	})
	t.Cleanup(func() { matchers.Remove(matcherID) })
	watch := make(chan clipboard.Data, len(entries))
	for _, entry := range entries {
		watch <- clipboard.Data{Bytes: []byte(entry)}
	}
	close(watch)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		runClipboardWatch(ctx, watch)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("watcher did not drain closed event stream")
	}
	for index, entry := range entries {
		if got := GetClipAtIndex(index + 1); got != entry {
			t.Errorf("stored event %d = %q, want %q", index, got, entry)
		}
	}
	var got []string
	for range entries {
		select {
		case text := <-dispatched:
			got = append(got, text)
		case <-time.After(5 * time.Second):
			t.Fatal("matcher did not receive every clipboard event")
		}
	}
	// Callbacks run in separate goroutines, so only their contents are ordered here.
	slices.Sort(got)
	want := slices.Clone(entries)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("dispatched events = %q, want %q", got, want)
	}
}

func TestRunClipboardWatchCancellation(t *testing.T) {
	for _, test := range []struct {
		name  string
		watch <-chan clipboard.Data
	}{
		{name: "idle channel", watch: make(chan clipboard.Data)},
		{name: "nil channel"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			started := make(chan struct{})
			done := make(chan struct{})
			go func() {
				close(started)
				runClipboardWatch(ctx, test.watch)
				close(done)
			}()
			<-started
			cancel()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("watcher did not return after cancellation")
			}
		})
	}
}
