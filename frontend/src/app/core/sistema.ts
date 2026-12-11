import { InjectionToken } from '@angular/core';

/** Nome do sistema operacional como aparece nos textos ("Iniciar com o Linux"). */
export type NomeDoSistema = 'Windows' | 'macOS' | 'Linux';

/**
 * Sistema a partir do user agent do webview: WebView2 no Windows, WKWebView no
 * macOS e WebKitGTK ("X11; Linux") no Linux. Sem pista clara fica "Windows",
 * onde o app nasceu (o jsdom dos testes manda "(win32)" ou "(linux)" minúsculo).
 */
export function nomeDoSistema(userAgent: string): NomeDoSistema {
  if (/Macintosh|Mac OS X/.test(userAgent)) {
    return 'macOS';
  }
  if (/\bLinux\b/.test(userAgent) && !/Android/.test(userAgent)) {
    return 'Linux';
  }
  return 'Windows';
}

/** Sistema em que o app roda; os testes trocam pelo que quiserem. */
export const SISTEMA = new InjectionToken<NomeDoSistema>('sistema operacional', {
  providedIn: 'root',
  factory: () => nomeDoSistema(globalThis.navigator?.userAgent ?? ''),
});
