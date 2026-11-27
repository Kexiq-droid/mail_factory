package mailer

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

type Account struct {
	Email       string
	DisplayName string
	Username    string
	Password    string
	OAuthToken  string
	AuthType    string
	SMTPHost    string
	SMTPPort    int
	Security    string // starttls | tls
	Timeout     time.Duration
	TLSConfig   *tls.Config
}

type Attachment struct {
	Filename    string
	ContentType string
	Data        []byte
}

type Message struct {
	From        string
	FromName    string
	To          string
	Subject     string
	HTML        string
	Text        string
	MessageID   string
	InReplyTo   string
	References  []string
	Attachments []Attachment
	Headers     map[string]string
}

type Result struct {
	Code            int
	Accepted        bool
	DeliveryUnknown bool
	Deferred        bool
	Err             error
}

type CheckResult struct {
	OK          bool   `json:"ok"`
	Stage       string `json:"stage"`
	Message     string `json:"message"`
	SMTPCode    int    `json:"smtp_code,omitempty"`
	TLSVersion  string `json:"tls_version,omitempty"`
	Certificate string `json:"certificate,omitempty"`
}

func (a Account) hostPort() string {
	port := a.SMTPPort
	if port == 0 {
		port = 587
	}
	return net.JoinHostPort(a.SMTPHost, fmt.Sprint(port))
}

func (a Account) tlsConfig() *tls.Config {
	if a.TLSConfig != nil {
		return a.TLSConfig
	}
	return &tls.Config{
		ServerName: a.SMTPHost,
		MinVersion: tls.VersionTLS12,
	}
}

func (a Account) dial(ctx context.Context) (*smtp.Client, net.Conn, error) {
	timeout := a.Timeout
	if timeout <= 0 {
		timeout = 25 * time.Second
	}
	d := net.Dialer{Timeout: timeout}
	addr := a.hostPort()
	if a.Security == "tls" {
		raw, err := d.DialContext(ctx, "tcp", addr)
		if err != nil {
			return nil, nil, fmt.Errorf("connect SMTP: %w", err)
		}
		_ = raw.SetDeadline(time.Now().Add(timeout))
		tlsConn := tls.Client(raw, a.tlsConfig())
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = raw.Close()
			return nil, nil, fmt.Errorf("SMTP TLS handshake: %w", err)
		}
		c, err := smtp.NewClient(tlsConn, a.SMTPHost)
		if err != nil {
			_ = tlsConn.Close()
			return nil, nil, fmt.Errorf("SMTP greeting: %w", err)
		}
		return c, tlsConn, nil
	}
	raw, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, nil, fmt.Errorf("connect SMTP: %w", err)
	}
	_ = raw.SetDeadline(time.Now().Add(timeout))
	c, err := smtp.NewClient(raw, a.SMTPHost)
	if err != nil {
		_ = raw.Close()
		return nil, nil, fmt.Errorf("SMTP greeting: %w", err)
	}
	if a.Security == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			_ = c.Close()
			return nil, nil, errors.New("SMTP server does not offer STARTTLS; refusing plaintext authentication")
		}
		if err := c.StartTLS(a.tlsConfig()); err != nil {
			_ = c.Close()
			return nil, nil, fmt.Errorf("SMTP STARTTLS: %w", err)
		}
	}
	return c, raw, nil
}

func (a Account) auth(c *smtp.Client) error {
	if a.AuthType == "oauth_google" {
		if a.OAuthToken == "" {
			return errors.New("OAuth access token is missing")
		}
		return c.Auth(&xoauth2Auth{username: a.Username, token: a.OAuthToken})
	}
	if a.Password == "" {
		return errors.New("SMTP password is missing")
	}
	return c.Auth(smtp.PlainAuth("", a.Username, a.Password, a.SMTPHost))
}

func (a Account) Check(ctx context.Context) CheckResult {
	c, conn, err := a.dial(ctx)
	if err != nil {
		return CheckResult{Stage: "connect", Message: err.Error()}
	}
	defer func() {
		_ = c.Quit()
		if conn != nil {
			_ = conn.Close()
		}
	}()
	res := CheckResult{Stage: "auth"}
	if err := a.auth(c); err != nil {
		return CheckResult{Stage: "auth", Message: err.Error()}
	}
	if ok, _ := c.Extension("STARTTLS"); ok && a.Security == "starttls" {
		res.TLSVersion = "TLS 1.2+"
	}
	if a.Security == "tls" {
		res.TLSVersion = "TLS 1.2+"
	}
	if err := c.Noop(); err != nil {
		return CheckResult{Stage: "noop", Message: err.Error()}
	}
	res.OK = true
	res.Stage = "ready"
	res.Message = "SMTP-подключение и авторизация успешны"
	return res
}

func (a Account) Send(ctx context.Context, msg Message) Result {
	c, conn, err := a.dial(ctx)
	if err != nil {
		return Result{Err: err}
	}
	if conn != nil {
		defer conn.Close()
	}
	defer c.Close()
	if err := a.auth(c); err != nil {
		return Result{Err: err}
	}
	if err := c.Mail(msg.From); err != nil {
		return classifySMTP(err, false)
	}
	if err := c.Rcpt(msg.To); err != nil {
		return classifySMTP(err, false)
	}
	w, err := c.Data()
	if err != nil {
		return classifySMTP(err, false)
	}
	body, err := BuildMIME(msg)
	if err != nil {
		_ = w.Close()
		return Result{Err: err}
	}
	if _, err := w.Write(body); err != nil {
		_ = w.Close()
		// The server may have received a complete message before the
		// connection broke. SMTP provides no safe way to know.
		return Result{Err: err, DeliveryUnknown: true}
	}
	if err := w.Close(); err != nil {
		return Result{Err: err, DeliveryUnknown: true}
	}
	_ = c.Quit()
	return Result{Code: 250, Accepted: true}
}

func classifySMTP(err error, unknown bool) Result {
	var smtpErr *textproto.Error
	if errors.As(err, &smtpErr) {
		res := Result{Code: smtpErr.Code, Err: err}
		if smtpErr.Code >= 400 && smtpErr.Code < 500 {
			res.Deferred = true
		}
		return res
	}
	return Result{Err: err, DeliveryUnknown: unknown}
}

type xoauth2Auth struct {
	username string
	token    string
}

func (a *xoauth2Auth) Start(server *smtp.ServerInfo) (string, []byte, error) {
	return "XOAUTH2", []byte("user=" + a.username + "\x01auth=Bearer " + a.token + "\x01\x01"), nil
}

func (a *xoauth2Auth) Next(fromServer []byte, more bool) ([]byte, error) {
	if more {
		return nil, fmt.Errorf("XOAUTH2 rejected: %s", strings.TrimSpace(string(fromServer)))
	}
	return nil, nil
}

func BuildMIME(msg Message) ([]byte, error) {
	var root bytes.Buffer
	writeHeader := func(key, value string) {
		if value == "" {
			return
		}
		root.WriteString(key)
		root.WriteString(": ")
		root.WriteString(value)
		root.WriteString("\r\n")
	}
	from := msg.From
	if from == "" {
		return nil, errors.New("from address is required")
	}
	if msg.FromName != "" {
		from = (&mailAddress{Name: msg.FromName, Address: msg.From}).String()
	}
	writeHeader("From", from)
	writeHeader("To", msg.To)
	writeHeader("Subject", mime.QEncoding.Encode("utf-8", msg.Subject))
	writeHeader("Date", time.Now().Format(time.RFC1123Z))
	writeHeader("Message-ID", msg.MessageID)
	writeHeader("In-Reply-To", msg.InReplyTo)
	if len(msg.References) > 0 {
		writeHeader("References", strings.Join(msg.References, " "))
	}
	writeHeader("MIME-Version", "1.0")
	for k, v := range msg.Headers {
		if strings.ContainsAny(k, "\r\n:") || strings.ContainsAny(v, "\r\n") {
			continue
		}
		writeHeader(k, v)
	}

	hasAttachments := len(msg.Attachments) > 0
	altBoundary := "alt_" + randomBoundary()
	alt := &bytes.Buffer{}
	aw := multipart.NewWriter(alt)
	_ = aw.SetBoundary(altBoundary)

	textHeader := textprotoHeader("text/plain; charset=utf-8", "quoted-printable")
	alt.WriteString(textHeader)
	qp := quotedprintable.NewWriter(alt)
	_, _ = qp.Write([]byte(msg.Text))
	_ = qp.Close()
	alt.WriteString("\r\n--" + altBoundary + "\r\n")

	htmlHeader := textprotoHeader("text/html; charset=utf-8", "quoted-printable")
	alt.WriteString(htmlHeader)
	qp = quotedprintable.NewWriter(alt)
	_, _ = qp.Write([]byte(msg.HTML))
	_ = qp.Close()
	alt.WriteString("\r\n--" + altBoundary + "--\r\n")

	if hasAttachments {
		mixedBoundary := "mix_" + randomBoundary()
		writeHeader("Content-Type", `multipart/mixed; boundary="`+mixedBoundary+`"`)
		root.WriteString("\r\n")
		mw := multipart.NewWriter(&root)
		_ = mw.SetBoundary(mixedBoundary)
		part, _ := mw.CreatePart(map[string][]string{"Content-Type": {`multipart/alternative; boundary="` + altBoundary + `"`}})
		_, _ = part.Write(alt.Bytes())
		for _, a := range msg.Attachments {
			if a.Filename == "" || int64(len(a.Data)) > 25<<20 {
				continue
			}
			ct := a.ContentType
			if ct == "" {
				ct = "application/octet-stream"
			}
			h := map[string][]string{
				"Content-Type":              {ct + `; name="` + sanitizeHeaderFilename(a.Filename) + `"`},
				"Content-Disposition":       {`attachment; filename="` + sanitizeHeaderFilename(a.Filename) + `"`},
				"Content-Transfer-Encoding": {"base64"},
			}
			part, err := mw.CreatePart(h)
			if err != nil {
				return nil, err
			}
			enc := base64.NewEncoder(base64.StdEncoding, &lineBreaker{w: part})
			_, _ = enc.Write(a.Data)
			_ = enc.Close()
			_, _ = part.Write([]byte("\r\n"))
		}
		_ = mw.Close()
	} else {
		writeHeader("Content-Type", `multipart/alternative; boundary="`+altBoundary+`"`)
		root.WriteString("\r\n")
		root.Write(alt.Bytes())
	}
	return root.Bytes(), nil
}

func textprotoHeader(contentType, encoding string) string {
	return "Content-Type: " + contentType + "\r\nContent-Transfer-Encoding: " + encoding + "\r\n\r\n"
}

type lineBreaker struct {
	w io.Writer
	n int
}

func (l *lineBreaker) Write(p []byte) (int, error) {
	const width = 76
	written := 0
	for len(p) > 0 {
		space := width - l.n
		if space <= 0 {
			if _, err := l.w.Write([]byte("\r\n")); err != nil {
				return written, err
			}
			l.n = 0
			space = width
		}
		if space > len(p) {
			space = len(p)
		}
		n, err := l.w.Write(p[:space])
		written += n
		l.n += n
		p = p[space:]
		if err != nil {
			return written, err
		}
	}
	return written, nil
}

func sanitizeHeaderFilename(name string) string {
	name = strings.ReplaceAll(name, `"`, "")
	name = strings.ReplaceAll(name, "\r", "")
	name = strings.ReplaceAll(name, "\n", "")
	if len(name) > 180 {
		name = name[:180]
	}
	return name
}

func randomBoundary() string {
	b := make([]byte, 12)
	_, _ = cryptoRandRead(b)
	return fmt.Sprintf("%x", b)
}

type mailAddress struct {
	Name    string
	Address string
}

func (a *mailAddress) String() string {
	if a.Name == "" {
		return a.Address
	}
	return mime.QEncoding.Encode("utf-8", a.Name) + " <" + a.Address + ">"
}
