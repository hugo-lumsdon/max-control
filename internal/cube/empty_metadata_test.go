package cube

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// A bare M: is emitted by an unconfigured Cube. It must not prevent reading
// the rest of the greeting, silently retain old valves, or require an app restart
// when a later poll supplies metadata again. No recovery writes are automatic.
func TestEmptyMetadataPollAndRecovery(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	rooms := []Room{{ID: 1, Name: "Test", Address: "123456"}}
	devices := []Device{{Type: 1, Address: "123456", Serial: "TEST000001", Name: "Valve", RoomID: 1}}
	metadata, err := metadataCommands(rooms, devices)
	if err != nil {
		t.Fatal(err)
	}
	encoded := strings.TrimSpace(strings.SplitN(metadata[0], ",", 2)[1])
	populated := "M:00,01," + encoded
	// The C: after M: proves ingestion continues through the Cube configuration.
	clock, _ := CubeClock("Europe/London", time.Now())
	zone, _ := Decode(strings.Split(strings.TrimPrefix(clock, "v:"), ",")[0])
	config := make([]byte, 238)
	copy(config[214:], zone)
	results := make(chan error, 4)
	go func() {
		for _, frame := range []string{"M:", populated, "M:", populated} {
			conn, e := listener.Accept()
			if e != nil {
				results <- e
				return
			}
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			_, e = fmt.Fprintf(conn, "H:TEST,123456,0113,0,0,00,32\r\n%s\r\nC:123456,%s\r\nL:\r\n", frame, base64.StdEncoding.EncodeToString(config))
			if e == nil {
				line, readErr := bufio.NewReader(conn).ReadString('\n')
				e = readErr
				if e == io.EOF && line == "" {
					e = nil
				} else {
					e = fmt.Errorf("poll sent a configuration command: %q", line)
				}
			}
			conn.Close()
			results <- e
		}
	}()
	c := New(listener.Addr().String(), t.TempDir(), false)
	for i := 0; i < 4; i++ {
		if err = c.refresh(); err != nil {
			t.Fatal(err)
		}
		c.closeSession()
		if err = <-results; err != nil {
			t.Fatal(err)
		}
		s := c.Snapshot()
		if !s.Connected || s.Error != "" || s.LastSync == "" || s.DetectedTimezone != "Europe/London" {
			t.Fatalf("greeting not fully read: %+v", s)
		}
		if i%2 == 0 {
			if s.ConfigurationWarning == "" || len(s.Rooms) != 0 || len(s.Devices) != 0 || len(c.devices) != 0 {
				t.Fatalf("empty Cube hidden or previous devices retained: %+v", s)
			}
		} else if s.ConfigurationWarning != "" || len(s.Rooms) != 1 || len(s.Devices) != 1 {
			t.Fatalf("later metadata did not recover: %+v", s)
		}
	}
}

func TestEmptyMetadataDoesNotAcceptMalformedOrIncompleteReplacement(t *testing.T) {
	c := New("unused", t.TempDir(), false)
	if err := c.ingest("M:"); err != nil {
		t.Fatal(err)
	}
	for _, frame := range []string{"M:broken", "M:00,01,%%%", "M:00,01,VgI=", "M:00,00,VgIAAA==", "M:00,ff,VgIAAA=="} {
		if err := c.ingest(frame); err == nil {
			t.Fatalf("accepted malformed metadata: %q", frame)
		}
		if c.Snapshot().ConfigurationWarning == "" {
			t.Fatal("malformed replacement cleared warning")
		}
	}
	if err := c.ingest("M:00,02,VgI="); err != nil {
		t.Fatal(err)
	}
	if c.Snapshot().ConfigurationWarning == "" {
		t.Fatal("incomplete multipart metadata cleared warning")
	}
	if err := c.ingest("M:01,02,AAA="); err != nil {
		t.Fatal(err)
	}
	if c.Snapshot().ConfigurationWarning != "" {
		t.Fatal("complete valid replacement did not clear warning")
	}
}
