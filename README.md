# MailPilot

Локальное кроссплатформенное приложение для B2B email-кампаний: CRM, импорт Excel, коммерческие предложения, визуальные сценарии, персистентная очередь отправки, входящая почта, доставляемость, ИИ-ассистент, уведомления и аналитика.

Приложение работает на компьютере пользователя. Данные хранятся в SQLite и файловом хранилище в системной директории. Внешний сервер не требуется, Node.js/Go/Docker не нужны конечному пользователю.

> **Статус: `CORE_READY`**, не `RELEASE_READY`. Полный список ограничений и блокеров: [docs/KNOWN_ISSUES.md](docs/KNOWN_ISSUES.md). Текущий прогресс и результаты проверок: [docs/PROGRESS.md](docs/PROGRESS.md).

![Dashboard](docs/screenshots/dashboard.png)

## Что реализовано

- Запуск одним файлом, локальный сервер только на `127.0.0.1`, одноразовая ссылка запуска, HttpOnly-сессия, CSRF, проверка Host/Origin.
- SQLite WAL, миграции, FTS5-поиск, резервное копирование и восстановление.
- Контакты, компании, статусы, теги, пользовательские поля, разрешения, стоп-лист, история.
- Импорт XLSX/XLS/CSV с распознаванием русских и английских заголовков, сопоставлением полей и отчётом об ошибках.
- SMTP/IMAP, Gmail/Яндекс/Mail.ru presets, Google OAuth с PKCE и refresh, TLS, проверка подключения, входящие, ответы, вложения, классификация.
- Шаблоны с переменными, версиями, вложениями и предпросмотром; визуальный конструктор сценариев на React Flow.
- Кампании с фиксацией версий, персистентной очередью, лимитами, рабочими окнами, остановкой после ответа и ручным разрешением DeliveryUnknown.
- Health Score и DNS-проверки SPF/DKIM/DMARC/MX без ложных гарантий.
- AI-провайдеры, собственные промпты, база знаний, учёт расходов, защита от prompt injection.
- Дашборд и аналитика из реальных данных, CSV/XLSX, планировщик, Telegram/email-уведомления.
- Светлая, тёмная и системная темы; русский интерфейс; архитектура i18n.

## Быстрый старт (разработка)

```powershell
$env:Path = (Resolve-Path '.tools\go\bin').Path + ';' + $env:Path
cd frontend
& 'D:\Programs\npm.cmd' install
& 'D:\Programs\npm.cmd' run build
cd ..
go run ./cmd/mailpilot
```

Приложение само откроет браузер. Для сборки одного файла:

```powershell
powershell -ExecutionPolicy Bypass -File scripts\build.ps1 -Version 0.1.0-dev
```

Результат: `dist/MailPilot-0.1.0-dev-windows-x64-portable.zip`.

## Проверки

```powershell
go test ./...
go vet ./...
cd frontend
npm run lint
npm run test
cd ..
powershell -ExecutionPolicy Bypass -File scripts\run-e2e.ps1
```

## Документация

- [Требования и статус](docs/PRODUCT_REQUIREMENTS.md)
- [Архитектура](docs/ARCHITECTURE.md)
- [База данных](docs/DATABASE.md)
- [API](docs/API.md)
- [Безопасность](docs/SECURITY.md)
- [Почтовые провайдеры](docs/EMAIL_PROVIDERS.md)
- [Доставляемость](docs/DELIVERABILITY.md)
- [Дизайн-система](docs/DESIGN_SYSTEM.md)
- [Тестирование](docs/TESTING.md)
- [Сборка](docs/BUILD.md)
- [Руководство пользователя](docs/USER_GUIDE.md)
- [Решения](docs/DECISIONS.md)
- [План](docs/IMPLEMENTATION_PLAN.md)
- [Backlog](docs/BACKLOG.md)
- [Известные проблемы](docs/KNOWN_ISSUES.md)

## Важные ограничения

- Google OAuth реализован и покрыт mock-тестами, но не проверен с живым Google-аккаунтом; Gmail API/minimal-scope адаптер не реализован.
- SMTP проверен локальным TLS-сервером; живой IMAP-провайдер не проверялся. OAuth-клиент нужно создать в Google Cloud и пройти верификацию для публичного продукта.
- AI-узел кампании и публичный сервис отписки не реализованы; A/B и выбор вложений из библиотеки шаблонов в compose/reply реализованы.
- Сборка macOS и подпись/нотаризация не проверены на macOS; Windows-сборка не подписана.
- Нагрузочный тест 10 000 контактов / 100 000 событий ещё не выполнен.
- Нет телеметрии и скрытой отправки. Реальные коммерческие письма в разработке не отправлялись.

## Лицензия

Проприетарный проект; условия распространения будут определены перед коммерческим релизом.
