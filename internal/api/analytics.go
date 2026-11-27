package api

import (
	"context"
	"encoding/csv"
	"fmt"
	"net/http"

	"github.com/xuri/excelize/v2"
)

type campaignAnalytics struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	Recipients       int     `json:"recipients"`
	Sent             int     `json:"sent"`
	Replies          int     `json:"replies"`
	Positive         int     `json:"positive"`
	Unsubscribes     int     `json:"unsubscribes"`
	Bounced          int     `json:"bounced"`
	Opens            int     `json:"opens"`
	Clicks           int     `json:"clicks"`
	ReplyRate        float64 `json:"reply_rate"`
	AvgResponseHours float64 `json:"avg_response_hours"`
}

type accountAnalytics struct {
	ID         int64  `json:"id"`
	Email      string `json:"email"`
	Sent       int    `json:"sent"`
	Replies    int    `json:"replies"`
	Bounced    int    `json:"bounced"`
	Errors     int    `json:"errors"`
	DailyLimit int    `json:"daily_limit"`
	Health     *int   `json:"health"`
}

type abAnalytics struct {
	Variant   string  `json:"variant"`
	Sent      int     `json:"sent"`
	Replies   int     `json:"replies"`
	Positive  int     `json:"positive"`
	ReplyRate float64 `json:"reply_rate"`
}

type templateAnalytics struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Used         int    `json:"used"`
	Replies      int    `json:"replies"`
	Positive     int    `json:"positive"`
	Unsubscribes int    `json:"unsubscribes"`
}

type analyticsData struct {
	Period    string              `json:"period"`
	Campaigns []campaignAnalytics `json:"campaigns"`
	Accounts  []accountAnalytics  `json:"accounts"`
	Templates []templateAnalytics `json:"templates"`
	AB        []abAnalytics       `json:"ab"`
	Tracking  struct {
		Opens     int `json:"opens"`
		Clicks    int `json:"clicks"`
		BotOpens  int `json:"bot_opens"`
		BotClicks int `json:"bot_clicks"`
	} `json:"tracking"`
	AI struct {
		Requests         int      `json:"requests"`
		PromptTokens     int      `json:"prompt_tokens"`
		CompletionTokens int      `json:"completion_tokens"`
		CostUSD          float64  `json:"cost_usd"`
		Models           []string `json:"models"`
	} `json:"ai"`
}

func (s *Server) analytics(ctxOrg context.Context, r *http.Request) (*analyticsData, error) {
	p, err := s.periodFromRequest(ctxOrg, r)
	if err != nil {
		return nil, err
	}
	fromS := p.From.UTC().Format("2006-01-02T15:04:05.000Z")
	toS := p.To.UTC().Format("2006-01-02T15:04:05.000Z")
	out := &analyticsData{Period: p.Name, Campaigns: []campaignAnalytics{}, Accounts: []accountAnalytics{}, Templates: []templateAnalytics{}, AB: []abAnalytics{}}
	out.AI.Models = []string{}
	rows, err := s.deps.Store.DB.QueryContext(ctxOrg, `SELECT c.id,c.name,
		(SELECT COUNT(*) FROM campaign_contacts cc WHERE cc.campaign_id=c.id),
		(SELECT COUNT(*) FROM outbound_messages o WHERE o.campaign_id=c.id AND o.status='accepted' AND o.actual_at>=? AND o.actual_at<?),
		(SELECT COUNT(DISTINCT i.contact_id) FROM inbound_messages i WHERE i.campaign_id=c.id AND i.is_auto_reply=0 AND i.is_bounce=0 AND i.received_at>=? AND i.received_at<?),
		(SELECT COUNT(DISTINCT i.contact_id) FROM inbound_messages i JOIN reply_classifications rc ON rc.inbound_message_id=i.id WHERE i.campaign_id=c.id AND rc.category IN ('interested','question','request_for_proposal','need_more_information','meeting_request') AND i.received_at>=? AND i.received_at<?),
		(SELECT COUNT(DISTINCT i.contact_id) FROM inbound_messages i JOIN reply_classifications rc ON rc.inbound_message_id=i.id WHERE i.campaign_id=c.id AND rc.category IN ('unsubscribe','complaint') AND i.received_at>=? AND i.received_at<?),
		(SELECT COUNT(*) FROM outbound_messages o WHERE o.campaign_id=c.id AND o.status='bounced' AND o.updated_at>=? AND o.updated_at<?),
		(SELECT COUNT(*) FROM tracking_events te JOIN outbound_messages o ON o.id=te.message_id WHERE o.campaign_id=c.id AND te.event_type='open' AND te.is_probably_bot=0 AND te.created_at>=? AND te.created_at<?),
		(SELECT COUNT(*) FROM tracking_events te JOIN outbound_messages o ON o.id=te.message_id WHERE o.campaign_id=c.id AND te.event_type='click' AND te.is_probably_bot=0 AND te.created_at>=? AND te.created_at<?)
		FROM campaigns c WHERE c.status <> 'archived' ORDER BY c.id DESC`, fromS, toS, fromS, toS, fromS, toS, fromS, toS, fromS, toS, fromS, toS, fromS, toS)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c campaignAnalytics
		if err := rows.Scan(&c.ID, &c.Name, &c.Recipients, &c.Sent, &c.Replies, &c.Positive, &c.Unsubscribes, &c.Bounced, &c.Opens, &c.Clicks); err != nil {
			rows.Close()
			return nil, err
		}
		if c.Sent > 0 {
			c.ReplyRate = float64(c.Replies) / float64(c.Sent) * 100
		}
		_ = s.deps.Store.QueryRow(ctxOrg, `SELECT COALESCE(AVG((julianday(first_reply)-julianday(first_sent))*24),0) FROM (
			SELECT i.campaign_id,i.contact_id,MIN(i.received_at) AS first_reply,
			(SELECT MIN(o.actual_at) FROM outbound_messages o WHERE o.campaign_id=i.campaign_id AND o.contact_id=i.contact_id AND o.status='accepted') AS first_sent
			FROM inbound_messages i WHERE i.campaign_id=? AND i.is_auto_reply=0 AND i.is_bounce=0 AND i.received_at>=? AND i.received_at<?
			GROUP BY i.campaign_id,i.contact_id) WHERE first_sent IS NOT NULL`, c.ID, fromS, toS).Scan(&c.AvgResponseHours)
		out.Campaigns = append(out.Campaigns, c)
	}
	_ = rows.Close()

	rows, err = s.deps.Store.DB.QueryContext(ctxOrg, `SELECT a.id,a.email,a.daily_limit,
		(SELECT COUNT(*) FROM outbound_messages o WHERE o.account_id=a.id AND o.status='accepted' AND o.actual_at>=? AND o.actual_at<?),
		(SELECT COUNT(DISTINCT i.contact_id) FROM inbound_messages i WHERE i.account_id=a.id AND i.is_auto_reply=0 AND i.is_bounce=0 AND i.received_at>=? AND i.received_at<?),
		(SELECT COUNT(*) FROM outbound_messages o WHERE o.account_id=a.id AND o.status='bounced' AND o.updated_at>=? AND o.updated_at<?),
		(SELECT COUNT(*) FROM outbound_messages o WHERE o.account_id=a.id AND o.status IN ('failed','delivery_unknown') AND o.updated_at>=? AND o.updated_at<?),
		(SELECT score FROM account_health_snapshots h WHERE h.account_id=a.id ORDER BY h.id DESC LIMIT 1)
		FROM email_accounts a ORDER BY a.email`, fromS, toS, fromS, toS, fromS, toS, fromS, toS)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var a accountAnalytics
		var health *int
		if err := rows.Scan(&a.ID, &a.Email, &a.DailyLimit, &a.Sent, &a.Replies, &a.Bounced, &a.Errors, &health); err != nil {
			rows.Close()
			return nil, err
		}
		a.Health = health
		out.Accounts = append(out.Accounts, a)
	}
	_ = rows.Close()

	rows, err = s.deps.Store.DB.QueryContext(ctxOrg, `SELECT t.id,t.name,
		(SELECT COUNT(*) FROM outbound_messages o JOIN template_versions tv ON tv.id=o.template_version_id WHERE tv.template_id=t.id AND o.status='accepted' AND o.actual_at>=? AND o.actual_at<?),
		(SELECT COUNT(DISTINCT i.contact_id) FROM inbound_messages i JOIN outbound_messages o ON o.campaign_id=i.campaign_id AND o.contact_id=i.contact_id JOIN template_versions tv ON tv.id=o.template_version_id WHERE tv.template_id=t.id AND i.is_auto_reply=0 AND i.is_bounce=0 AND i.received_at>=? AND i.received_at<?),
		(SELECT COUNT(DISTINCT i.contact_id) FROM inbound_messages i JOIN reply_classifications rc ON rc.inbound_message_id=i.id JOIN outbound_messages o ON o.campaign_id=i.campaign_id AND o.contact_id=i.contact_id JOIN template_versions tv ON tv.id=o.template_version_id WHERE tv.template_id=t.id AND rc.category IN ('interested','question','request_for_proposal','need_more_information','meeting_request') AND i.received_at>=? AND i.received_at<?)
		FROM templates t ORDER BY t.name`, fromS, toS, fromS, toS, fromS, toS)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var t templateAnalytics
		if err := rows.Scan(&t.ID, &t.Name, &t.Used, &t.Replies, &t.Positive); err != nil {
			rows.Close()
			return nil, err
		}
		out.Templates = append(out.Templates, t)
	}
	_ = rows.Close()

	abRows, err := s.deps.Store.DB.QueryContext(ctxOrg, `SELECT o.variant,
		COUNT(*),
		COUNT(DISTINCT CASE WHEN i.id IS NOT NULL THEN i.contact_id END),
		COUNT(DISTINCT CASE WHEN rc.category IN ('interested','question','request_for_proposal','need_more_information','meeting_request') THEN i.contact_id END)
		FROM outbound_messages o
		LEFT JOIN inbound_messages i ON i.campaign_id=o.campaign_id AND i.contact_id=o.contact_id
			AND i.is_auto_reply=0 AND i.is_bounce=0 AND i.received_at>=? AND i.received_at<?
		LEFT JOIN reply_classifications rc ON rc.inbound_message_id=i.id
		WHERE o.variant IN ('A','B') AND o.status='accepted' AND o.actual_at>=? AND o.actual_at<?
		GROUP BY o.variant ORDER BY o.variant`, fromS, toS, fromS, toS)
	if err == nil {
		for abRows.Next() {
			var item abAnalytics
			if abRows.Scan(&item.Variant, &item.Sent, &item.Replies, &item.Positive) == nil {
				if item.Sent > 0 {
					item.ReplyRate = float64(item.Replies) / float64(item.Sent) * 100
				}
				out.AB = append(out.AB, item)
			}
		}
		_ = abRows.Close()
	}

	tracking := s.deps.Store.TrackingTotals(ctxOrg, fromS, toS)
	out.Tracking.Opens = tracking.Opens
	out.Tracking.Clicks = tracking.Clicks
	out.Tracking.BotOpens = tracking.BotOpens
	out.Tracking.BotClicks = tracking.BotClicks

	var promptTokens, completionTokens int
	_ = s.deps.Store.QueryRow(ctxOrg, `SELECT COUNT(*),COALESCE(SUM(prompt_tokens),0),COALESCE(SUM(completion_tokens),0),COALESCE(SUM(cost_usd),0)
		FROM ai_usage WHERE created_at>=? AND created_at<?`, fromS, toS).Scan(&out.AI.Requests, &promptTokens, &completionTokens, &out.AI.CostUSD)
	out.AI.PromptTokens = promptTokens
	out.AI.CompletionTokens = completionTokens
	modelRows, _ := s.deps.Store.DB.QueryContext(ctxOrg, `SELECT DISTINCT model FROM ai_usage WHERE created_at>=? AND created_at<?`, fromS, toS)
	if modelRows != nil {
		for modelRows.Next() {
			var model string
			if modelRows.Scan(&model) == nil {
				out.AI.Models = append(out.AI.Models, model)
			}
		}
		_ = modelRows.Close()
	}
	return out, nil
}

func (s *Server) handleAnalytics(w http.ResponseWriter, r *http.Request) {
	data, err := s.analytics(r.Context(), r)
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, data)
}

func (s *Server) handleAnalyticsExport(w http.ResponseWriter, r *http.Request) {
	data, err := s.analytics(r.Context(), r)
	if err != nil {
		writeInternal(w, err)
		return
	}
	format := r.URL.Query().Get("format")
	if format == "xlsx" {
		s.exportAnalyticsXLSX(w, data)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="mailpilot-analytics.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	_ = cw.Write([]string{"campaign", "recipients", "sent", "replies", "positive", "unsubscribes", "bounced", "reply_rate", "avg_response_hours"})
	for _, c := range data.Campaigns {
		_ = cw.Write([]string{c.Name, fmt.Sprint(c.Recipients), fmt.Sprint(c.Sent), fmt.Sprint(c.Replies), fmt.Sprint(c.Positive), fmt.Sprint(c.Unsubscribes), fmt.Sprint(c.Bounced), fmt.Sprintf("%.2f", c.ReplyRate), fmt.Sprintf("%.2f", c.AvgResponseHours)})
	}
	_ = cw.Write([]string{})
	_ = cw.Write([]string{"account", "sent", "replies", "bounced", "errors", "daily_limit", "health"})
	for _, a := range data.Accounts {
		health := ""
		if a.Health != nil {
			health = fmt.Sprint(*a.Health)
		}
		_ = cw.Write([]string{a.Email, fmt.Sprint(a.Sent), fmt.Sprint(a.Replies), fmt.Sprint(a.Bounced), fmt.Sprint(a.Errors), fmt.Sprint(a.DailyLimit), health})
	}
	cw.Flush()
}

func (s *Server) exportAnalyticsXLSX(w http.ResponseWriter, data *analyticsData) {
	f := excelize.NewFile()
	defer f.Close()
	_ = f.SetSheetName("Sheet1", "Campaigns")
	headers := []string{"Campaign", "Recipients", "Sent", "Replies", "Positive", "Unsubscribes", "Bounced", "Reply rate", "Avg response hours"}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue("Campaigns", cell, h)
	}
	for row, c := range data.Campaigns {
		values := []any{c.Name, c.Recipients, c.Sent, c.Replies, c.Positive, c.Unsubscribes, c.Bounced, c.ReplyRate, c.AvgResponseHours}
		for col, value := range values {
			cell, _ := excelize.CoordinatesToCellName(col+1, row+2)
			_ = f.SetCellValue("Campaigns", cell, value)
		}
	}
	_, _ = f.NewSheet("Accounts")
	_ = f.SetCellValue("Accounts", "A1", "Account")
	_ = f.SetCellValue("Accounts", "B1", "Sent")
	_ = f.SetCellValue("Accounts", "C1", "Replies")
	_ = f.SetCellValue("Accounts", "D1", "Bounced")
	_ = f.SetCellValue("Accounts", "E1", "Errors")
	_ = f.SetCellValue("Accounts", "F1", "Health")
	for row, a := range data.Accounts {
		_ = f.SetCellValue("Accounts", fmt.Sprintf("A%d", row+2), a.Email)
		_ = f.SetCellValue("Accounts", fmt.Sprintf("B%d", row+2), a.Sent)
		_ = f.SetCellValue("Accounts", fmt.Sprintf("C%d", row+2), a.Replies)
		_ = f.SetCellValue("Accounts", fmt.Sprintf("D%d", row+2), a.Bounced)
		_ = f.SetCellValue("Accounts", fmt.Sprintf("E%d", row+2), a.Errors)
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="mailpilot-analytics.xlsx"`)
	if err := f.Write(w); err != nil {
		writeInternal(w, err)
	}
}
