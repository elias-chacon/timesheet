/** Texto do toast aberto (DT-29): o snack-bar fica no overlay, fora do componente. */
export function textoDoToast(): string {
  return document.querySelector('[data-testid="toast"]')?.textContent ?? '';
}
