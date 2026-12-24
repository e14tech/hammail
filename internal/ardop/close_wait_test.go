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

func TestConnReadDrainsQueuedFramesBeforeEOF(t *testing.T) {
	conn, dataIn, closed := newBufferedTestConn(50)
	for i := 0; i < 50; i++ {
		dataIn <- []byte{byte(i)}
	}
	close(dataIn)
	close(conn.eofChan)
	close(closed)
	assertQueuedFrames(t, conn, io.EOF)
}

func TestConnReadDrainsQueuedFramesBeforeClosed(t *testing.T) {
	conn, dataIn, closed := newBufferedTestConn(50)
	for i := 0; i < 50; i++ {
		dataIn <- []byte{byte(i)}
	}
	close(closed)
	assertQueuedFrames(t, conn, ErrTNCClosed)
}

func TestConnReadBlockedReturnsWhenClosed(t *testing.T) {
	conn, _, closed := newBufferedTestConn(1)
	done := make(chan error, 1)
	go func() {
		_, err := conn.Read(make([]byte, 1))
		done <- err
	}()
	time.Sleep(20 * time.Millisecond)
	close(closed)
	select {
	case err := <-done:
		if !errors.Is(err, ErrTNCClosed) {
			t.Fatalf("Read error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("blocked Read did not return after closed")
	}
}

func TestDecodeTNCStreamReturnsEOF(t *testing.T) {
	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()
	frames := make(chan frame)
	errs := make(chan error, 1)
	closed := make(chan struct{})
	done := make(chan struct{})
	go func() {
		decodeTNCStream('c', bufio.NewReader(pr), true, frames, errs, closed)
		close(done)
	}()
	_ = pw.Close()
	select {
	case err := <-errs:
		if !errors.Is(err, io.EOF) {
			t.Fatalf("decode error = %v, want EOF", err)
		}
	case <-time.After(time.Second):
		t.Fatal("decoder did not report EOF")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("decoder did not return after EOF")
	}
}

func TestDecodeTNCStreamReturnsWhenClosedWhileBlocked(t *testing.T) {
	pr, pw := io.Pipe()
	defer pr.Close()
	defer pw.Close()
	frames := make(chan frame)
	errs := make(chan error)
	closed := make(chan struct{})
	done := make(chan struct{})
	go func() {
		decodeTNCStream('c', bufio.NewReader(pr), true, frames, errs, closed)
		close(done)
	}()
	_ = pw.Close()
	time.Sleep(20 * time.Millisecond)
	close(closed)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("decoder stayed blocked after closed")
	}
}

func newTestConn() (*tncConn, chan struct{}) {
	conn, _, closed := newBufferedTestConn(0)
	return conn, closed
}

func newBufferedTestConn(n int) (*tncConn, chan []byte, chan struct{}) {
	closed := make(chan struct{})
	dataIn := make(chan []byte, n)
	return &tncConn{
		ctrlOut: make(chan string),
		dataOut: make(chan []byte),
		dataIn:  dataIn,
		eofChan: make(chan struct{}),
		closed:  closed,
		ctrlIn:  newBroadcaster(),
		isTCP:   true,
	}, dataIn, closed
}

func assertQueuedFrames(t *testing.T, conn *tncConn, want error) {
	t.Helper()
	buf := make([]byte, 1)
	for i := 0; i < 50; i++ {
		n, err := conn.Read(buf)
		if err != nil || n != 1 || buf[0] != byte(i) {
			t.Fatalf("frame %d: n=%d err=%v data=%v", i, n, err, buf)
		}
	}
	_, err := conn.Read(buf)
	if !errors.Is(err, want) {
		t.Fatalf("final read = %v, want %v", err, want)
	}
}
