import { expect, type Locator, type Page } from '@playwright/test'

// Abre um formulário recolhido pelo botão dele, como a pessoa faz, e confere que abriu.
export async function reveal(scope: Page | Locator, name: string) {
  const button = scope.getByRole('button', { name, exact: true })
  if ((await button.getAttribute('aria-expanded')) !== 'true') await button.click()
  await expect(button).toHaveAttribute('aria-expanded', 'true')
}
