import { test, expect } from '@playwright/test'

const launchURL = process.env.E2E_LAUNCH_URL ?? ''
const errors: string[] = []

test.describe('MailPilot local shell', () => {
  test.skip(!launchURL, 'E2E_LAUNCH_URL is not set')

  test('onboarding, navigation, contact creation and dark theme', async ({ page }) => {
    page.on('pageerror', (error) => errors.push(`${new URL(page.url()).pathname}: ${error.message}`))
    page.on('console', (message) => {
      if (message.type() === 'error' && !message.text().includes('favicon')) errors.push(`${new URL(page.url()).pathname}: ${message.text()}`)
    })

    await page.goto(launchURL, { waitUntil: 'networkidle' })
    const suffix = Date.now()
    const start = page.getByRole('button', { name: 'Начать' })
    if (await start.isVisible().catch(() => false)) {
      await start.click()
      await page.getByPlaceholder('Иван Петров').fill('Тест E2E')
      await page.getByRole('button', { name: 'Дальше: компания' }).click()
      await page.getByPlaceholder('ООО «Пример»').fill(`E2E Company ${suffix}`)
      await page.getByRole('button', { name: 'Создать и продолжить' }).click()
      await page.getByRole('button', { name: 'Позже', exact: true }).click()
      await page.getByRole('button', { name: 'Продолжить без импорта' }).click()
      await page.getByRole('button', { name: 'Позже', exact: true }).click()
      await page.getByRole('button', { name: 'Открыть главную' }).click()
    } else {
      const skip = page.getByText('Пропустить настройку', { exact: true })
      if (await skip.isVisible().catch(() => false)) {
        await skip.click()
      }
    }
    await expect(page.getByRole('heading', { name: 'Главная' })).toBeVisible()
    await expect(page.getByText('Оперативная сводка')).toBeVisible()

    await page.getByRole('link', { name: 'Контакты', exact: true }).click()
    await expect(page.getByRole('heading', { name: 'Контакты' })).toBeVisible()
    await page.getByRole('button', { name: 'Новый контакт' }).click()
    await expect(page.getByRole('heading', { name: 'Новый контакт' })).toBeVisible()
    await page.getByPlaceholder('Иван').fill('Тест')
    await page.getByPlaceholder('Петров').fill(`Клиент${suffix}`)
    await page.getByPlaceholder('ivan@example.com').fill(`e2e-${suffix}@example.ru`)
    await page.getByRole('button', { name: 'Создать контакт' }).click()
    await expect(page.getByText(`e2e-${suffix}@example.ru`).first()).toBeVisible({ timeout: 15_000 })
    await page.keyboard.press('Escape')
    await page.waitForTimeout(300)

    await page.keyboard.press('Control+K')
    await expect(page.getByPlaceholder('Перейти на страницу, найти контакт или выполнить действие…')).toBeVisible()
    await page.keyboard.press('Escape')

    await page.getByRole('button', { name: 'Тема оформления' }).click()
    await page.getByText('Тёмная', { exact: true }).click()
    await expect(page.locator('html')).toHaveClass(/dark/)
    await page.getByRole('button', { name: 'Тема оформления' }).click()
    await page.getByText('Системная', { exact: true }).click()

    await page.getByRole('link', { name: 'Аккаунты', exact: true }).click()
    await page.getByRole('button', { name: 'Google OAuth' }).click()
    await expect(page.getByRole('heading', { name: 'Google OAuth' })).toBeVisible()
    await expect(page.getByText(/oauth\/google\/callback/)).toBeVisible()
    await page.keyboard.press('Escape')

    for (const path of ['/companies', '/campaigns', '/workflows', '/mail', '/templates', '/accounts', '/deliverability', '/scheduler', '/analytics', '/ai', '/notifications', '/audit', '/settings']) {
      await page.goto(new URL(path, page.url()).toString(), { waitUntil: 'networkidle' })
      await page.waitForTimeout(250)
    }

    expect(errors, `browser errors: ${errors.join('\n')}`).toEqual([])
  })
})
