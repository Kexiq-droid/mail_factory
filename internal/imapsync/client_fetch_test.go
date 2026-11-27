package imapsync

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestFetchSinceAgainstTLSServer(t *testing.T) {
	cert := testTLSCertificate(t)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	raw := "From: sender@example.ru\r\nTo: user@example.ru\r\nSubject: Hello\r\nMessage-ID: <m1@example.ru>\r\n\r\nBody\r\n"
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		writeLine := func(value string) {
			_, _ = writer.WriteString(value + "\r\n")
			_ = writer.Flush()
		}
		writeLine("* OK [CAPABILITY IMAP4rev1] MailPilot test server ready")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			parts := strings.SplitN(line, " ", 3)
			if len(parts) < 2 {
				continue
			}
			tag, command := parts[0], strings.ToUpper(parts[1])
			switch command {
			case "CAPABILITY":
				writeLine("* CAPABILITY IMAP4rev1")
				writeLine(tag + " OK CAPABILITY completed")
			case "LOGIN":
				writeLine(tag + " OK LOGIN completed")
			case "SELECT":
				writeLine("* 1 EXISTS")
				writeLine("* 0 RECENT")
				writeLine("* FLAGS (\\Seen \\Answered \\Flagged \\Deleted \\Draft)")
				writeLine("* OK [UIDVALIDITY 777] UIDs valid")
				writeLine(tag + " OK [READ-WRITE] SELECT completed")
			case "UID":
				sub := strings.ToUpper(parts[2])
				switch {
				case strings.HasPrefix(sub, "SEARCH"):
					writeLine("* SEARCH 1")
					writeLine(tag + " OK SEARCH completed")
				case strings.HasPrefix(sub, "FETCH"):
					writeLine(fmt.Sprintf("* 1 FETCH (UID 1 FLAGS (\\Seen) BODY[] {%d}", len(raw)))
					_, _ = writer.WriteString(raw)
					_ = writer.Flush()
					writeLine(")")
					writeLine(tag + " OK FETCH completed")
				default:
					writeLine(tag + " OK UID completed")
				}
			case "LOGOUT":
				writeLine("* BYE Logging out")
				writeLine(tag + " OK LOGOUT completed")
				return
			default:
				writeLine(tag + " OK " + command + " completed")
			}
		}
	}()

	cfg := Config{
		Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: "tls",
		Username: "user@example.ru", Password: "app-password", Timeout: 5 * time.Second,
		TLSConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12},
	}
	client, err := cfg.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	messages, validity, err := client.FetchSince(context.Background(), 0, 777, 10)
	if err != nil {
		_ = client.Close()
		t.Fatal(err)
	}
	if validity != 777 || len(messages) != 1 {
		_ = client.Close()
		t.Fatalf("unexpected sync result: validity=%d messages=%+v", validity, messages)
	}
	if messages[0].UID != 1 || !strings.Contains(string(messages[0].Raw), "Subject: Hello") {
		_ = client.Close()
		t.Fatalf("unexpected message: %+v", messages[0])
	}
	_ = client.Close()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("fake IMAP server did not finish")
	}
}
