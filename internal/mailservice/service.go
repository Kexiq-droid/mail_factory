package mailservice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-message/mail"
	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/net/html/charset"

	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/imapsync"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

type Publisher interface {
	Publish(eventType string, data any)
}

type Service struct {
	store     *store.Store
	dirs      config.Dirs
	publisher Publisher
	mu        sync.Mutex
	syncing   map[int64]bool
	ctx       context.Context
	cancel    context.CancelFunc
}

type SyncReport struct {
	AccountID  int64  `json:"account_id"`
	Account    string `json:"account"`
	Fetched    int    `json:"fetched"`
	Saved      int    `json:"saved"`
	Replies    int    `json:"replies"`
	Suppressed int    `json:"suppressed"`
	Reset      bool   `json:"uid_validity_reset"`
	Error      string `json:"error,omitempty"`
}

type parsedMail struct {
	MessageID   string
	InReplyTo   string
	References  []string
	From        mail.Address
	To          []*mail.Address
	Cc          []*mail.Address
	Subject     string
	Text        string
	HTML        string
	Date        time.Time
	Headers     map[string]string
	AutoReply   bool
	Bounce      bool
	Attachments []parsedAttachment
}

type parsedAttachment struct {
	Filename    string
	ContentType string
	Data        []byte
	Inline      bool
	ContentID   string
}

func New(st *store.Store, dirs config.Dirs, publisher Publisher) *Service {
	return &Service{store: st, dirs: dirs, publisher: publisher, syncing: map[int64]bool{}}
}

func (s *Service) Start(ctx context.Context) {
	s.ctx, s.cancel = context.WithCancel(ctx)
	go func() {
		timer := time.NewTimer(45 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-timer.C:
				eCtx, cancel := context.WithTimeout(s.ctx, 4*time.Minute)
				_, _ = s.SyncAll(eCtx)
				cancel()
				timer.Reset(3 * time.Minute)
			}
		}
	}()
}

func (s *Service) Stop() {
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *Service) SyncAll(ctx context.Context) ([]SyncReport, error) {
	accounts, err := s.store.EmailAccounts(ctx)
	if err != nil {
		return nil, err
	}
	reports := []SyncReport{}
	for _, account := range accounts {
		if !account.Enabled || account.Status == "paused" || account.AuthType == "oauth_google" {
			continue
		}
		report, err := s.SyncAccount(ctx, account.ID)
		if err != nil {
			slog.Warn("mail sync failed", "account", account.Email, "error", err)
			continue
		}
		reports = append(reports, report)
	}
	return reports, nil
}

func (s *Service) SyncAccount(ctx context.Context, accountID int64) (SyncReport, error) {
	s.mu.Lock()
	if s.syncing[accountID] {
		s.mu.Unlock()
		return SyncReport{AccountID: accountID, Error: "sync already running"}, nil
	}
	s.syncing[accountID] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.syncing, accountID)
		s.mu.Unlock()
	}()
	report := SyncReport{AccountID: accountID}
	account, secret, err := s.store.AccountForSend(ctx, accountID)
	if err != nil {
		return report, err
	}
	report.Account = account.Email
	if account.AuthType == "oauth_google" {
		return report, errors.New("OAuth IMAP sync is not configured")
	}
	var uidValidity uint32
	var lastUID uint32
	err = s.store.QueryRow(ctx, `SELECT COALESCE(uid_validity,0),last_uid FROM imap_sync_state WHERE account_id=? AND folder='INBOX'`, accountID).Scan(&uidValidity, &lastUID)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if err != nil {
		return report, err
	}
	cfg := imapsync.Config{
		Host: account.IMAPHost, Port: account.IMAPPort, Security: account.IMAPSecurity,
		Username: account.Username, Password: secret, AuthType: account.AuthType, Timeout: 25 * time.Second,
	}
	client, err := cfg.Open(ctx)
	if err != nil {
		_ = s.store.UpdateAccountCheck(ctx, accountID, false, "IMAP sync: "+err.Error())
		return report, err
	}
	defer client.Close()
	rawMessages, newValidity, err := client.FetchSince(ctx, lastUID, uidValidity, 200)
	if err != nil {
		_ = s.store.UpdateAccountCheck(ctx, accountID, false, "IMAP sync: "+err.Error())
		return report, err
	}
	report.Reset = uidValidity != 0 && newValidity != uidValidity
	report.Fetched = len(rawMessages)
	maxUID := lastUID
	if report.Reset {
		maxUID = 0
	}
	for _, raw := range rawMessages {
		if uint32(raw.UID) > maxUID {
			maxUID = uint32(raw.UID)
		}
		saved, reply, suppressed, err := s.saveRaw(ctx, account, raw)
		if err != nil {
			slog.Warn("cannot save inbound message", "account", account.Email, "uid", raw.UID, "error", err)
			continue
		}
		if saved {
			report.Saved++
		}
		if reply {
			report.Replies++
		}
		if suppressed {
			report.Suppressed++
		}
	}
	now := store.NowUTC()
	_, err = s.store.Exec(ctx, `INSERT INTO imap_sync_state(account_id,folder,uid_validity,last_uid,last_synced_at,error)
		VALUES(?,'INBOX',?,?,?,'')
		ON CONFLICT(account_id,folder) DO UPDATE SET uid_validity=excluded.uid_validity,last_uid=excluded.last_uid,
		last_synced_at=excluded.last_synced_at,error=''`, accountID, newValidity, maxUID, now)
	if err != nil {
		return report, err
	}
	_, _ = s.store.Exec(ctx, `UPDATE email_accounts SET last_sync_at=?,last_error='',status=CASE WHEN status='error' THEN 'connected' ELSE status END,
		updated_at=? WHERE id=?`, now, now, accountID)
	_, _ = s.store.Exec(ctx, `INSERT OR IGNORE INTO mail_folders(account_id,name,path,role,uid_validity) VALUES(?,'Входящие','INBOX','inbox',?)`, accountID, newValidity)
	s.publisher.Publish("mail", map[string]any{"action": "synced", "account_id": accountID, "saved": report.Saved})
	return report, nil
}

func (s *Service) saveRaw(ctx context.Context, account *store.EmailAccount, raw imapsync.RawMessage) (bool, bool, bool, error) {
	parsed, err := parseMessage(raw.Raw)
	if err != nil {
		return false, false, false, err
	}
	if parsed.MessageID == "" {
		sum := sha256.Sum256(raw.Raw)
		parsed.MessageID = "<" + hex.EncodeToString(sum[:]) + "@mailpilot.local>"
	}
	messageID := normalizeMsgID(parsed.MessageID)
	var existing int
	_ = s.store.QueryRow(ctx, `SELECT COUNT(*) FROM inbound_messages WHERE account_id=? AND message_id=?`, account.ID, messageID).Scan(&existing)
	if existing > 0 {
		return false, false, false, nil
	}
	hash := shortHash(messageID)
	rawRel := filepath.ToSlash(filepath.Join("attachments", "inbound", fmt.Sprint(account.ID), hash+".eml"))
	rawAbs, err := s.dirs.SafeJoin(s.dirs.Root, rawRel)
	if err == nil {
		_ = os.MkdirAll(filepath.Dir(rawAbs), 0o700)
		_ = os.WriteFile(rawAbs, raw.Raw, 0o600)
	}
	threadID, replyTo, campaignID, contactID, err := s.resolveThread(ctx, account.ID, parsed)
	if err != nil {
		return false, false, false, err
	}
	category, reason, confidence := classify(parsed)
	received := parsed.Date
	if received.IsZero() {
		received = raw.Date
	}
	if received.IsZero() {
		received = time.Now()
	}
	fromName := parsed.From.Name
	fromEmail := strings.ToLower(parsed.From.Address)
	toJSON, _ := json.Marshal(addressStrings(parsed.To))
	ccJSON, _ := json.Marshal(addressStrings(parsed.Cc))
	refsJSON, _ := json.Marshal(parsed.References)
	var folderID int64
	_ = s.store.QueryRow(ctx, `SELECT id FROM mail_folders WHERE account_id=? AND path='INBOX'`, account.ID).Scan(&folderID)
	if folderID == 0 {
		res, _ := s.store.Exec(ctx, `INSERT INTO mail_folders(account_id,name,path,role) VALUES(?,'Входящие','INBOX','inbox')`, account.ID)
		folderID, _ = res.LastInsertId()
	}
	res, err := s.store.Exec(ctx, `INSERT INTO inbound_messages(account_id,thread_id,folder_id,message_id,in_reply_to,references_json,
		from_email,from_name,to_json,cc_json,subject,body_text,body_html,snippet,received_at,is_auto_reply,is_bounce,
		folder,uid,uid_validity,raw_path,contact_id,campaign_id)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,'INBOX',?,?,?,?,?)`,
		account.ID, threadID, folderID, messageID, normalizeMsgID(parsed.InReplyTo), string(refsJSON),
		fromEmail, fromName, string(toJSON), string(ccJSON), parsed.Subject, parsed.Text, parsed.HTML,
		snippet(parsed.Text, parsed.HTML), received.UTC().Format("2006-01-02T15:04:05.000Z"),
		parsed.AutoReply, parsed.Bounce, raw.UID, 0, rawRel, contactID, campaignID)
	if err != nil {
		return false, false, false, err
	}
	inboundID, _ := res.LastInsertId()
	for _, attachment := range parsed.Attachments {
		s.saveAttachment(ctx, inboundID, account.ID, hash, attachment)
	}
	_, _ = s.store.Exec(ctx, `INSERT INTO reply_classifications(inbound_message_id,category,reason,confidence,source)
		VALUES(?,?,?,?,'rules') ON CONFLICT(inbound_message_id) DO UPDATE SET category=excluded.category,reason=excluded.reason,confidence=excluded.confidence`,
		inboundID, category, reason, confidence)
	_, _ = s.store.Exec(ctx, `UPDATE mail_threads SET last_message_at=?,unread_count=unread_count+CASE WHEN ? THEN 0 ELSE 1 END,
		contact_id=COALESCE(contact_id,?),campaign_id=COALESCE(campaign_id,?) WHERE id=?`,
		received.UTC().Format("2006-01-02T15:04:05.000Z"), parsed.AutoReply || parsed.Bounce, contactID, campaignID, threadID)
	_, _ = s.store.Exec(ctx, `UPDATE contacts SET last_interaction_at=?,updated_at=? WHERE id=?`, received.UTC().Format("2006-01-02T15:04:05.000Z"), store.NowUTC(), contactID)
	_, _ = s.store.Exec(ctx, `UPDATE email_accounts SET last_sync_at=? WHERE id=?`, store.NowUTC(), account.ID)
	isHumanReply := replyTo && !parsed.AutoReply && !parsed.Bounce
	if contactID > 0 && isHumanReply {
		_, _ = s.store.Exec(ctx, `UPDATE contacts SET status_id=(SELECT id FROM contact_statuses WHERE slug='replied'),
			last_interaction_at=?,updated_at=? WHERE id=? AND status_id IN (SELECT id FROM contact_statuses WHERE slug IN ('new','ready','in_campaign','sent','awaiting_reply'))`,
			received.UTC().Format("2006-01-02T15:04:05.000Z"), store.NowUTC(), contactID)
	}
	if campaignID > 0 && contactID > 0 && (isHumanReply || category == "unsubscribe") {
		_, _ = s.store.Exec(ctx, `UPDATE campaign_contacts SET state='replied',updated_at=? WHERE campaign_id=? AND contact_id=?`,
			store.NowUTC(), campaignID, contactID)
		_ = s.store.CancelPendingForContact(ctx, campaignID, contactID)
		_, _ = s.store.Exec(ctx, `INSERT INTO notifications(type,title,body,entity_type,entity_id) VALUES('reply','Новый ответ клиента',?,?,?)`,
			fromEmail+": "+parsed.Subject, "inbound", inboundID)
		s.publisher.Publish("notifications", map[string]any{"type": "reply"})
	}
	suppressed := false
	if category == "unsubscribe" || category == "complaint" {
		if fromEmail != "" {
			_, _ = s.store.Exec(ctx, `INSERT INTO suppression_list(kind,value,reason,source,note) VALUES('email',?,?,'inbound','Автоматически из входящего ответа')
				ON CONFLICT(kind,value) DO NOTHING`, fromEmail, category)
			_, _ = s.store.Exec(ctx, `UPDATE contacts SET permission_status='withdrawn',status_id=(SELECT id FROM contact_statuses WHERE slug='unsubscribed'),updated_at=? WHERE id=?`, store.NowUTC(), contactID)
			suppressed = true
		}
	}
	s.publisher.Publish("mail", map[string]any{"action": "inbound", "id": inboundID})
	return true, isHumanReply, suppressed, nil
}

func (s *Service) resolveThread(ctx context.Context, accountID int64, parsed *parsedMail) (int64, bool, int64, int64, error) {
	var campaignID, contactID, threadID int64
	replyTo := false
	candidates := append([]string{parsed.InReplyTo}, parsed.References...)
	for _, candidate := range candidates {
		candidate = normalizeMsgID(candidate)
		if candidate == "" {
			continue
		}
		var outboundID int64
		var outCampaign, outContact, outThread sql.NullInt64
		err := s.store.QueryRow(ctx, `SELECT id,campaign_id,contact_id,thread_id FROM outbound_messages WHERE message_id=? LIMIT 1`, candidate).
			Scan(&outboundID, &outCampaign, &outContact, &outThread)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, false, 0, 0, err
		}
		replyTo = true
		if outCampaign.Valid {
			campaignID = outCampaign.Int64
		}
		if outContact.Valid {
			contactID = outContact.Int64
		}
		if outThread.Valid {
			threadID = outThread.Int64
		}
		break
	}
	if contactID == 0 {
		from := strings.ToLower(parsed.From.Address)
		_ = s.store.QueryRow(ctx, `SELECT c.id FROM contacts c WHERE c.email=? COLLATE NOCASE
			UNION SELECT ce.contact_id FROM contact_emails ce WHERE ce.email=? COLLATE NOCASE LIMIT 1`, from, from).Scan(&contactID)
	}
	if threadID > 0 {
		return threadID, replyTo, campaignID, contactID, nil
	}
	root := normalizeMsgID(parsed.InReplyTo)
	if root == "" && len(parsed.References) > 0 {
		root = normalizeMsgID(parsed.References[0])
	}
	if root == "" {
		root = normalizeMsgID(parsed.MessageID)
	}
	if root == "" {
		root = fmt.Sprintf("<thread-%d-%d@mailpilot.local>", accountID, time.Now().UnixNano())
	}
	subject := threadSubject(parsed.Subject)
	var existing int64
	err := s.store.QueryRow(ctx, `SELECT id FROM mail_threads WHERE account_id=? AND thread_key=?`, accountID, root).Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		res, err := s.store.Exec(ctx, `INSERT INTO mail_threads(account_id,thread_key,subject,contact_id,campaign_id,last_message_at)
			VALUES(?,?,?,?,?,?)`, accountID, root, subject, nullID(contactID), nullID(campaignID), store.NowUTC())
		if err != nil {
			return 0, replyTo, campaignID, contactID, err
		}
		existing, _ = res.LastInsertId()
	} else if err != nil {
		return 0, replyTo, campaignID, contactID, err
	}
	return existing, replyTo, campaignID, contactID, nil
}

func (s *Service) saveAttachment(ctx context.Context, inboundID, accountID int64, hash string, attachment parsedAttachment) {
	if len(attachment.Data) == 0 || len(attachment.Data) > 25<<20 {
		return
	}
	name := safeFilename(attachment.Filename)
	if name == "" {
		name = "attachment.bin"
	}
	rel := filepath.ToSlash(filepath.Join("attachments", "inbound", fmt.Sprint(accountID), hash, name))
	abs, err := s.dirs.SafeJoin(s.dirs.Root, rel)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return
	}
	if err := os.WriteFile(abs, attachment.Data, 0o600); err != nil {
		return
	}
	sum := sha256.Sum256(attachment.Data)
	_, _ = s.store.Exec(ctx, `INSERT INTO mail_attachments(inbound_message_id,filename,content_type,size,storage_path,checksum,is_inline,content_id)
		VALUES(?,?,?,?,?,?,?,?)`, inboundID, name, attachment.ContentType, len(attachment.Data), rel,
		hex.EncodeToString(sum[:]), attachment.Inline, attachment.ContentID)
}

func parseMessage(raw []byte) (*parsedMail, error) {
	reader, err := mail.CreateReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	out := &parsedMail{Headers: map[string]string{}}
	out.MessageID, _ = reader.Header.MessageID()
	out.InReplyTo, _ = reader.Header.Text("In-Reply-To")
	out.InReplyTo = firstMsgID(out.InReplyTo)
	out.References, _ = reader.Header.MsgIDList("References")
	out.Subject, _ = reader.Header.Subject()
	if from, err := reader.Header.AddressList("From"); err == nil && len(from) > 0 {
		out.From = *from[0]
	}
	out.To, _ = reader.Header.AddressList("To")
	out.Cc, _ = reader.Header.AddressList("Cc")
	if date, err := reader.Header.Date(); err == nil {
		out.Date = date
	}
	for _, key := range []string{"Auto-Submitted", "X-Autoreply", "X-Autorespond", "Precedence", "Return-Path", "Content-Type"} {
		out.Headers[key] = reader.Header.Get(key)
	}
	lowerSubject := strings.ToLower(out.Subject)
	auto := false
	if value := strings.ToLower(reader.Header.Get("Auto-Submitted")); value != "" && value != "no" {
		auto = true
	}
	for _, marker := range []string{"автоответ", "automatic reply", "auto-reply", "out of office", "не в офисе", "absence"} {
		if strings.Contains(lowerSubject, marker) {
			auto = true
		}
	}
	out.AutoReply = auto
	bounce := false
	if strings.Contains(strings.ToLower(out.From.Address), "mailer-daemon") || strings.Contains(strings.ToLower(out.From.Address), "postmaster") {
		bounce = true
	}
	for _, marker := range []string{"delivery status notification", "undelivered mail", "mail delivery failed", "returned mail", "возврат письма"} {
		if strings.Contains(lowerSubject, marker) {
			bounce = true
		}
	}
	if strings.Contains(strings.ToLower(reader.Header.Get("Content-Type")), "multipart/report") {
		bounce = true
	}
	out.Bounce = bounce
	totalAttachment := 0
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			break
		}
		switch header := part.Header.(type) {
		case *mail.InlineHeader:
			contentType, _, _ := header.ContentType()
			body, _ := io.ReadAll(io.LimitReader(part.Body, 5<<20))
			body = decodeText(body, contentType)
			switch {
			case strings.HasPrefix(contentType, "text/html"):
				if out.HTML == "" {
					out.HTML = sanitizeHTML(string(body))
				}
			case strings.HasPrefix(contentType, "text/plain"):
				if out.Text == "" {
					out.Text = string(body)
				}
			}
		case *mail.AttachmentHeader:
			filename, _ := header.Filename()
			contentType, _, _ := header.ContentType()
			data, _ := io.ReadAll(io.LimitReader(part.Body, 25<<20))
			totalAttachment += len(data)
			if totalAttachment > 40<<20 {
				break
			}
			out.Attachments = append(out.Attachments, parsedAttachment{
				Filename: filename, ContentType: contentType, Data: data,
				Inline:    strings.Contains(strings.ToLower(header.Get("Content-Disposition")), "inline"),
				ContentID: strings.Trim(header.Get("Content-Id"), "<>"),
			})
		}
	}
	if out.Text == "" {
		out.Text = stripHTML(out.HTML)
	}
	if out.HTML == "" && out.Text != "" {
		out.HTML = "<p>" + strings.ReplaceAll(html.EscapeString(out.Text), "\n", "<br>") + "</p>"
	}
	return out, nil
}

func decodeText(body []byte, contentType string) []byte {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return body
	}
	charsetName := params["charset"]
	if charsetName == "" {
		return body
	}
	reader, err := charset.NewReaderLabel(charsetName, bytes.NewReader(body))
	if err != nil {
		return body
	}
	decoded, err := io.ReadAll(io.LimitReader(reader, 10<<20))
	if err != nil {
		return body
	}
	return decoded
}

var emailPolicy = func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowStandardURLs()
	p.AllowAttrs("href", "title").OnElements("a")
	p.AllowAttrs("src", "alt", "width", "height").OnElements("img")
	p.AllowElements("p", "br", "strong", "b", "em", "i", "u", "s", "ul", "ol", "li", "h1", "h2", "h3", "h4",
		"table", "thead", "tbody", "tfoot", "tr", "td", "th", "blockquote", "div", "span", "hr", "pre", "code", "a", "img")
	p.AllowAttrs("colspan", "rowspan").OnElements("td", "th")
	return p
}()

func sanitizeHTML(raw string) string { return emailPolicy.Sanitize(raw) }

func stripHTML(raw string) string {
	replacer := strings.NewReplacer("<br>", "\n", "<br/>", "\n", "</p>", "\n")
	text := replacer.Replace(raw)
	var out strings.Builder
	inTag := false
	for _, r := range text {
		switch r {
		case '<':
			inTag = true
		case '>':
			inTag = false
		default:
			if !inTag {
				out.WriteRune(r)
			}
		}
	}
	return strings.TrimSpace(html.UnescapeString(out.String()))
}

func snippet(text, htmlBody string) string {
	value := text
	if strings.TrimSpace(value) == "" {
		value = stripHTML(htmlBody)
	}
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) > 180 {
		return string(runes[:180]) + "…"
	}
	return value
}

func classify(m *parsedMail) (string, string, float64) {
	subject := strings.ToLower(m.Subject)
	body := strings.ToLower(m.Text)
	text := subject + "\n" + body
	if m.Bounce {
		return "bounce", "DSN/возврат по заголовкам или отправителю", 0.95
	}
	if m.AutoReply {
		for _, marker := range []string{"out of office", "не в офисе", "отпуск", "vacation", "absence"} {
			if strings.Contains(text, marker) {
				return "out_of_office", "Автоответ: вне офиса", 0.9
			}
		}
		return "automatic_reply", "Заголовки или тема указывают на автоответ", 0.9
	}
	unsubscribe := []string{"отпиш", "unsubscribe", "уберите меня", "не пишите", "прекратите рассылку", "отказ от рассылки"}
	for _, marker := range unsubscribe {
		if strings.Contains(text, marker) {
			return "unsubscribe", "Найдено явное указание отказа от рассылки", 0.9
		}
	}
	notInterested := []string{"не интерес", "не актуаль", "не нужно", "спасибо, нет", "not interested", "no thanks"}
	for _, marker := range notInterested {
		if strings.Contains(text, marker) {
			return "not_interested", "Получатель сообщил об отсутствии интереса", 0.8
		}
	}
	meeting := []string{"встрет", "созвон", "zoom", "календар", "meeting", "call"}
	for _, marker := range meeting {
		if strings.Contains(text, marker) {
			return "meeting_request", "Запрос встречи или звонка", 0.7
		}
	}
	rfp := []string{"коммерческ", "предложен", "стоимост", "цены", "смет", "proposal", "quote", "pricing"}
	for _, marker := range rfp {
		if strings.Contains(text, marker) {
			return "request_for_proposal", "Запрос коммерческого предложения или цен", 0.75
		}
	}
	interested := []string{"интересно", "расскажите", "подробнее", "давайте обсудим", "sounds interesting", "tell me more"}
	for _, marker := range interested {
		if strings.Contains(text, marker) {
			return "interested", "Получатель выразил интерес", 0.7
		}
	}
	if strings.Contains(text, "?") {
		return "question", "В письме есть вопрос", 0.55
	}
	return "unknown", "Детерминированные правила не дали уверенной классификации", 0.2
}

func normalizeMsgID(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "<>")
	if value == "" {
		return ""
	}
	return "<" + value + ">"
}

func firstMsgID(value string) string {
	fields := strings.Fields(value)
	if len(fields) > 0 {
		return fields[0]
	}
	return value
}

func threadSubject(subject string) string {
	subject = strings.TrimSpace(subject)
	for {
		lower := strings.ToLower(subject)
		trimmed := false
		for _, prefix := range []string{"re:", "fw:", "fwd:", "ответ:", "пересл:"} {
			if strings.HasPrefix(lower, prefix) {
				subject = strings.TrimSpace(subject[len(prefix):])
				trimmed = true
				break
			}
		}
		if !trimmed {
			break
		}
	}
	return subject
}

func addressStrings(addresses []*mail.Address) []string {
	out := make([]string, 0, len(addresses))
	for _, address := range addresses {
		if address != nil {
			out = append(out, address.Address)
		}
	}
	return out
}

func safeFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"|?*`, r) {
			return -1
		}
		return r
	}, name)
	if len(name) > 160 {
		name = name[:160]
	}
	return strings.TrimSpace(name)
}

func shortHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:12])
}

func nullID(value int64) any {
	if value <= 0 {
		return nil
	}
	return value
}
