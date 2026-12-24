package ardop

import (
	"bufio"
	"errors"
	"io"
	"sync"
	"testing"
	"time"
)

func TestConnCloseAfterTNCCloseReturnsQuickly(t *testing.T) {
	conn, closed := newTestConn()
	close(closed)
	done := make(chan error, 1)
	go func() { done <- conn.Close() }()
	select {
	case err := <-done:
		if !errors.Is(err, ErrTNCClosed) {
			t.Fatalf("Close error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close blocked after the TNC closed")
	}
}

func TestConnWriteReturnsWhenTNCCloses(t *testing.T) {
	conn, closed := newTestConn()
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		close(started)
		_, err := conn.Write([]byte("hello"))
		done <- err
	}()
	<-started
	time.Sleep(20 * time.Millisecond)
	close(closed)
	select {
	case err := <-done:
		if !errors.Is(err, ErrTNCClosed) {
			t.Fatalf("Write error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Write blocked after the TNC closed")
	}
}

func TestConnConcurrentCloseBothReturn(t *testing.T) {
	conn, closed := newTestConn()
	close(closed)
	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			_ = conn.Close()
		}()
	}
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("concurrent Close calls did not both return")
	}
}

func TestDecodeTNCStreamStopsOnClosedAndReadError(t *testing.T) {
	pr, pw := io.Pipe()
	frames := make(chan frame)
	errs := make(chan error)
	closed := make(chan struct{})
	done := make(chan struct{})
	go func() {
		decodeTNCStream('c', bufio.NewReader(pr), true, frames, errs, closed)
		close(done)
	}()
	_ = pw.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("decode goroutine stayed blocked after a permanent read error")
	}
}

func newTestConn() (*tncConn, chan struct{}) {
	closed := make(chan struct{})
	return &tncConn{
		ctrlOut: make(chan string),
		dataOut: make(chan []byte),
		dataIn:  make(chan []byte),
		eofChan: make(chan struct{}),
		closed:  closed,
		ctrlIn:  newBroadcaster(),
		isTCP:   true,
	}, closed
}
