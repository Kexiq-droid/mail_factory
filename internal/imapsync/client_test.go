package imapsync

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

func testTLSCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	return cert
}

func TestCheckAgainstTLSServer(t *testing.T) {
	cert := testTLSCertificate(t)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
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
				writeLine("* OK [UIDNEXT 2] Predicted next UID")
				writeLine("* OK [PERMANENTFLAGS (\\Seen \\Answered \\Flagged \\Deleted \\Draft \\*)] Limited")
				writeLine(tag + " OK [READ-WRITE] SELECT completed")
			case "LIST":
				writeLine("* LIST (\\HasNoChildren) \"/\" \"INBOX\"")
				writeLine(tag + " OK LIST completed")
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
	result := cfg.Check(context.Background())
	if !result.OK {
		t.Fatalf("IMAP check failed: %+v", result)
	}
	if result.UIDValidity != 777 || result.Messages != 1 {
		t.Fatalf("unexpected select data: %+v", result)
	}
	if len(result.Folders) != 1 || result.Folders[0].Name != "INBOX" {
		t.Fatalf("unexpected folders: %+v", result.Folders)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("fake IMAP server did not finish")
	}
}
