package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/store"
)

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	data, err := s.buildDashboard(r.Context(), r)
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

type period struct {
	Name string
	From time.Time
	To   time.Time
	Loc  *time.Location
}

func (s *Server) periodFromRequest(ctx context.Context, r *http.Request) (period, error) {
	tz, _ := s.deps.Store.Setting(ctx, "profile.timezone")
	if tz == "" {
		tz = "Europe/Moscow"
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	name := r.URL.Query().Get("period")
	if name == "" {
		name = "7d"
	}
	var from, to time.Time
	switch name {
	case "today":
		from, to = startOfDay, startOfDay.AddDate(0, 0, 1)
	case "yesterday":
		from, to = startOfDay.AddDate(0, 0, -1), startOfDay
	case "7d":
		from, to = startOfDay.AddDate(0, 0, -6), startOfDay.AddDate(0, 0, 1)
	case "30d":
		from, to = startOfDay.AddDate(0, 0, -29), startOfDay.AddDate(0, 0, 1)
	case "month":
		from = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
		to = from.AddDate(0, 1, 0)
	case "quarter":
		q := (int(now.Month())-1)/3*3 + 1
		from = time.Date(now.Year(), time.Month(q), 1, 0, 0, 0, 0, loc)
		to = from.AddDate(0, 3, 0)
	case "year":
		from = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, loc)
		to = from.AddDate(1, 0, 0)
	case "custom":
		fromStr, toStr := r.URL.Query().Get("from"), r.URL.Query().Get("to")
		from, err = time.ParseInLocation("2006-01-02", fromStr, loc)
		if err != nil {
			return period{}, fmt.Errorf("invalid from date")
		}
		to, err = time.ParseInLocation("2006-01-02", toStr, loc)
		if err != nil {
			return period{}, fmt.Errorf("invalid to date")
		}
		to = to.AddDate(0, 0, 1)
		if to.Before(from) || to.Sub(from) > 366*24*time.Hour {
			return period{}, fmt.Errorf("invalid period range")
		}
	default:
		name = "7d"
		from, to = startOfDay.AddDate(0, 0, -6), startOfDay.AddDate(0, 0, 1)
	}
	if to.After(startOfDay.AddDate(0, 0, 2)) && name != "today" && name != "yesterday" {
		// Future portions are valid for planned series but the reported range
		// ends at the natural period boundary.
	}
	return period{Name: name, From: from, To: to, Loc: loc}, nil
}

func (s *Server) buildDashboard(ctx context.Context, r *http.Request) (*store.DashboardData, error) {
	p, err := s.periodFromRequest(ctx, r)
	if err != nil {
		return nil, err
	}
	fromS := p.From.UTC().Format(time.RFC3339Nano)
	toS := p.To.UTC().Format(time.RFC3339Nano)
	today := time.Now().In(p.Loc)
	todayStart := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, p.Loc)
	todayFrom := todayStart.UTC().Format(time.RFC3339Nano)
	todayTo := todayStart.AddDate(0, 0, 1).UTC().Format(time.RFC3339Nano)
	d := &store.DashboardData{
		Period: p.Name, From: p.From.Format(time.RFC3339), To: p.To.Format(time.RFC3339),
		KPI: map[string]float64{}, KPIDetail: map[string]string{}, Series: map[string][]store.MetricPoint{},
		Funnel: []store.FunnelStep{}, Campaigns: []store.CampaignComparison{}, RecentReplies: []store.InboxSummary{},
		Attention: []store.AccountHealth{}, Upcoming: []store.UpcomingSend{}, Events: []store.AuditEntry{},
	}
	db := s.deps.Store.DB
	count := func(query string, args ...any) int {
		var n int
		_ = db.QueryRowContext(ctx, query, args...).Scan(&n)
		return n
	}
	contactsTotal := count(`SELECT COUNT(*) FROM contacts WHERE archived_at IS NULL`)
	available := count(`SELECT COUNT(*) FROM contacts c WHERE c.archived_at IS NULL AND c.permission_status='granted'
		AND NOT EXISTS(SELECT 1 FROM suppression_list sl WHERE (sl.kind='email' AND sl.value=c.email)
		OR (sl.kind='domain' AND sl.value=substr(c.email,instr(c.email,'@')+1)))`)
	sentToday := count(`SELECT COUNT(*) FROM outbound_messages WHERE status='accepted' AND actual_at>=? AND actual_at<?`, todayFrom, todayTo)
	scheduledToday := count(`SELECT COUNT(*) FROM outbound_messages WHERE status IN ('pending','scheduled','ready','deferred') AND scheduled_at>=? AND scheduled_at<?`, todayFrom, todayTo)
	totalSent := count(`SELECT COUNT(*) FROM outbound_messages WHERE status='accepted'`)
	replies := count(`SELECT COUNT(*) FROM inbound_messages WHERE is_auto_reply=0 AND is_bounce=0 AND received_at>=? AND received_at<?`, fromS, toS)
	positive := count(`SELECT COUNT(*) FROM inbound_messages i JOIN reply_classifications rc ON rc.inbound_message_id=i.id
		WHERE i.received_at>=? AND i.received_at<? AND rc.category IN ('interested','question','request_for_proposal','need_more_information','meeting_request')`, fromS, toS)
	errors := count(`SELECT COUNT(*) FROM outbound_messages WHERE status IN ('failed','bounced') AND updated_at>=? AND updated_at<?`, fromS, toS)
	unsubs := count(`SELECT COUNT(*) FROM suppression_list WHERE reason IN ('unsubscribe','permission_withdrawn','complaint') AND created_at>=? AND created_at<?`, fromS, toS)
	activeCampaigns := count(`SELECT COUNT(*) FROM campaigns WHERE status IN ('running','scheduled','waiting')`)
	activeAccounts := count(`SELECT COUNT(*) FROM email_accounts WHERE enabled=1 AND status='connected'`)
	planned := count(`SELECT COUNT(*) FROM outbound_messages WHERE scheduled_at>=? AND scheduled_at<?`, fromS, toS)
	d.KPI["contacts_total"] = float64(contactsTotal)
	d.KPI["contacts_available"] = float64(available)
	d.KPI["sent_today"] = float64(sentToday)
	d.KPI["scheduled_today"] = float64(scheduledToday)
	d.KPI["total_sent"] = float64(totalSent)
	d.KPI["replies"] = float64(replies)
	d.KPI["positive"] = float64(positive)
	d.KPI["errors"] = float64(errors)
	d.KPI["unsubscribes"] = float64(unsubs)
	d.KPI["active_campaigns"] = float64(activeCampaigns)
	d.KPI["active_accounts"] = float64(activeAccounts)
	d.KPI["planned"] = float64(planned)
	if totalSent > 0 {
		d.KPI["reply_rate"] = float64(replies) / float64(totalSent) * 100
	} else {
		d.KPI["reply_rate"] = 0
	}
	if replies > 0 {
		d.KPI["interest_rate"] = float64(positive) / float64(replies) * 100
	} else {
		d.KPI["interest_rate"] = 0
	}
	d.KPIDetail["reply_rate"] = "ответы / принятые письма за всё время"
	d.KPIDetail["interest_rate"] = "положительные ответы / все ответы за период"
	d.KPIDetail["sent_today"] = "по фактическому времени принятия почтовым сервером"

	// Daily series aggregated in the user's timezone without N+1 queries.
	labels := []string{}
	idx := map[string]int{}
	for day := p.From; day.Before(p.To); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		idx[key] = len(labels)
		labels = append(labels, key)
	}
	series := map[string][]float64{
		"sent": make([]float64, len(labels)), "replies": make([]float64, len(labels)),
		"positive": make([]float64, len(labels)), "negative": make([]float64, len(labels)),
		"errors": make([]float64, len(labels)), "planned": make([]float64, len(labels)),
	}
	rows, err := db.QueryContext(ctx, `SELECT actual_at FROM outbound_messages WHERE status='accepted' AND actual_at>=? AND actual_at<?`, fromS, toS)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var at string
		if err := rows.Scan(&at); err != nil {
			rows.Close()
			return nil, err
		}
		if t, err := time.Parse(time.RFC3339Nano, at); err == nil {
			if i, ok := idx[t.In(p.Loc).Format("2006-01-02")]; ok {
				series["sent"][i]++
			}
		}
	}
	_ = rows.Close()
	rows, err = db.QueryContext(ctx, `SELECT COALESCE(o.scheduled_at,o.created_at) FROM outbound_messages o WHERE o.scheduled_at>=? AND o.scheduled_at<?`, fromS, toS)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var at string
		if err := rows.Scan(&at); err != nil {
			rows.Close()
			return nil, err
		}
		if t, err := time.Parse(time.RFC3339Nano, at); err == nil {
			if i, ok := idx[t.In(p.Loc).Format("2006-01-02")]; ok {
				series["planned"][i]++
			}
		}
	}
	_ = rows.Close()
	rows, err = db.QueryContext(ctx, `SELECT i.received_at, COALESCE(rc.category,'') FROM inbound_messages i
		LEFT JOIN reply_classifications rc ON rc.inbound_message_id=i.id
		WHERE i.is_auto_reply=0 AND i.is_bounce=0 AND i.received_at>=? AND i.received_at<?`, fromS, toS)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var at, category string
		if err := rows.Scan(&at, &category); err != nil {
			rows.Close()
			return nil, err
		}
		t, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			continue
		}
		i, ok := idx[t.In(p.Loc).Format("2006-01-02")]
		if !ok {
			continue
		}
		series["replies"][i]++
		switch category {
		case "interested", "question", "request_for_proposal", "need_more_information", "meeting_request":
			series["positive"][i]++
		case "not_interested", "unsubscribe", "complaint":
			series["negative"][i]++
		}
	}
	_ = rows.Close()
	rows, err = db.QueryContext(ctx, `SELECT updated_at FROM outbound_messages WHERE status IN ('failed','bounced') AND updated_at>=? AND updated_at<?`, fromS, toS)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var at string
		_ = rows.Scan(&at)
		if t, err := time.Parse(time.RFC3339Nano, at); err == nil {
			if i, ok := idx[t.In(p.Loc).Format("2006-01-02")]; ok {
				series["errors"][i]++
			}
		}
	}
	_ = rows.Close()
	for _, key := range []string{"sent", "replies", "positive", "negative", "errors", "planned"} {
		points := make([]store.MetricPoint, 0, len(labels))
		for i, label := range labels {
			points = append(points, store.MetricPoint{Date: label, Value: series[key][i]})
		}
		d.Series[key] = points
	}

	d.Funnel = []store.FunnelStep{
		{Label: "Контакты", Value: contactsTotal},
		{Label: "Доступны", Value: available},
		{Label: "Отправлено", Value: count(`SELECT COUNT(DISTINCT contact_id) FROM outbound_messages WHERE status='accepted' AND contact_id IS NOT NULL`)},
		{Label: "Ответили", Value: count(`SELECT COUNT(DISTINCT contact_id) FROM inbound_messages WHERE contact_id IS NOT NULL AND is_auto_reply=0 AND is_bounce=0`)},
		{Label: "Положительно", Value: count(`SELECT COUNT(DISTINCT i.contact_id) FROM inbound_messages i JOIN reply_classifications rc ON rc.inbound_message_id=i.id WHERE i.contact_id IS NOT NULL AND rc.category IN ('interested','question','request_for_proposal','need_more_information','meeting_request')`)},
	}

	rows, err = db.QueryContext(ctx, `SELECT c.id,c.name,
		(SELECT COUNT(*) FROM outbound_messages o WHERE o.campaign_id=c.id AND o.status='accepted') AS sent,
		(SELECT COUNT(DISTINCT i.contact_id) FROM inbound_messages i WHERE i.campaign_id=c.id AND i.is_auto_reply=0 AND i.is_bounce=0) AS replies,
		(SELECT COUNT(DISTINCT i.contact_id) FROM inbound_messages i JOIN reply_classifications rc ON rc.inbound_message_id=i.id
		 WHERE i.campaign_id=c.id AND rc.category IN ('interested','question','request_for_proposal','need_more_information','meeting_request')) AS positive,
		(SELECT COUNT(*) FROM outbound_messages o WHERE o.campaign_id=c.id AND o.status='bounced') AS bounced
		FROM campaigns c ORDER BY sent DESC LIMIT 8`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var cc store.CampaignComparison
		if err := rows.Scan(&cc.ID, &cc.Name, &cc.Sent, &cc.Replies, &cc.Positive, &cc.Bounced); err != nil {
			rows.Close()
			return nil, err
		}
		d.Campaigns = append(d.Campaigns, cc)
	}
	_ = rows.Close()

	rows, err = db.QueryContext(ctx, `SELECT i.id,COALESCE(i.from_name,''),i.from_email,COALESCE(i.subject,''),COALESCE(i.snippet,''),
		i.received_at,i.is_read,COALESCE(rc.category,'unknown'),i.account_id,i.contact_id,i.campaign_id,i.thread_id
		FROM inbound_messages i LEFT JOIN reply_classifications rc ON rc.inbound_message_id=i.id
		WHERE i.is_auto_reply=0 AND i.is_bounce=0 ORDER BY i.received_at DESC LIMIT 8`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var it store.InboxSummary
		if err := rows.Scan(&it.ID, &it.FromName, &it.FromEmail, &it.Subject, &it.Snippet, &it.ReceivedAt,
			&it.IsRead, &it.Category, &it.AccountID, &it.ContactID, &it.CampaignID, &it.ThreadID); err != nil {
			rows.Close()
			return nil, err
		}
		d.RecentReplies = append(d.RecentReplies, it)
	}
	_ = rows.Close()

	rows, err = db.QueryContext(ctx, `SELECT a.id,a.email,a.status,
		(SELECT score FROM account_health_snapshots h WHERE h.account_id=a.id ORDER BY id DESC LIMIT 1),
		(SELECT data_state FROM account_health_snapshots h WHERE h.account_id=a.id ORDER BY id DESC LIMIT 1),
		COALESCE(a.last_error,'')
		FROM email_accounts a WHERE a.status IN ('error','paused') OR a.last_error IS NOT NULL ORDER BY a.id LIMIT 8`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var a store.AccountHealth
		var score *int
		var state *string
		if err := rows.Scan(&a.AccountID, &a.Email, &a.Status, &score, &state, &a.Reason); err != nil {
			rows.Close()
			return nil, err
		}
		a.Score = score
		if state != nil {
			a.State = *state
		} else {
			a.State = "insufficient"
		}
		d.Attention = append(d.Attention, a)
	}
	_ = rows.Close()

	rows, err = db.QueryContext(ctx, `SELECT o.id,o.subject,o.to_email,COALESCE(o.scheduled_at,''),COALESCE(c.name,''),o.status
		FROM outbound_messages o LEFT JOIN campaigns c ON c.id=o.campaign_id
		WHERE o.status IN ('pending','scheduled','ready','deferred') ORDER BY o.scheduled_at LIMIT 8`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var u store.UpcomingSend
		if err := rows.Scan(&u.ID, &u.Subject, &u.ToEmail, &u.ScheduledAt, &u.Campaign, &u.Status); err != nil {
			rows.Close()
			return nil, err
		}
		d.Upcoming = append(d.Upcoming, u)
	}
	_ = rows.Close()

	rows, err = db.QueryContext(ctx, `SELECT id,action,COALESCE(entity_type,''),COALESCE(entity_id,0),details_json,created_at
		FROM audit_log ORDER BY id DESC LIMIT 10`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var e store.AuditEntry
		if err := rows.Scan(&e.ID, &e.Action, &e.Entity, &e.EntityID, &e.Details, &e.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		d.Events = append(d.Events, e)
	}
	_ = rows.Close()

	for _, status := range []string{"pending", "scheduled", "sending", "deferred", "failed"} {
		n := count(`SELECT COUNT(*) FROM outbound_messages WHERE status=?`, status)
		switch status {
		case "pending":
			d.Queue.Pending = n
		case "scheduled":
			d.Queue.Scheduled = n
		case "sending":
			d.Queue.Sending = n
		case "deferred":
			d.Queue.Deferred = n
		case "failed":
			d.Queue.Failed = n
		}
	}
	d.Queue.Unknown = count(`SELECT COUNT(*) FROM outbound_messages WHERE status='delivery_unknown'`)
	aiReq := count(`SELECT COUNT(*) FROM ai_usage WHERE created_at>=? AND created_at<?`, fromS, toS)
	var tokens int
	var cost float64
	_ = db.QueryRowContext(ctx, `SELECT COALESCE(SUM(prompt_tokens+completion_tokens),0),COALESCE(SUM(cost_usd),0)
		FROM ai_usage WHERE created_at>=? AND created_at<?`, fromS, toS).Scan(&tokens, &cost)
	d.AICost = store.AICostSummary{Requests: aiReq, Tokens: tokens, CostUSD: cost, CostKind: "estimated"}
	return d, nil
}

var _ = strconv.Itoa
var _ = strings.TrimSpace
