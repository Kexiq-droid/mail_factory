import { chromium } from '../frontend/node_modules/@playwright/test/index.mjs'
import fs from 'node:fs/promises'

const launch = process.argv[2]
if (!launch) {
  console.error('usage: node scripts/screenshots.mjs <launch-url>')
  process.exit(2)
}
const origin = new URL(launch).origin
await fs.mkdir('screenshots', { recursive: true })
const browser = await chromium.launch({ channel: 'msedge', headless: true })
const context = await browser.newContext({ viewport: { width: 1440, height: 900 } })
const page = await context.newPage()
const errors = []
page.on('pageerror', (error) => errors.push(`${page.url()}: ${error.message}`))
page.on('console', (message) => {
  if (message.type() === 'error') errors.push(`${page.url()}: ${message.text()}`)
})
await page.goto(launch, { waitUntil: 'networkidle' })
await page.waitForTimeout(500)
const skip = page.getByText('Пропустить настройку', { exact: true })
if (await skip.isVisible().catch(() => false)) {
  await skip.click()
  await page.waitForTimeout(1500)
}
await seed(page)
const routes = [
  ['dashboard', '/'],
  ['contacts', '/contacts'],
  ['companies', '/companies'],
  ['templates', '/templates'],
  ['campaigns', '/campaigns'],
  ['workflows', '/workflows'],
  ['mail', '/mail'],
  ['accounts', '/accounts'],
  ['deliverability', '/deliverability'],
  ['scheduler', '/scheduler'],
  ['analytics', '/analytics'],
  ['ai', '/ai'],
  ['settings', '/settings'],
  ['notifications', '/notifications'],
]
for (const [name, path] of routes) {
  await page.goto(origin + path, { waitUntil: 'networkidle' })
  await page.waitForTimeout(650)
  await page.screenshot({ path: `screenshots/${name}.png`, fullPage: false })
  console.log('shot', name)
}
console.log(JSON.stringify({ errors }, null, 2))
await browser.close()

async function seed(page) {
  await page.evaluate(async () => {
    const bootstrap = await (await fetch('/api/bootstrap')).json()
    const csrf = bootstrap.csrf_token
    const request = async (path, body, method = 'POST') => {
      const response = await fetch(path, {
        method,
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
        body: JSON.stringify(body),
      })
      if (!response.ok) throw new Error(`${path}: ${response.status} ${await response.text()}`)
      return response.json()
    }
    const contacts = await (await fetch('/api/contacts?page_size=1')).json()
    if (contacts.total > 0) return
    const options = await (await fetch('/api/options')).json()
    const ready = options.statuses.find((status) => status.slug === 'ready') ?? options.statuses[0]
    const contacted = options.statuses.find((status) => status.slug === 'sent') ?? ready
    const replied = options.statuses.find((status) => status.slug === 'replied') ?? ready
    const company = await request('/api/companies', {
      name: 'Северная механика', inn: '7701234567', industry: 'Промышленное оборудование',
      website: 'https://severnaya.example', country: 'Россия', city: 'Санкт-Петербург',
      address: 'Набережная реки Смоленки, 14', phone: '+7 812 000-00-00',
      description: 'Производитель прецизионных узлов для пищевого оборудования.',
      tags: ['B2B', 'производство'], custom_fields: {},
    })
    const second = await request('/api/companies', {
      name: 'Логистика Плюс', industry: 'Логистика', city: 'Москва', country: 'Россия',
      website: 'https://logplus.example', tags: ['логистика'],
    })
    const people = [
      ['Анна', 'Смирнова', 'Директор по закупкам', 'anna@severnaya.example', company.id, ready.id, 'Заявка на сайте, 12.11.2026', ['B2B', 'закупки']],
      ['Дмитрий', 'Ковалёв', 'Технический директор', 'dmitry@severnaya.example', company.id, contacted.id, 'Публичный опт-ин на конференции', ['B2B']],
      ['Елена', 'Орлова', 'Руководитель проектов', 'elena@logplus.example', second.id, replied.id, 'Договор о пилотном проекте', ['логистика', 'пилот']],
      ['Сергей', 'Морозов', 'Коммерческий директор', 'sergey@logplus.example', second.id, ready.id, 'Обращение через форму сайта', ['B2B']],
      ['Мария', 'Волкова', 'Основатель', 'maria@example.ru', null, ready.id, 'Личное знакомство на выставке', ['стартап']],
      ['Павел', 'Никитин', 'Руководитель производства', 'pavel@severnaya.example', company.id, ready.id, 'Рекомендация партнёра', ['производство']],
    ]
    for (const [first, last, position, email, companyID, statusID, basis, tags] of people) {
      await request('/api/contacts', {
        first_name: first, last_name: last, middle_name: '', position,
        company_id: companyID, email, additional_emails: [], phone: '', website: '', source: 'Демонстрационные данные',
        status_id: statusID, permission_status: 'granted', permission_basis: basis, permission_at: '',
        notes: 'Контакт создан для проверки интерфейса. Не является реальным клиентом.',
        tags, custom_fields: {}, next_contact_at: '',
      })
    }
    const template = await request('/api/templates', {
      name: 'Предложение для производственных компаний', category: 'Продажи',
      subject: '{{first_name}}, сократим простои на производстве?',
      body_html: '<p>Здравствуйте, {{first_name}}!</p><p>Мы помогаем компаниям в сфере «{{industry}}» сокращать простои оборудования и повышать предсказуемость планирования.</p><p>Если актуально, предложу короткий разбор на 20 минут.</p><p>С уважением,<br>{{sender_name}}<br>{{sender_company}}</p>',
      body_text: 'Здравствуйте, {{first_name}}!\n\nМы помогаем компаниям в сфере «{{industry}}» сокращать простои оборудования.\n\nЕсли актуально, предложу короткий разбор на 20 минут.',
      format: 'multipart', is_favorite: true,
    })
    const workflow = await request('/api/workflows', {
      name: 'Коммерческое предложение → повтор через 5 дней', status: 'active',
      description: 'Письмо, ожидание, проверка ответа и повторное предложение.',
      nodes: [
        { node_key: 'start', node_type: 'start', config_json: '{}', position_x: 40, position_y: 160 },
        { node_key: 'send_1', node_type: 'send_email', config_json: JSON.stringify({ template_id: template.id }), position_x: 260, position_y: 160 },
        { node_key: 'wait_1', node_type: 'wait', config_json: '{"days":5}', position_x: 480, position_y: 160 },
        { node_key: 'reply_1', node_type: 'check_reply', config_json: '{}', position_x: 700, position_y: 160 },
        { node_key: 'send_2', node_type: 'send_email', config_json: JSON.stringify({ template_id: template.id }), position_x: 920, position_y: 160 },
        { node_key: 'end', node_type: 'end', config_json: '{}', position_x: 1140, position_y: 160 },
      ],
      edges: [
        { edge_key: 'e1', source_key: 'start', target_key: 'send_1', condition_json: '{}' },
        { edge_key: 'e2', source_key: 'send_1', target_key: 'wait_1', condition_json: '{}' },
        { edge_key: 'e3', source_key: 'wait_1', target_key: 'reply_1', condition_json: '{}' },
        { edge_key: 'e4', source_key: 'reply_1', target_key: 'send_2', condition_json: '{}' },
        { edge_key: 'e5', source_key: 'send_2', target_key: 'end', condition_json: '{}' },
      ],
    })
    const ids = (await (await fetch('/api/contacts?page_size=100')).json()).items.map((contact) => contact.id)
    await request('/api/campaigns', {
      name: 'Производственные компании — ноябрь', workflow_id: workflow.id, template_id: template.id,
      contact_ids: ids, select_all_available: false, account_ids: [], segment_json: '{}',
      settings_json: '{"followup":true,"wait_days":5}', timezone: 'Europe/Moscow', start_at: '', end_at: '',
    })
  }).catch((error) => console.log('seed:', error.message))
}
