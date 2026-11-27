package demo

import (
	"context"
	"fmt"

	"github.com/mailpilot-app/mailpilot/internal/store"
)

// SeedIfEmpty creates a small, isolated demo dataset. It is called only when
// the application was started with --demo. Existing demo data is preserved.
func SeedIfEmpty(ctx context.Context, st *store.Store) error {
	var existing int
	if err := st.QueryRow(ctx, `SELECT COUNT(*) FROM contacts`).Scan(&existing); err != nil {
		return err
	}
	if existing > 0 {
		return nil
	}
	company, err := st.CreateCompany(ctx, store.CompanyInput{
		Name: "ООО «Демо Трейд»", Industry: "Оптовая торговля", City: "Москва",
		Website: "https://demo.example", Description: "Синтетическая компания для демонстрации MailPilot.",
	})
	if err != nil {
		return fmt.Errorf("create demo company: %w", err)
	}
	contacts := []store.ContactInput{
		{FirstName: "Иван", LastName: "Петров", Position: "Директор по закупкам", CompanyID: &company.ID, Email: "ivan.petrov@demo.example", Phone: "+7 900 000-00-01", Source: "demo", PermissionStatus: "unknown", Tags: []string{"demo", "b2b"}, Notes: "Демонстрационный контакт."},
		{FirstName: "Анна", LastName: "Смирнова", Position: "Руководитель отдела", CompanyID: &company.ID, Email: "anna.smirnova@demo.example", Phone: "+7 900 000-00-02", Source: "demo", PermissionStatus: "unknown", Tags: []string{"demo", "vip"}},
		{FirstName: "Максим", LastName: "Орлов", Position: "Коммерческий директор", CompanyID: &company.ID, Email: "maxim.orlov@demo.example", Phone: "+7 900 000-00-03", Source: "demo", PermissionStatus: "unknown", Tags: []string{"demo"}},
	}
	ids := make([]int64, 0, len(contacts))
	for _, input := range contacts {
		contact, err := st.CreateContact(ctx, input)
		if err != nil {
			return fmt.Errorf("create demo contact: %w", err)
		}
		ids = append(ids, contact.ID)
	}
	template, err := st.CreateTemplate(ctx, store.TemplateInput{
		Name: "Демо: знакомство", Category: "Демо", Format: "multipart",
		Subject:  "{{first_name}}, короткое знакомство с MailPilot",
		BodyHTML: `<p>Здравствуйте, {{first_name}}!</p><p>Это демонстрационный шаблон. Здесь может быть короткое предложение для {{company_name}}.</p><p>Если тема неинтересна — ответьте «отпишите», и мы больше не напишем.</p><p>С уважением,<br>{{sender_name}}</p>`,
		BodyText: "Здравствуйте, {{first_name}}!\n\nЭто демонстрационный шаблон для {{company_name}}.\n\nЕсли тема неинтересна — ответьте «отпишите».",
	})
	if err != nil {
		return fmt.Errorf("create demo template: %w", err)
	}
	workflow, err := st.CreateWorkflow(ctx, store.WorkflowInput{
		Name: "Демо: знакомство + follow-up", Description: "Синтетический сценарий, не отправляется без подключённого аккаунта.", Status: "active",
		Nodes: []store.WorkflowNode{
			{Key: "start", Type: "start", ConfigJSON: "{}", X: 80, Y: 160},
			{Key: "send", Type: "send_email", ConfigJSON: fmt.Sprintf(`{"template_id":%d}`, template.ID), X: 300, Y: 160},
			{Key: "wait", Type: "wait", ConfigJSON: `{"days":3}`, X: 520, Y: 160},
			{Key: "end", Type: "end", ConfigJSON: "{}", X: 740, Y: 160},
		},
		Edges: []store.WorkflowEdge{
			{Key: "e1", Source: "start", Target: "send", ConditionJSON: "{}"},
			{Key: "e2", Source: "send", Target: "wait", ConditionJSON: "{}"},
			{Key: "e3", Source: "wait", Target: "end", ConditionJSON: "{}"},
		},
	})
	if err != nil {
		return fmt.Errorf("create demo workflow: %w", err)
	}
	_, err = st.CreateCampaign(ctx, store.CampaignInput{
		Name: "Демо: кампания без отправки", WorkflowID: &workflow.ID, TemplateID: &template.ID,
		ContactIDs: ids, Timezone: "Europe/Moscow",
	})
	if err != nil {
		return fmt.Errorf("create demo campaign: %w", err)
	}
	return nil
}
