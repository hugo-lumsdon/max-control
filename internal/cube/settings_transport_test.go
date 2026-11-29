package cube

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCubeTimezoneTransportAcknowledgementAndReadback(t *testing.T) {
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	var mu sync.Mutex
	clock, _ := CubeClock("Europe/Berlin", time.Now())
	payload := strings.Split(strings.TrimPrefix(clock, "v:"), ",")[0]
	data, _ := Decode(payload)
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			go func() {
				defer conn.Close()
				cfg := make([]byte, 238)
				cfg[4] = 0
				mu.Lock()
				copy(cfg[214:], data)
				mu.Unlock()
				fmt.Fprintf(conn, "H:TEST,123456,0113,0,0,00,32\r\nC:123456,%s\r\nL:\r\n", base64.StdEncoding.EncodeToString(cfg))
				scanner := bufio.NewScanner(conn)
				for scanner.Scan() {
					line := scanner.Text()
					if line == "q:" {
						return
					}
					if strings.HasPrefix(line, "v:") {
						b, e := Decode(strings.Split(strings.TrimPrefix(line, "v:"), ",")[0])
						if e == nil {
							mu.Lock()
							data = b
							mu.Unlock()
						}
						fmt.Fprint(conn, "A:\r\n")
					}
				}
			}()
		}
	}()
	c := New(listener.Addr().String(), t.TempDir(), false)
	if e = c.refresh(); e != nil {
		t.Fatal(e)
	}
	if c.Snapshot().DetectedTimezone != "Europe/Berlin" {
		t.Fatal("initial timezone read failed")
	}
	_, e = c.SubmitTimezone("Europe/London")
	if e != nil {
		t.Fatal(e)
	}
	op := <-c.queue
	c.execute(op)
	if op.Status != "confirmed" || c.Snapshot().DetectedTimezone != "Europe/London" {
		t.Fatalf("%s %s", op.Status, op.Detail)
	}
}
