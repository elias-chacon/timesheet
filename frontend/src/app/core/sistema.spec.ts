import { nomeDoSistema } from './sistema';

describe('nomeDoSistema', () => {
  it('reconhece o webview de cada sistema', () => {
    expect(
      nomeDoSistema(
        'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Edg/140.0',
      ),
    ).toBe('Windows');
    expect(
      nomeDoSistema(
        'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko)',
      ),
    ).toBe('macOS');
    expect(
      nomeDoSistema('Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/605.1.15 (KHTML, like Gecko)'),
    ).toBe('Linux');
  });

  it('sem pista clara fica Windows (jsdom, Android, vazio)', () => {
    expect(
      nomeDoSistema('Mozilla/5.0 (linux) AppleWebKit/537.36 (KHTML, like Gecko) jsdom/31.0.0'),
    ).toBe('Windows');
    expect(nomeDoSistema('Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36')).toBe('Windows');
    expect(nomeDoSistema('')).toBe('Windows');
  });
});
