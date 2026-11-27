package imapsync

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-sasl"
)

type Config struct {
	Host       string
	Port       int
	Security   string // tls | starttls
	Username   string
	Password   string
	OAuthToken string
	AuthType   string
	Timeout    time.Duration
	TLSConfig  *tls.Config // test-only override; production uses verified TLS
}

type Folder struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type CheckResult struct {
	OK          bool     `json:"ok"`
	Stage       string   `json:"stage"`
	Message     string   `json:"message"`
	Folders     []Folder `json:"folders,omitempty"`
	UIDValidity uint32   `json:"uid_validity,omitempty"`
	Messages    uint32   `json:"messages,omitempty"`
}

type Client struct {
	cfg Config
	c   *imapclient.Client
}

func (cfg Config) addr() string {
	port := cfg.Port
	if port == 0 {
		port = 993
	}
	return net.JoinHostPort(cfg.Host, fmt.Sprint(port))
}

func (cfg Config) tlsConfig() *tls.Config {
	if cfg.TLSConfig != nil {
		return cfg.TLSConfig.Clone()
	}
	return &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}
}

func (cfg Config) dial(ctx context.Context) (*imapclient.Client, error) {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	opts := &imapclient.Options{
		TLSConfig: cfg.tlsConfig(),
		Dialer:    &net.Dialer{Timeout: timeout},
	}
	var c *imapclient.Client
	var err error
	switch cfg.Security {
	case "tls":
		c, err = imapclient.DialTLS(cfg.addr(), opts)
	case "starttls":
		c, err = imapclient.DialStartTLS(cfg.addr(), opts)
	default:
		return nil, errors.New("IMAP без TLS запрещён")
	}
	if err != nil {
		return nil, fmt.Errorf("connect IMAP: %w", err)
	}
	return c, nil
}

func (cfg Config) connect(ctx context.Context) (*imapclient.Client, error) {
	c, err := cfg.dial(ctx)
	if err != nil {
		return nil, err
	}
	if cfg.AuthType == "oauth_google" {
		if cfg.OAuthToken == "" {
			_ = c.Close()
			return nil, errors.New("OAuth token is missing")
		}
		if err := c.Authenticate(&xoauth2{username: cfg.Username, token: cfg.OAuthToken}); err != nil {
			_ = c.Close()
			return nil, fmt.Errorf("IMAP XOAUTH2: %w", err)
		}
	} else {
		if err := c.Login(cfg.Username, cfg.Password).Wait(); err != nil {
			_ = c.Close()
			return nil, fmt.Errorf("IMAP login: %w", err)
		}
	}
	return c, nil
}

func (cfg Config) Check(ctx context.Context) CheckResult {
	c, err := cfg.connect(ctx)
	if err != nil {
		return CheckResult{Stage: "auth", Message: err.Error()}
	}
	defer func() { _ = c.Logout().Wait(); _ = c.Close() }()
	selectData, err := c.Select("INBOX", nil).Wait()
	if err != nil {
		return CheckResult{Stage: "select", Message: err.Error()}
	}
	res := CheckResult{OK: true, Stage: "ready", Message: "IMAP-подключение и авторизация успешны",
		UIDValidity: selectData.UIDValidity, Messages: selectData.NumMessages}
	list, err := c.List("", "*", nil).Collect()
	if err != nil {
		res.Message = "IMAP работает, но список папок недоступен: " + err.Error()
		return res
	}
	for _, f := range list {
		res.Folders = append(res.Folders, Folder{Name: f.Mailbox, Path: f.Mailbox})
	}
	return res
}

func (cfg Config) Open(ctx context.Context) (*Client, error) {
	c, err := cfg.connect(ctx)
	if err != nil {
		return nil, err
	}
	return &Client{cfg: cfg, c: c}, nil
}

func (c *Client) Close() error {
	if c.c == nil {
		return nil
	}
	_ = c.c.Logout().Wait()
	return c.c.Close()
}

type RawMessage struct {
	UID       imap.UID
	Flags     []imap.Flag
	Size      int64
	Raw       []byte
	MessageID string
	InReplyTo []string
	Subject   string
	From      []imap.Address
	To        []imap.Address
	Cc        []imap.Address
	Date      time.Time
}

// FetchSince returns messages with UID greater than lastUID. It intentionally
// fetches full RFC822 messages because the application needs MIME attachments
// and searchable text. Callers must enforce per-message size limits.
func (c *Client) FetchSince(ctx context.Context, lastUID, expectedUIDValidity uint32, firstSyncLimit int) ([]RawMessage, uint32, error) {
	sel, err := c.c.Select("INBOX", nil).Wait()
	if err != nil {
		return nil, 0, fmt.Errorf("select INBOX: %w", err)
	}
	reset := expectedUIDValidity != 0 && sel.UIDValidity != expectedUIDValidity
	if reset {
		lastUID = 0
	}
	criteria := &imap.SearchCriteria{}
	if lastUID > 0 {
		criteria.UID = []imap.UIDSet{imap.UIDSetNum(imap.UID(lastUID + 1))}
	}
	search, err := c.c.UIDSearch(criteria, nil).Wait()
	if err != nil {
		return nil, sel.UIDValidity, fmt.Errorf("search: %w", err)
	}
	uids := search.AllUIDs()
	if len(uids) == 0 {
		return nil, sel.UIDValidity, nil
	}
	if lastUID == 0 && firstSyncLimit > 0 && len(uids) > firstSyncLimit {
		uids = uids[len(uids)-firstSyncLimit:]
	}
	set := imap.UIDSetNum(uids...)
	section := &imap.FetchItemBodySection{Peek: true}
	cmd := c.c.Fetch(set, &imap.FetchOptions{UID: true, Envelope: true, InternalDate: true, RFC822Size: true, Flags: true,
		BodySection: []*imap.FetchItemBodySection{section}})
	buffers, err := cmd.Collect()
	if err != nil {
		return nil, sel.UIDValidity, fmt.Errorf("fetch: %w", err)
	}
	out := make([]RawMessage, 0, len(buffers))
	for _, b := range buffers {
		body := b.FindBodySection(section)
		if len(body) == 0 {
			continue
		}
		if int64(len(body)) > 50<<20 {
			return nil, sel.UIDValidity, fmt.Errorf("message %d exceeds the 50 MB safety limit", b.UID)
		}
		m := RawMessage{UID: b.UID, Flags: b.Flags, Size: int64(len(body)), Raw: body, Date: b.InternalDate}
		if b.Envelope != nil {
			m.MessageID = b.Envelope.MessageID
			m.InReplyTo = b.Envelope.InReplyTo
			m.Subject = b.Envelope.Subject
			m.From = b.Envelope.From
			m.To = b.Envelope.To
			m.Cc = b.Envelope.Cc
			if !b.Envelope.Date.IsZero() {
				m.Date = b.Envelope.Date
			}
		}
		out = append(out, m)
	}
	return out, sel.UIDValidity, nil
}

type xoauth2 struct {
	username string
	token    string
}

func (a *xoauth2) Start() (string, []byte, error) {
	return "XOAUTH2", []byte("user=" + a.username + "\x01auth=Bearer " + a.token + "\x01\x01"), nil
}

func (a *xoauth2) Next(challenge []byte) ([]byte, error) {
	if len(challenge) > 0 {
		return nil, fmt.Errorf("XOAUTH2 rejected: %s", strings.TrimSpace(string(challenge)))
	}
	return nil, nil
}

var _ sasl.Client = (*xoauth2)(nil)
