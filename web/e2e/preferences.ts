// 从标题栏进入设置并返回当前页面。Exercise preferences without discarding an open form.
import type { Page } from '@playwright/test'

export async function preference(page: Page, name: string) {
  await page.locator('header button').click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: /外观与语言|Appearance/ }).click()
  await dialog.getByRole('button', { name, exact: true }).click()
  await page.keyboard.press('Escape')
}
