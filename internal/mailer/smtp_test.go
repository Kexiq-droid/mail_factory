package mailer

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-message/mail"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"
)

func TestBuildMIME(t *testing.T) {
	body, err := BuildMIME(Message{
		From: "sender@example.com", FromName: "Иван", To: "recipient@example.com",
		Subject: "Коммерческое предложение", HTML: "<p>Здравствуйте</p>", Text: "Здравствуйте",
		MessageID: "<test-1@example.com>", References: []string{"<root@example.com>"},
		Attachments: []Attachment{{Filename: "offer.txt", ContentType: "text/plain", Data: []byte("hello")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(body, []byte("Message-ID: <test-1@example.com>")) {
		t.Fatal("message id header is missing")
	}
	msg, err := mail.CreateReader(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer msg.Close()
	subject, _ := msg.Header.Subject()
	if subject != "Коммерческое предложение" {
		t.Fatalf("unexpected subject %q", subject)
	}
	foundAttachment := false
	for {
		part, err := msg.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := part.Header.(*mail.AttachmentHeader); ok {
			foundAttachment = true
			data, _ := io.ReadAll(part.Body)
			if string(data) != "hello" {
				t.Fatalf("unexpected attachment data %q", data)
			}
		}
	}
	if !foundAttachment {
		t.Fatal("attachment not found")
	}
}

type testBackend struct {
	messages chan []byte
}

func (b *testBackend) NewSession(*smtp.Conn) (smtp.Session, error) {
	return &testSession{backend: b}, nil
}

type testSession struct {
	backend *testBackend
}

func (s *testSession) Reset()                               {}
func (s *testSession) Logout() error                        { return nil }
func (s *testSession) Mail(string, *smtp.MailOptions) error { return nil }
func (s *testSession) Rcpt(string, *smtp.RcptOptions) error { return nil }
func (s *testSession) Data(r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.backend.messages <- data
	return nil
}
func (s *testSession) AuthMechanisms() []string { return []string{"PLAIN"} }
func (s *testSession) Auth(string) (sasl.Server, error) {
	return sasl.NewPlainServer(func(_, _, _ string) error { return nil }), nil
}

func TestSendLocalTLS(t *testing.T) {
	cert := testCertificate(t)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	backend := &testBackend{messages: make(chan []byte, 1)}
	server := smtp.NewServer(backend)
	server.Domain = "localhost"
	server.AllowInsecureAuth = true
	server.MaxMessageBytes = 5 << 20
	go func() { _ = server.Serve(ln) }()
	defer server.Close()

	addr := ln.Addr().(*net.TCPAddr)
	account := Account{
		Email: "sender@example.com", DisplayName: "Иван", Username: "sender@example.com", Password: "secret",
		AuthType: "password", SMTPHost: "localhost", SMTPPort: addr.Port, Security: "tls", Timeout: 10 * time.Second,
		TLSConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12},
	}
	result := account.Send(t.Context(), Message{
		From: "sender@example.com", FromName: "Иван", To: "recipient@example.com",
		Subject: "Test", Text: "hello", HTML: "<p>hello</p>", MessageID: "<test@example.com>",
	})
	if result.Err != nil || !result.Accepted {
		t.Fatalf("send failed: %+v", result)
	}
	select {
	case data := <-backend.messages:
		if !strings.Contains(string(data), "<test@example.com>") {
			t.Fatalf("message does not contain message id")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("SMTP server did not receive the message")
	}
}

func testCertificate(t *testing.T) tls.Certificate {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		KeyUsage:    x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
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
