import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'

/** Junta classes resolvendo conflitos do Tailwind (padrão dos componentes shadcn-vue). */
export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs))
}
