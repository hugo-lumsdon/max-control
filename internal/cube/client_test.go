package cube

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestClientWritesWithBackupAndReadback(t *testing.T) {
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	var mu sync.Mutex
	target := byte(40)
	commands := 0
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			go func() {
				defer conn.Close()
				mu.Lock()
				v := target
				mu.Unlock()
				meta := []byte{0x56, 2, 1, 1, 4, 'T', 'e', 's', 't', 0x12, 0x34, 0x56, 1, 1, 0x12, 0x34, 0x56}
				meta = append(meta, []byte("TEST000001")...)
				meta = append(meta, 4, 'T', 'e', 's', 't', 1)
				config := make([]byte, 211)
				config[18] = 42
				config[19] = 32
				for day := 0; day < 7; day++ {
					for i := 0; i < 13; i++ {
						config[29+day*26+i*2] = 0x41
						config[30+day*26+i*2] = 0x20
					}
				}
				live := []byte{11, 0x12, 0x34, 0x56, 9, 0x12, 0x19, 30, v, 0, 200, 0}
				fmt.Fprintf(conn, "H:TEST,123456,0113,0,0,00,32\r\nM:00,01,%s\r\nC:123456,%s\r\nL:%s\r\n", base64.StdEncoding.EncodeToString(meta), base64.StdEncoding.EncodeToString(config), base64.StdEncoding.EncodeToString(live))
				scan := bufio.NewScanner(conn)
				for scan.Scan() {
					line := scan.Text()
					if strings.HasPrefix(line, "q:") {
						return
					}
					if strings.HasPrefix(line, "s:") {
						b, _ := Decode(line[2:])
						mu.Lock()
						commands++
						target = b[len(b)-1] & 63
						mu.Unlock()
						fmt.Fprint(conn, "S:00,0,31\r\n")
					}
				}
			}()
		}
	}()
	dir := t.TempDir()
	c := New(listener.Addr().String(), dir, false)
	if e = c.refresh(); e != nil {
		t.Fatal(e)
	}
	if len(c.Snapshot().Devices) != 1 {
		t.Fatal("metadata missing")
	}
	_, e = c.Submit("123456", "setpoint", 21, "manual", nil)
	if e != nil {
		t.Fatal(e)
	}
	op := <-c.queue
	c.execute(op)
	s := c.Snapshot()
	if s.Operations[0].Status != "confirmed" {
		t.Fatalf("operation: %+v", s.Operations[0])
	}
	files, e := os.ReadDir(filepath.Join(dir, "backups"))
	if e != nil || len(files) != 1 {
		t.Fatalf("backup missing: %v", e)
	}
	mu.Lock()
	defer mu.Unlock()
	if commands != 1 {
		t.Fatalf("sent %d commands", commands)
	}
}

func TestPollPreservesTemperatureWhenNextPacketOmitsIt(t *testing.T) {
	c := New("unused", t.TempDir(), false)
	v := 22.5
	c.devices["123456"] = &Device{Address: "123456", Type: 1, RoomID: 1, Actual: &v, ActualUpdated: "2026-11-28T12:00:00Z"}
	meta := []byte{0x56, 2, 1, 1, 4, 'T', 'e', 's', 't', 0x12, 0x34, 0x56, 1, 1, 0x12, 0x34, 0x56}
	meta = append(meta, []byte("TEST000001")...)
	meta = append(meta, 4, 'T', 'e', 's', 't', 1)
	if e := c.ingest("M:00,01," + base64.StdEncoding.EncodeToString(meta)); e != nil {
		t.Fatal(e)
	}
	live := []byte{11, 0x12, 0x34, 0x56, 9, 0x12, 0x19, 30, 40, 0, 0, 0}
	if e := c.ingest("L:" + base64.StdEncoding.EncodeToString(live)); e != nil {
		t.Fatal(e)
	}
	d := c.Snapshot().Devices[0]
	if d.Actual == nil || *d.Actual != 22.5 || d.ActualUpdated != "2026-11-28T12:00:00Z" || d.TemperatureReported {
		t.Fatalf("lost previous reading or invented a fresh one: %+v", d)
	}
}
