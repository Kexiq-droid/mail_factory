package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/mailer"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

func (s *Server) handleMailSync(w http.ResponseWriter, r *http.Request) {
	if s.deps.Mail == nil {
		writeError(w, http.StatusServiceUnavailable, "mail_unavailable", "Почтовый сервис не инициализирован.")
		return
	}
	var in struct {
		AccountID int64 `json:"account_id"`
	}
	if r.ContentLength > 0 {
		_ = decodeJSON(r, &in)
	}
	if in.AccountID > 0 {
		report, err := s.deps.Mail.SyncAccount(r.Context(), in.AccountID)
		if err != nil {
			writeError(w, http.StatusBadGateway, "sync_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, report)
		return
	}
	reports, err := s.deps.Mail.SyncAll(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, "sync_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": reports})
}

func (s *Server) handleMailInbox(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if page < 1 {
		page = 1
	}
	if size <= 0 || size > 200 {
		size = 50
	}
	folder := r.URL.Query().Get("folder")
	if folder == "" {
		folder = "inbox"
	}
	if folder == "sent" {
		s.mailSent(w, r, page, size)
		return
	}
	where := []string{"i.is_deleted=0"}
	args := []any{}
	switch folder {
	case "inbox":
		where = append(where, "i.is_archived=0", "i.is_spam=0")
	case "unread":
		where = append(where, "i.is_read=0", "i.is_archived=0", "i.is_spam=0")
	case "replies":
		where = append(where, "i.campaign_id IS NOT NULL")
	case "archived":
		where = append(where, "i.is_archived=1")
	case "spam":
		where = append(where, "i.is_spam=1")
	case "all":
	default:
		where = append(where, "i.is_archived=0", "i.is_spam=0")
	}
	if accountID, _ := strconv.ParseInt(r.URL.Query().Get("account_id"), 10, 64); accountID > 0 {
		where = append(where, "i.account_id=?")
		args = append(args, accountID)
	}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		where = append(where, "(i.subject LIKE ? OR i.from_email LIKE ? OR i.body_text LIKE ?)")
		like := "%" + q + "%"
		args = append(args, like, like, like)
	}
	clause := strings.Join(where, " AND ")
	var total int
	if err := s.deps.Store.QueryRow(r.Context(), `SELECT COUNT(*) FROM inbound_messages i WHERE `+clause, args...).Scan(&total); err != nil {
		writeInternal(w, err)
		return
	}
	rows, err := s.deps.Store.DB.QueryContext(r.Context(), `SELECT i.id,COALESCE(i.from_name,''),i.from_email,COALESCE(i.subject,''),
		COALESCE(i.snippet,''),i.received_at,i.is_read,COALESCE(rc.category,'unknown'),i.account_id,i.contact_id,i.campaign_id,i.thread_id
		FROM inbound_messages i LEFT JOIN reply_classifications rc ON rc.inbound_message_id=i.id
		WHERE `+clause+` ORDER BY i.received_at DESC LIMIT ? OFFSET ?`, append(args, size, (page-1)*size)...)
	if err != nil {
		writeInternal(w, err)
		return
	}
	defer rows.Close()
	items := []store.InboxSummary{}
	unread := 0
	for rows.Next() {
		var item store.InboxSummary
		if err := rows.Scan(&item.ID, &item.FromName, &item.FromEmail, &item.Subject, &item.Snippet, &item.ReceivedAt,
			&item.IsRead, &item.Category, &item.AccountID, &item.ContactID, &item.CampaignID, &item.ThreadID); err != nil {
			writeInternal(w, err)
			return
		}
		if !item.IsRead {
			unread++
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "unread": unread, "page": page, "page_size": size})
}

func (s *Server) mailSent(w http.ResponseWriter, r *http.Request, page, size int) {
	var total int
	_ = s.deps.Store.QueryRow(r.Context(), `SELECT COUNT(*) FROM outbound_messages WHERE status IN ('accepted','sending','delivery_unknown')`).Scan(&total)
	rows, err := s.deps.Store.DB.QueryContext(r.Context(), `SELECT id,COALESCE(campaign_id,0),COALESCE(contact_id,0),account_id,to_email,subject,
		COALESCE(actual_at,''),status,COALESCE(last_error,''),message_id
		FROM outbound_messages WHERE status IN ('accepted','sending','delivery_unknown') ORDER BY id DESC LIMIT ? OFFSET ?`, size, (page-1)*size)
	if err != nil {
		writeInternal(w, err)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, campaign, contact, accountID int64
		var to, subject, at, status, lastError, messageID string
		if err := rows.Scan(&id, &campaign, &contact, &accountID, &to, &subject, &at, &status, &lastError, &messageID); err != nil {
			writeInternal(w, err)
			return
		}
		items = append(items, map[string]any{"id": id, "campaign_id": campaign, "contact_id": contact, "account_id": accountID,
			"to_email": to, "subject": subject, "actual_at": at, "status": status, "last_error": lastError, "message_id": messageID})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page, "page_size": size, "unread": 0})
}

func (s *Server) handleMailMessage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var m map[string]any
	var accountID, folderID int64
	var thread, contact, campaign sql.NullInt64
	var messageID, inReplyTo, refs, fromEmail, fromName, toJSON, ccJSON, subject, bodyText, bodyHTML, snippet, received string
	var isRead, isArchived, isSpam, isDeleted, auto, bounce bool
	var folder string
	var rawPath sql.NullString
	err = s.deps.Store.QueryRow(r.Context(), `SELECT account_id,folder_id,thread_id,message_id,COALESCE(in_reply_to,''),references_json,
		from_email,COALESCE(from_name,''),to_json,cc_json,COALESCE(subject,''),body_text,body_html,COALESCE(snippet,''),received_at,
		is_read,is_archived,is_spam,is_deleted,is_auto_reply,is_bounce,folder,raw_path,contact_id,campaign_id
		FROM inbound_messages WHERE id=?`, id).Scan(&accountID, &folderID, &thread, &messageID, &inReplyTo, &refs, &fromEmail, &fromName,
		&toJSON, &ccJSON, &subject, &bodyText, &bodyHTML, &snippet, &received, &isRead, &isArchived, &isSpam, &isDeleted,
		&auto, &bounce, &folder, &rawPath, &contact, &campaign)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "not_found", "Письмо не найдено.")
		return
	}
	if err != nil {
		writeInternal(w, err)
		return
	}
	category, confidence, source, reason := "", 0.0, "", ""
	_ = s.deps.Store.QueryRow(r.Context(), `SELECT category,COALESCE(confidence,0),source,COALESCE(reason,'') FROM reply_classifications WHERE inbound_message_id=?`, id).
		Scan(&category, &confidence, &source, &reason)
	var contactName, contactEmail, campaignName string
	if contact.Valid {
		_ = s.deps.Store.QueryRow(r.Context(), `SELECT COALESCE(first_name||' '||last_name,''),email FROM contacts WHERE id=?`, contact.Int64).Scan(&contactName, &contactEmail)
	}
	if campaign.Valid {
		_ = s.deps.Store.QueryRow(r.Context(), `SELECT name FROM campaigns WHERE id=?`, campaign.Int64).Scan(&campaignName)
	}
	attachmentRows, _ := s.deps.Store.DB.QueryContext(r.Context(), `SELECT id,filename,content_type,size,is_inline FROM mail_attachments WHERE inbound_message_id=?`, id)
	attachments := []map[string]any{}
	if attachmentRows != nil {
		for attachmentRows.Next() {
			var aid, size int64
			var filename, ct string
			var inline bool
			if attachmentRows.Scan(&aid, &filename, &ct, &size, &inline) == nil {
				attachments = append(attachments, map[string]any{"id": aid, "filename": filename, "content_type": ct, "size": size, "is_inline": inline, "url": fmt.Sprintf("/api/mail/attachments/%d", aid)})
			}
		}
		_ = attachmentRows.Close()
	}
	m = map[string]any{
		"id": id, "account_id": accountID, "folder_id": folderID, "message_id": messageID, "in_reply_to": inReplyTo,
		"references": refs, "from_email": fromEmail, "from_name": fromName, "to": toJSON, "cc": ccJSON,
		"subject": subject, "body_text": bodyText, "body_html": bodyHTML, "snippet": snippet, "received_at": received,
		"is_read": isRead, "is_archived": isArchived, "is_spam": isSpam, "is_deleted": isDeleted,
		"is_auto_reply": auto, "is_bounce": bounce, "folder": folder, "raw_path": rawPath.String,
		"thread_id": thread, "contact_id": contact, "campaign_id": campaign,
		"contact":        map[string]any{"id": contact.Int64, "name": contactName, "email": contactEmail},
		"campaign":       campaignName,
		"classification": map[string]any{"category": category, "confidence": confidence, "source": source, "reason": reason},
		"attachments":    attachments,
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleMailRead(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r)
	var in struct {
		Read bool `json:"read"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if _, err := s.deps.Store.Exec(r.Context(), `UPDATE inbound_messages SET is_read=? WHERE id=?`, in.Read, id); err != nil {
		writeInternal(w, err)
		return
	}
	_, _ = s.deps.Store.Exec(r.Context(), `UPDATE mail_threads SET unread_count=(SELECT COUNT(*) FROM inbound_messages WHERE thread_id=mail_threads.id AND is_read=0) WHERE id=(SELECT thread_id FROM inbound_messages WHERE id=?)`, id)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMailArchive(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r)
	var in struct {
		Archived bool `json:"archived"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	_, err := s.deps.Store.Exec(r.Context(), `UPDATE inbound_messages SET is_archived=? WHERE id=?`, in.Archived, id)
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMailDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r)
	_, err := s.deps.Store.Exec(r.Context(), `UPDATE inbound_messages SET is_deleted=1 WHERE id=?`, id)
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMailClassify(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r)
	var in struct {
		Category string `json:"category"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	allowed := map[string]bool{"interested": true, "question": true, "request_for_proposal": true, "need_more_information": true,
		"meeting_request": true, "not_interested": true, "unsubscribe": true, "automatic_reply": true, "out_of_office": true,
		"bounce": true, "complaint": true, "unknown": true}
	if !allowed[in.Category] {
		writeError(w, http.StatusBadRequest, "invalid_category", "Неизвестная категория.")
		return
	}
	_, err := s.deps.Store.Exec(r.Context(), `INSERT INTO reply_classifications(inbound_message_id,category,reason,confidence,source,manual_override)
		VALUES(?,?,'Ручная классификация',1,'manual',1) ON CONFLICT(inbound_message_id) DO UPDATE SET category=excluded.category,
		reason=excluded.reason,confidence=1,source='manual',manual_override=1`, id, in.Category)
	if err != nil {
		writeInternal(w, err)
		return
	}
	var contactID, campaignID sql.NullInt64
	var fromEmail string
	_ = s.deps.Store.QueryRow(r.Context(), `SELECT contact_id,campaign_id,from_email FROM inbound_messages WHERE id=?`, id).Scan(&contactID, &campaignID, &fromEmail)
	if in.Category == "unsubscribe" || in.Category == "complaint" {
		_, _ = s.deps.Store.AddSuppression(r.Context(), store.SuppressionInput{Kind: "email", Value: fromEmail, Reason: in.Category, Source: "manual_classification", Note: "Ручная классификация входящего письма"})
		_, _ = s.deps.Store.Exec(r.Context(), `UPDATE contacts SET permission_status='withdrawn',status_id=(SELECT id FROM contact_statuses WHERE slug='unsubscribed'),updated_at=? WHERE id=?`, store.NowUTC(), contactID.Int64)
		if campaignID.Valid && contactID.Valid {
			_ = s.deps.Store.CancelPendingForContact(r.Context(), campaignID.Int64, contactID.Int64)
			_, _ = s.deps.Store.Exec(r.Context(), `UPDATE campaign_contacts SET state='stopped',updated_at=? WHERE campaign_id=? AND contact_id=?`, store.NowUTC(), campaignID.Int64, contactID.Int64)
		}
	}
	s.deps.Store.Audit(r.Context(), "reply.classified", "inbound", id, fmt.Sprintf(`{"category":%q}`, in.Category))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMailAttachment(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r)
	var path, filename, contentType string
	if err := s.deps.Store.QueryRow(r.Context(), `SELECT storage_path,filename,content_type FROM mail_attachments WHERE id=?`, id).Scan(&path, &filename, &contentType); err != nil {
		writeStoreError(w, err)
		return
	}
	abs, err := s.deps.Dirs.SafeJoin(s.deps.Dirs.Root, path)
	if err != nil {
		writeError(w, http.StatusForbidden, "invalid_path", "Некорректный путь вложения.")
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "Файл вложения не найден.")
		return
	}
	defer f.Close()
	info, _ := f.Stat()
	if info != nil && info.Size() > 30<<20 {
		writeError(w, http.StatusBadRequest, "too_large", "Вложение слишком велико.")
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	w.Header().Set("Cache-Control", "private, max-age=60")
	http.ServeContent(w, r, filename, info.ModTime(), f)
}

func (s *Server) handleMailReply(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MessageID     int64   `json:"message_id"`
		BodyHTML      string  `json:"body_html"`
		BodyText      string  `json:"body_text"`
		AttachmentIDs []int64 `json:"attachment_ids"`
		UploadIDs     []int64 `json:"upload_ids"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	var accountID int64
	var fromEmail, subject, inboundMessageID, refsJSON string
	var contactID, campaignID, threadID sql.NullInt64
	if err := s.deps.Store.QueryRow(r.Context(), `SELECT account_id,from_email,COALESCE(subject,''),message_id,
		references_json,contact_id,campaign_id,thread_id FROM inbound_messages WHERE id=?`, in.MessageID).
		Scan(&accountID, &fromEmail, &subject, &inboundMessageID, &refsJSON, &contactID, &campaignID, &threadID); err != nil {
		writeStoreError(w, err)
		return
	}
	account, secret, err := s.deps.Store.AccountForSend(r.Context(), accountID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	messageID := fmt.Sprintf("<%d-%d@mailpilot.local>", in.MessageID, time.Now().UnixNano())
	subject = "Re: " + strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(subject, "Re:"), "re:"))
	text := in.BodyText
	htmlBody := store.SanitizeEmailHTML(in.BodyHTML)
	if strings.TrimSpace(htmlBody) == "" {
		htmlBody = "<p>" + strings.ReplaceAll(html.EscapeString(text), "\n", "<br>") + "</p>"
	}
	if account.Signature != "" {
		text += "\n\n--\n" + account.Signature
		htmlBody += "<p>--<br>" + strings.ReplaceAll(html.EscapeString(account.Signature), "\n", "<br>") + "</p>"
	}
	var refs []string
	_ = json.Unmarshal([]byte(refsJSON), &refs)
	if inboundMessageID != "" {
		refs = append(refs, inboundMessageID)
	}
	attachments, attachmentsJSON, attErr := s.loadMailAttachments(r.Context(), in.AttachmentIDs, in.UploadIDs)
	if attErr != nil {
		writeStoreError(w, attErr)
		return
	}
	sender := mailer.Account{
		Email: account.Email, DisplayName: account.DisplayName, Username: account.Username,
		AuthType: account.AuthType, SMTPHost: account.SMTPHost, SMTPPort: account.SMTPPort,
		Security: account.SMTPSecurity, Timeout: 30 * time.Second,
	}
	if account.AuthType == "oauth_google" {
		sender.OAuthToken = secret
	} else {
		sender.Password = secret
	}
	result := sender.Send(r.Context(), mailer.Message{
		From: account.Email, FromName: account.DisplayName, To: fromEmail, Subject: subject,
		HTML: htmlBody, Text: text, MessageID: messageID, InReplyTo: inboundMessageID, References: refs,
		Attachments: attachments,
	})
	if result.Err != nil {
		writeError(w, http.StatusBadGateway, "smtp_error", result.Err.Error())
		return
	}
	now := store.NowUTC()
	refsOut, _ := json.Marshal(refs)
	_, err = s.deps.Store.Exec(r.Context(), `INSERT INTO outbound_messages(idempotency_key,campaign_id,contact_id,account_id,thread_id,kind,
		to_email,from_email,subject,body_html,body_text,attachments_json,headers_json,message_id,in_reply_to,references_json,
		status,actual_at,scheduled_at,attempts)
		VALUES(?,?,?,?,?,'transactional',?,?,?,?,?,?,'{}',?,?,?,'accepted',?,?,1)`,
		fmt.Sprintf("reply:%d:%d", in.MessageID, time.Now().UnixNano()), campaignID, contactID, accountID, threadID,
		fromEmail, account.Email, subject, htmlBody, text, string(attachmentsJSON), messageID, inboundMessageID, string(refsOut), now, now)
	if err != nil {
		writeInternal(w, err)
		return
	}
	if threadID.Valid {
		_, _ = s.deps.Store.Exec(r.Context(), `UPDATE mail_threads SET last_message_at=? WHERE id=?`, now, threadID.Int64)
	}
	s.deps.Store.MarkComposeAttachmentsUsed(r.Context(), in.UploadIDs)
	s.deps.Store.IncrementUsage(r.Context(), accountID, "outbound")
	s.deps.Store.Audit(r.Context(), "mail.replied", "inbound", in.MessageID, "{}")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "accepted": result.Accepted, "message_id": messageID})
}

func (s *Server) handleMailCompose(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AccountID     int64   `json:"account_id"`
		To            string  `json:"to"`
		Subject       string  `json:"subject"`
		BodyHTML      string  `json:"body_html"`
		BodyText      string  `json:"body_text"`
		ContactID     *int64  `json:"contact_id"`
		CampaignID    *int64  `json:"campaign_id"`
		AttachmentIDs []int64 `json:"attachment_ids"`
		UploadIDs     []int64 `json:"upload_ids"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	to, err := store.NormalizeEmail(in.To)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_email", err.Error())
		return
	}
	account, secret, err := s.deps.Store.AccountForSend(r.Context(), in.AccountID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	messageID := fmt.Sprintf("<compose-%d@mailpilot.local>", time.Now().UnixNano())
	text := in.BodyText
	htmlBody := store.SanitizeEmailHTML(in.BodyHTML)
	if strings.TrimSpace(htmlBody) == "" {
		htmlBody = "<p>" + strings.ReplaceAll(html.EscapeString(text), "\n", "<br>") + "</p>"
	}
	if account.Signature != "" {
		text += "\n\n--\n" + account.Signature
		htmlBody += "<p>--<br>" + strings.ReplaceAll(html.EscapeString(account.Signature), "\n", "<br>") + "</p>"
	}
	attachments, attachmentsJSON, attErr := s.loadMailAttachments(r.Context(), in.AttachmentIDs, in.UploadIDs)
	if attErr != nil {
		writeStoreError(w, attErr)
		return
	}
	sender := mailer.Account{
		Email: account.Email, DisplayName: account.DisplayName, Username: account.Username,
		AuthType: account.AuthType, SMTPHost: account.SMTPHost, SMTPPort: account.SMTPPort,
		Security: account.SMTPSecurity, Timeout: 30 * time.Second,
	}
	if account.AuthType == "oauth_google" {
		sender.OAuthToken = secret
	} else {
		sender.Password = secret
	}
	result := sender.Send(r.Context(), mailer.Message{
		From: account.Email, FromName: account.DisplayName, To: to, Subject: in.Subject,
		HTML: htmlBody, Text: text, MessageID: messageID, Attachments: attachments,
	})
	if result.Err != nil {
		writeError(w, http.StatusBadGateway, "smtp_error", result.Err.Error())
		return
	}
	now := store.NowUTC()
	_, err = s.deps.Store.Exec(r.Context(), `INSERT INTO outbound_messages(idempotency_key,campaign_id,contact_id,account_id,kind,
		to_email,from_email,subject,body_html,body_text,attachments_json,headers_json,message_id,references_json,status,actual_at,scheduled_at,attempts)
		VALUES(?,?,?,?,'transactional',?,?,?,?,?,?,'{}',?,'[]','accepted',?,?,1)`,
		fmt.Sprintf("compose:%d", time.Now().UnixNano()), in.CampaignID, in.ContactID, in.AccountID, to, account.Email,
		in.Subject, htmlBody, text, attachmentsJSON, messageID, now, now)
	if err != nil {
		writeInternal(w, err)
		return
	}
	s.deps.Store.MarkComposeAttachmentsUsed(r.Context(), in.UploadIDs)
	s.deps.Store.IncrementUsage(r.Context(), in.AccountID, "outbound")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message_id": messageID})
}

var _ = filepath.Separator
