package OneRemote

import (
	"sync"
	"testing"
	"time"

	"github.com/nakagami/grdp"
)

func receiveState(t *testing.T, states <-chan bool, name string, want bool) {
	t.Helper()
	select {
	case got := <-states:
		if got != want {
			t.Fatalf("%s = %v, want %v", name, got, want)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for %s %v", name, want)
	}
}

func expectNoState(t *testing.T, states <-chan bool, name string, wait time.Duration) {
	t.Helper()
	select {
	case got := <-states:
		t.Fatalf("unexpected %s %v", name, got)
	case <-time.After(wait):
	}
}

func newIdleTestClient(delay time.Duration, displayUpdates, outputStates chan<- bool) *grdpSessionClient {
	return &grdpSessionClient{
		idleDelay: delay,
		setDisplayUpdates: func(enabled bool) {
			displayUpdates <- enabled
		},
		setViewerOutput: func(enabled bool) {
			outputStates <- enabled
		},
	}
}

func TestGRDPSessionClientKeepsRemoteDisplayAndDecodeStableWhileIdle(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	displayUpdates := make(chan bool, 8)
	outputStates := make(chan bool, 8)
	client := newIdleTestClient(60*time.Millisecond, displayUpdates, outputStates)
	client.AttachDesktop(hub)
	defer client.Close()

	receiveState(t, displayUpdates, "display updates", true)
	expectNoState(t, outputStates, "viewer output", 25*time.Millisecond)
	receiveState(t, outputStates, "viewer output", false)
	expectNoState(t, displayUpdates, "display updates", 20*time.Millisecond)
}

func TestGRDPSessionClientPausesLocalDecodeWhileIdle(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	displayUpdates := make(chan bool, 8)
	decodeStates := make(chan bool, 8)
	outputStates := make(chan bool, 8)
	client := &grdpSessionClient{
		idleDelay:         20 * time.Millisecond,
		setDisplayUpdates: func(enabled bool) { displayUpdates <- enabled },
		setGraphicsDecode: func(enabled bool) { decodeStates <- enabled },
		setViewerOutput:   func(enabled bool) { outputStates <- enabled },
	}
	client.AttachDesktop(hub)
	defer client.Close()

	receiveState(t, displayUpdates, "display updates", true)
	receiveState(t, decodeStates, "graphics decode", false)
	receiveState(t, outputStates, "viewer output", false)

	_, unsubscribe := hub.Subscribe()
	defer unsubscribe()
	receiveState(t, decodeStates, "graphics decode", true)
	receiveState(t, outputStates, "viewer output", true)
}

func TestGRDPSessionClientChangesOutputOnlyOnViewerEdges(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	displayUpdates := make(chan bool, 8)
	outputStates := make(chan bool, 8)
	client := newIdleTestClient(60*time.Millisecond, displayUpdates, outputStates)
	client.AttachDesktop(hub)
	defer client.Close()
	receiveState(t, displayUpdates, "display updates", true)

	_, unsubscribeFirst := hub.Subscribe()
	expectNoState(t, outputStates, "viewer output", 15*time.Millisecond)
	_, unsubscribeSecond := hub.Subscribe()
	expectNoState(t, outputStates, "viewer output", 15*time.Millisecond)

	unsubscribeFirst()
	expectNoState(t, outputStates, "viewer output", 15*time.Millisecond)
	unsubscribeSecond()
	expectNoState(t, outputStates, "viewer output", 25*time.Millisecond)
	receiveState(t, outputStates, "viewer output", false)
	expectNoState(t, displayUpdates, "display updates", 20*time.Millisecond)
}

func TestGRDPSessionClientViewerReturnResumesOutputAndRefreshesOnce(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	displayUpdates := make(chan bool, 8)
	outputStates := make(chan bool, 8)
	refreshes := make(chan struct{}, 2)
	client := newIdleTestClient(50*time.Millisecond, displayUpdates, outputStates)
	client.requestRefresh = func() {
		refreshes <- struct{}{}
	}
	client.AttachDesktop(hub)
	defer client.Close()
	receiveState(t, displayUpdates, "display updates", true)
	receiveState(t, outputStates, "viewer output", false)

	_, unsubscribeFirst := hub.Subscribe()
	defer unsubscribeFirst()
	receiveState(t, outputStates, "viewer output", true)
	receiveRefresh(t, refreshes)

	_, unsubscribeSecond := hub.Subscribe()
	defer unsubscribeSecond()
	expectNoState(t, outputStates, "viewer output", 20*time.Millisecond)
	expectNoRefresh(t, refreshes, 20*time.Millisecond)
}

func TestGRDPSessionClientCancelsIdleOutputPauseWhenViewerReturns(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	displayUpdates := make(chan bool, 8)
	outputStates := make(chan bool, 8)
	client := newIdleTestClient(70*time.Millisecond, displayUpdates, outputStates)
	client.AttachDesktop(hub)
	defer client.Close()
	receiveState(t, displayUpdates, "display updates", true)

	_, unsubscribe := hub.Subscribe()
	expectNoState(t, outputStates, "viewer output", 15*time.Millisecond)
	unsubscribe()
	time.Sleep(20 * time.Millisecond)
	_, unsubscribeAgain := hub.Subscribe()
	defer unsubscribeAgain()
	expectNoState(t, outputStates, "viewer output", 90*time.Millisecond)
}

func TestGRDPSessionClientViewerReturnBeforeIdlePauseStillRefreshes(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	displayUpdates := make(chan bool, 1)
	outputStates := make(chan bool, 1)
	refreshes := make(chan struct{}, 1)
	client := newIdleTestClient(time.Hour, displayUpdates, outputStates)
	client.requestRefresh = func() { refreshes <- struct{}{} }
	client.AttachDesktop(hub)
	defer client.Close()
	receiveState(t, displayUpdates, "display updates", true)

	_, unsubscribe := hub.Subscribe()
	defer unsubscribe()
	receiveRefresh(t, refreshes)
	expectNoState(t, outputStates, "viewer output", 20*time.Millisecond)
}

func TestGRDPSessionClientViewerRefreshDoesNotBlockSubscribe(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	displayUpdates := make(chan bool, 1)
	outputStates := make(chan bool, 1)
	refreshStarted := make(chan struct{})
	releaseRefresh := make(chan struct{})
	client := newIdleTestClient(time.Hour, displayUpdates, outputStates)
	client.requestRefresh = func() {
		close(refreshStarted)
		<-releaseRefresh
	}
	client.AttachDesktop(hub)
	defer client.Close()
	receiveState(t, displayUpdates, "display updates", true)

	subscribed := make(chan func(), 1)
	go func() {
		_, unsubscribe := hub.Subscribe()
		subscribed <- unsubscribe
	}()
	var unsubscribe func()
	select {
	case unsubscribe = <-subscribed:
		defer unsubscribe()
	case <-time.After(time.Second):
		t.Fatal("viewer subscription was blocked by refresh")
	}
	select {
	case <-refreshStarted:
	case <-time.After(time.Second):
		t.Fatal("viewer refresh did not start")
	}
	close(releaseRefresh)
}

func receiveRefresh(t *testing.T, refreshes <-chan struct{}) {
	t.Helper()
	select {
	case <-refreshes:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for desktop refresh")
	}
}

func expectNoRefresh(t *testing.T, refreshes <-chan struct{}, wait time.Duration) {
	t.Helper()
	select {
	case <-refreshes:
		t.Fatal("unexpected desktop refresh")
	case <-time.After(wait):
	}
}

func TestGRDPSessionClientCloseCancelsIdleOutputPause(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	displayUpdates := make(chan bool, 8)
	outputStates := make(chan bool, 8)
	client := newIdleTestClient(50*time.Millisecond, displayUpdates, outputStates)
	client.AttachDesktop(hub)
	receiveState(t, displayUpdates, "display updates", true)
	client.Close()
	expectNoState(t, outputStates, "viewer output", 80*time.Millisecond)
}

func TestGRDPSessionClientViewerReturnWinsExpiredIdleOutputPause(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	displayUpdates := make(chan bool, 8)
	outputStates := make(chan bool, 8)
	pauseStarted := make(chan struct{})
	releasePause := make(chan struct{})
	client := &grdpSessionClient{
		idleDelay: 20 * time.Millisecond,
		setDisplayUpdates: func(enabled bool) {
			displayUpdates <- enabled
		},
		setViewerOutput: func(enabled bool) {
			if !enabled {
				close(pauseStarted)
				<-releasePause
			}
			outputStates <- enabled
		},
	}
	client.AttachDesktop(hub)
	defer client.Close()
	receiveState(t, displayUpdates, "display updates", true)

	select {
	case <-pauseStarted:
	case <-time.After(time.Second):
		t.Fatal("idle output pause did not start")
	}

	subscribed := make(chan func(), 1)
	go func() {
		_, unsubscribe := hub.Subscribe()
		subscribed <- unsubscribe
	}()
	close(releasePause)
	receiveState(t, outputStates, "viewer output", false)
	receiveState(t, outputStates, "viewer output", true)
	select {
	case unsubscribe := <-subscribed:
		unsubscribe()
	case <-time.After(time.Second):
		t.Fatal("viewer subscription remained blocked")
	}
}

func TestGRDPSessionClientOldDetachCannotRemoveNewViewerHandler(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	oldDisplay := make(chan bool, 1)
	oldOutput := make(chan bool, 2)
	oldClient := newIdleTestClient(time.Hour, oldDisplay, oldOutput)
	oldClient.AttachDesktop(hub)
	receiveState(t, oldDisplay, "old display updates", true)

	newDisplay := make(chan bool, 1)
	newOutput := make(chan bool, 2)
	newClient := newIdleTestClient(time.Hour, newDisplay, newOutput)
	newClient.AttachDesktop(hub)
	defer newClient.Close()
	receiveState(t, newDisplay, "new display updates", true)

	oldClient.Close()
	_, unsubscribe := hub.Subscribe()
	defer unsubscribe()
	expectNoState(t, newOutput, "new viewer output", 20*time.Millisecond)
	expectNoState(t, oldOutput, "old viewer output", 20*time.Millisecond)
}

func TestGRDPSessionClientAttachCloseRaceDoesNotLeaveViewerHandler(t *testing.T) {
	for i := 0; i < 100; i++ {
		hub := NewDesktopHub(32, 24)
		client := &grdpSessionClient{
			idleDelay:         time.Hour,
			setDisplayUpdates: func(bool) {},
			setViewerOutput:   func(bool) {},
		}
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			client.AttachDesktop(hub)
		}()
		go func() {
			defer wg.Done()
			<-start
			client.Close()
		}()
		close(start)
		wg.Wait()

		hub.mu.Lock()
		handler := hub.subscriberChangeHandler
		hub.mu.Unlock()
		if handler != nil {
			hub.Close()
			t.Fatalf("iteration %d left a viewer handler after Close", i)
		}
		hub.Close()
	}
}

func TestGRDPSessionClientSkipsBitmapConversionWithoutViewers(t *testing.T) {
	hub := NewDesktopHub(32, 24)
	defer hub.Close()
	displayUpdates := make(chan bool, 1)
	outputStates := make(chan bool, 1)
	client := newIdleTestClient(time.Hour, displayUpdates, outputStates)
	client.AttachDesktop(hub)
	defer client.Close()
	receiveState(t, displayUpdates, "display updates", true)

	// BitsPerPixel=0 会在 Bitmap.RGBA 中触发异常；空闲路径必须在转换前返回。
	client.paintBitmaps([]grdp.Bitmap{{Width: 32, Height: 24, BitsPerPixel: 0}})
}
