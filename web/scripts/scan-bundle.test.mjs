// Proves web/scripts/scan-bundle.mjs catches each kind of leak, on a sample
// "dist" written to a temporary directory (never the real build). Every fake
// secret is assembled at run time so this file itself contains none (the
// repository's gitleaks scan stays clean).
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { entropy, scanDirectory, scanText, serverOnlyEnvNames } from './scan-bundle.mjs';

const b64url = (value) => Buffer.from(JSON.stringify(value)).toString('base64url');
const fakeJwt = (payload) =>
  `${b64url({ alg: 'HS256', typ: 'JWT' })}.${b64url(payload)}.${'s1gnatureFAKEfake0123456789'}`;
const hex = (length) =>
  Array.from({ length }, (_, index) => '0123456789abcdef'[(index * 7 + 3) % 16]).join('');
const randomish = 'Zq8' + 'vT2mK9xR4pL7wN3bY6cH1dF5'; // 27 chars, mixed, high entropy

const ENV_EXAMPLE = [
  '# sample backend/.env.example',
  'LOG_LEVEL=info',
  'DATABASE_URL=postgres://user:CHANGE_ME@localhost:5432/db',
  'APPWRITE_API_KEY=',
  'SMTP_PASSWORD=',
  'VAPID_PUBLIC_KEY=',
  'VAPID_PRIVATE_KEY=',
  'ANTHROPIC_API_KEY=',
  'DATA_ENCRYPTION_KEYS=k1:BASE64',
].join('\n');

/** One injected leak per rule, each in its own bundle file. */
const LEAKS = {
  'supabase-service-role-jwt': `const k="${fakeJwt({ iss: 'supabase', role: 'service_role' })}";`,
  'supabase-secret-key': `fetch(u,{headers:{a:"${'sb_' + 'secret_'}${randomish}"}});`,
  'appwrite-api-key': `const key="${'standard_'}${hex(128)}";`,
  'anthropic-api-key': `x="${'sk-' + 'ant-'}api03-${randomish}"`,
  'private-key': `const pem="${'-----BEGIN ' + 'RSA PRIVATE KEY-----'}\\nMIIE...";`,
  'database-url': `const db="${'postgres' + '://'}montra_app:pw@db.example:5432/montra";`,
  'generic-secret': `const cfg={clientSecret:"${randomish}"};`,
  'server-env-name': 'console.log(process.env.APPWRITE_API_KEY);',
  'secret-vite-env-name': 'const s=import.meta.env.VITE_STRIPE_SECRET_KEY;',
};

let dir;

beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), 'montra-scan-bundle-'));
  mkdirSync(join(dir, 'dist', 'assets'), { recursive: true });
  writeFileSync(join(dir, '.env.example'), ENV_EXAMPLE);
  // A clean bundle: public names, an anon JWT, ordinary token-ish code.
  writeFileSync(
    join(dir, 'dist', 'index.html'),
    '<!doctype html><script type="module" src="/assets/index.js"></script>',
  );
  writeFileSync(
    join(dir, 'dist', 'assets', 'index.js'),
    [
      'const vapid="VAPID_PUBLIC_KEY";',
      'const api=import.meta.env.VITE_API_BASE_URL??"/api/v1";',
      `const anon="${fakeJwt({ role: 'anon' })}";`,
      'const csrfTokenHeader="X-CSRF-Token";',
      "const t={'auth.token.expired':'Your link has expired'};",
      'const passwordField="auth.fields.password.label";',
      'const tokenPath="/api/v1/auth/tokens/refresh";',
    ].join('\n'),
  );
  writeFileSync(join(dir, 'dist', 'logo.png'), Buffer.from([0x89, 0x50, 0x4e, 0x47]));
});

afterEach(() => {
  rmSync(dir, { recursive: true, force: true });
});

const scan = () => scanDirectory(join(dir, 'dist'), { envExamplePath: join(dir, '.env.example') });

describe('scan-bundle', () => {
  it('passes a clean bundle, allowlisting public names and an anon JWT', () => {
    const { files, findings } = scan();
    expect(files).toBe(2); // the PNG is skipped
    expect(findings).toEqual([]);
  });

  it('reads server-only names from .env.example, never the public VAPID key', () => {
    const names = serverOnlyEnvNames(join(dir, '.env.example'));
    expect(names).toEqual(
      expect.arrayContaining([
        'DATABASE_URL',
        'APPWRITE_API_KEY',
        'SMTP_PASSWORD',
        'VAPID_PRIVATE_KEY',
        'ANTHROPIC_API_KEY',
        'DATA_ENCRYPTION_KEYS',
      ]),
    );
    expect(names).not.toContain('VAPID_PUBLIC_KEY');
    expect(names).not.toContain('LOG_LEVEL');
  });

  for (const [rule, code] of Object.entries(LEAKS)) {
    it(`fails on an injected ${rule}`, () => {
      writeFileSync(join(dir, 'dist', 'assets', 'leak.js'), `const ok=1;\n${code}\n`);
      const { findings } = scan();
      expect(findings.map((finding) => finding.rule)).toContain(rule);
      const finding = findings.find((item) => item.rule === rule);
      expect(finding).toMatchObject({ file: join('assets', 'leak.js'), line: 2 });
    });
  }

  it('never prints the secret itself', () => {
    const secret = `${'sk-' + 'ant-'}api03-${randomish}`;
    const [hit] = scanText(`x="${secret}"`);
    expect(hit?.excerpt).not.toContain(secret.slice(8));
  });

  it('flags a legacy 256-hex Appwrite key and ignores short hex (hashes, colours)', () => {
    expect(scanText(`k="${hex(256)}"`).map((hit) => hit.rule)).toContain('appwrite-api-key');
    expect(scanText(`h="${hex(64)}";c="#a1b2c3"`)).toEqual([]);
  });

  it('measures entropy', () => {
    expect(entropy('aaaaaaaa')).toBe(0);
    expect(entropy(randomish)).toBeGreaterThan(3.5);
  });
});
