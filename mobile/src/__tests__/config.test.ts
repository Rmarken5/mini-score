import {
  DEFAULT_API_BASE_URL,
  DEFAULT_WEBSITE_URL,
  resolveApiBaseUrl,
  resolveOptionalUrl,
  resolveWebsiteUrl,
} from '../config';

describe('url configuration', () => {
  it('normalises http(s) URLs and strips trailing slashes', () => {
    expect(resolveOptionalUrl('  https://tip.example/path/  ')).toBe('https://tip.example/path');
    expect(resolveOptionalUrl('http://localhost:8080/')).toBe('http://localhost:8080');
  });

  it('rejects empty and non-http URLs', () => {
    expect(resolveOptionalUrl(undefined)).toBe('');
    expect(resolveOptionalUrl('')).toBe('');
    expect(resolveOptionalUrl('   ')).toBe('');
    expect(resolveOptionalUrl('javascript:alert(1)')).toBe('');
    expect(resolveOptionalUrl('ftp://example.com')).toBe('');
    expect(resolveOptionalUrl('not a url')).toBe('');
  });

  it('defaults the website URL to the Mini Score domain and accepts an override', () => {
    expect(DEFAULT_WEBSITE_URL).toBe('https://mini-score.markenshop.dev');
    expect(resolveWebsiteUrl(undefined)).toBe(DEFAULT_WEBSITE_URL);
    expect(resolveWebsiteUrl('   ')).toBe(DEFAULT_WEBSITE_URL);
    expect(resolveWebsiteUrl('ftp://nope')).toBe(DEFAULT_WEBSITE_URL);
    expect(resolveWebsiteUrl('https://scores.example/')).toBe('https://scores.example');
  });

  it('keeps the existing API base URL normalisation', () => {
    expect(resolveApiBaseUrl('https://api.example/')).toBe('https://api.example');
    expect(resolveApiBaseUrl('')).toBe(DEFAULT_API_BASE_URL);
  });
});
