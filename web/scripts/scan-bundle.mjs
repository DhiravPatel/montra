// Fails when the built web bundle (web/dist) contains anything secret
// (AUTHZ-011, part of SEC-008). Runs after `pnpm build` in CI, in
// `make check`, and as `pnpm check:bundle`:
//
//   node scripts/scan-bundle.mjs [distDir] [--env-example path]
//
// The browser bundle is public: everyone can download it. The web client
// holds no keys at all (web/.env.example), so any of these is a leak:
//   - a JWT whose payload role is `service_role` (a Supabase service-role
//     key), and Supabase secret keys (`sb_secret_…`);
//   - Appwrite API keys (`standard_…`/`dynamic_…` and legacy 256-hex keys)
//     and other server-side secrets (AI, cloud, SMTP-provider, git tokens);
//   - private keys (`-----BEGIN … PRIVATE KEY-----`, any non-public PEM block);
//   - database URLs (`postgres://`, `mysql://`, `mongodb://`, `redis://`…);
//   - a high-entropy string assigned to a `secret`/`apikey`/`token`/
//     `password` key;
//   - the name of a server-only environment variable from
//     backend/.env.example (its presence means server config was bundled).
// Public-by-design values are allowlisted below (PUBLIC_ENV_NAMES).
// Findings print the file, rule and a redacted excerpt, never the secret.
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { dirname, extname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const WEB_DIR = resolve(dirname(fileURLToPath(import.meta.url)), '..');

/** Files worth reading; images, fonts and other binaries are skipped. */
const TEXT_EXTENSIONS = new Set([
  '.js',
  '.mjs',
  '.cjs',
  '.css',
  '.html',
  '.json',
  '.map',
  '.txt',
  '.svg',
  '.xml',
  '.webmanifest',
]);

/**
 * Environment variable names that are public by design and may appear in
 * the bundle: the Web Push public key (the browser needs it to subscribe)
 * and the VITE_* settings documented in web/.env.example.
 */
export const PUBLIC_ENV_NAMES = new Set([
  'VAPID_PUBLIC_KEY',
  'VITE_API_BASE_URL',
  'VITE_SUPPORT_EMAIL',
  'VITE_SECURITY_EMAIL',
  'VITE_STATUS_PAGE_URL',
]);

/** A backend variable is server-only when its name says it holds a secret or a connection. */
const SERVER_ONLY_NAME =
  /(?:KEY|KEYS|SECRET|PASSWORD|TOKEN|CREDENTIALS|USERNAME|DATABASE_URL|DATABASE_[A-Z_]*URL)$/;

/** Reads the server-only variable names from backend/.env.example (comments and blanks ignored). */
export function serverOnlyEnvNames(envExamplePath) {
  if (!envExamplePath || !existsSync(envExamplePath)) return [];
  const names = [];
  for (const line of readFileSync(envExamplePath, 'utf8').split('\n')) {
    const match = /^\s*([A-Z][A-Z0-9_]*)\s*=/.exec(line);
    if (!match) continue;
    const name = match[1];
    if (SERVER_ONLY_NAME.test(name) && !PUBLIC_ENV_NAMES.has(name)) names.push(name);
  }
  return names;
}

function base64UrlDecode(part) {
  try {
    return Buffer.from(part.replace(/-/g, '+').replace(/_/g, '/'), 'base64').toString('utf8');
  } catch {
    return '';
  }
}

/** Shannon entropy in bits per character. */
export function entropy(value) {
  const counts = new Map();
  for (const char of value) counts.set(char, (counts.get(char) ?? 0) + 1);
  let bits = 0;
  for (const count of counts.values()) {
    const p = count / value.length;
    bits -= p * Math.log2(p);
  }
  return bits;
}

/** Never print a secret: keep a short prefix and the length. */
function redact(value) {
  const text = value.replace(/\s+/g, ' ');
  return `${text.slice(0, 6)}… (${String(text.length)} chars)`;
}

/** @typedef {{ rule: string; excerpt: string; index: number }} Hit */

/** Pattern rules: each returns the hits it finds in one file's text. */
const RULES = [
  {
    rule: 'supabase-service-role-jwt',
    find(text) {
      /** @type {Hit[]} */
      const hits = [];
      for (const match of text.matchAll(
        /\beyJ[A-Za-z0-9_-]{8,}\.(eyJ[A-Za-z0-9_-]{8,})\.[A-Za-z0-9_-]{16,}/g,
      )) {
        let role;
        try {
          role = JSON.parse(base64UrlDecode(match[1])).role;
        } catch {
          continue;
        }
        if (role === 'service_role') {
          hits.push({ rule: this.rule, excerpt: redact(match[0]), index: match.index });
        }
      }
      return hits;
    },
  },
  { rule: 'supabase-secret-key', pattern: /\bsb_secret_[A-Za-z0-9_-]{16,}/g },
  { rule: 'appwrite-api-key', pattern: /\b(?:standard|dynamic)_[0-9a-f]{64,}\b/g },
  { rule: 'appwrite-api-key', pattern: /\b[0-9a-f]{256}\b/g },
  { rule: 'anthropic-api-key', pattern: /\bsk-ant-[A-Za-z0-9_-]{20,}/g },
  { rule: 'openai-style-api-key', pattern: /\bsk-(?:proj-)?[A-Za-z0-9]{32,}/g },
  { rule: 'stripe-secret-key', pattern: /\b[rs]k_(?:live|test)_[A-Za-z0-9]{16,}/g },
  { rule: 'aws-access-key', pattern: /\b(?:AKIA|ASIA)[0-9A-Z]{16}\b/g },
  {
    rule: 'github-token',
    pattern: /\b(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{40,})/g,
  },
  { rule: 'slack-token', pattern: /\bxox[abprs]-[A-Za-z0-9-]{10,}/g },
  { rule: 'sendgrid-api-key', pattern: /\bSG\.[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}/g },
  { rule: 'google-service-account', pattern: /"type"\s*:\s*"service_account"/g },
  {
    rule: 'private-key',
    // Any PEM block except the public kinds (certificates and public keys).
    pattern: /-----BEGIN (?!CERTIFICATE-----|PUBLIC KEY-----)[A-Z0-9 ]*-----/g,
  },
  {
    rule: 'database-url',
    pattern:
      /\b(?:postgres(?:ql)?|mysql|mariadb|mongodb(?:\+srv)?|rediss?|amqps?|mssql|sqlserver|cockroachdb):\/\/[^\s"'`<>]*/gi,
  },
  {
    rule: 'generic-secret',
    find(text) {
      /** @type {Hit[]} */
      const hits = [];
      const assignment =
        /["']?([A-Za-z0-9_$.-]*(?:secret|api[_-]?key|apikey|token|passw(?:or)?d|private[_-]?key|access[_-]?key)[A-Za-z0-9_$-]*)["']?\s*[:=]\s*(["'`])([^"'`\s]{20,})\2/gi;
      for (const match of text.matchAll(assignment)) {
        const value = match[3];
        // Real secrets are random: long and high-entropy, mixing letters and digits.
        const random = entropy(value) >= 3.5 && /[0-9]/.test(value) && /[A-Za-z]/.test(value);
        // Code, not data: paths, URLs, CSS, i18n keys and template placeholders.
        const looksLikeCode =
          /^(?:https?:|\/|\.|#|data:)|[{}()<>]|\s|^[a-z]+(?:\.[a-zA-Z]+)+$/.test(value);
        if (random && !looksLikeCode) {
          hits.push({
            rule: this.rule,
            excerpt: `${match[1]}=${redact(value)}`,
            index: match.index,
          });
        }
      }
      return hits;
    },
  },
];

function escapeRegExp(value) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

/** Scans one file's text; `envNames` are server-only variable names that must not appear. */
export function scanText(text, envNames = []) {
  /** @type {Hit[]} */
  const hits = [];
  for (const rule of RULES) {
    if (rule.find) {
      hits.push(...rule.find(text));
      continue;
    }
    for (const match of text.matchAll(rule.pattern)) {
      hits.push({ rule: rule.rule, excerpt: redact(match[0]), index: match.index });
    }
  }
  if (envNames.length > 0) {
    const names = new RegExp(`\\b(?:${envNames.map(escapeRegExp).join('|')})\\b`, 'g');
    for (const match of text.matchAll(names)) {
      hits.push({ rule: 'server-env-name', excerpt: match[0], index: match.index });
    }
  }
  // Any VITE_* name that looks secret but is not on the public list.
  for (const match of text.matchAll(/\bVITE_[A-Z0-9_]+\b/g)) {
    const name = match[0];
    if (!PUBLIC_ENV_NAMES.has(name) && SERVER_ONLY_NAME.test(name)) {
      hits.push({ rule: 'secret-vite-env-name', excerpt: name, index: match.index });
    }
  }
  return hits;
}

function* walk(dir) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) yield* walk(path);
    else if (entry.isFile()) yield path;
  }
}

/**
 * Scans every text file under `dir`.
 * @returns {{ files: number; findings: { file: string; line: number; rule: string; excerpt: string }[] }}
 */
export function scanDirectory(dir, { envExamplePath } = {}) {
  const envNames = serverOnlyEnvNames(envExamplePath);
  const findings = [];
  let files = 0;
  for (const path of walk(dir)) {
    if (!TEXT_EXTENSIONS.has(extname(path).toLowerCase())) continue;
    if (statSync(path).size > 50 * 1024 * 1024) continue;
    files += 1;
    const text = readFileSync(path, 'utf8');
    for (const hit of scanText(text, envNames)) {
      const line = text.slice(0, hit.index).split('\n').length;
      findings.push({ file: relative(dir, path), line, rule: hit.rule, excerpt: hit.excerpt });
    }
  }
  return { files, findings };
}

function main(argv) {
  let dir = join(WEB_DIR, 'dist');
  let envExamplePath = join(WEB_DIR, '..', 'backend', '.env.example');
  for (let i = 0; i < argv.length; i += 1) {
    if (argv[i] === '--env-example') {
      envExamplePath = resolve(argv[i + 1] ?? '');
      i += 1;
    } else {
      dir = resolve(argv[i]);
    }
  }
  if (!existsSync(dir) || !statSync(dir).isDirectory()) {
    console.error(`scan-bundle: ${dir} does not exist. Run \`pnpm build\` first.`);
    return 2;
  }
  if (!existsSync(envExamplePath)) {
    console.error(`scan-bundle: ${envExamplePath} not found (server-only variable names).`);
    return 2;
  }
  const { files, findings } = scanDirectory(dir, { envExamplePath });
  if (files === 0) {
    console.error(`scan-bundle: no text files under ${dir}. Run \`pnpm build\` first.`);
    return 2;
  }
  if (findings.length > 0) {
    console.error(`scan-bundle: ${String(findings.length)} possible secret(s) in ${dir}:`);
    for (const f of findings) {
      console.error(`  ${f.file}:${String(f.line)}  [${f.rule}]  ${f.excerpt}`);
    }
    console.error(
      'The web bundle is public. Remove the value from client code (the web client holds no keys);\n' +
        'if it is public by design, add it to PUBLIC_ENV_NAMES in web/scripts/scan-bundle.mjs in review.',
    );
    return 1;
  }
  console.log(
    `scan-bundle: ${String(files)} files in ${relative(WEB_DIR, dir) || dir}, no secrets found.`,
  );
  return 0;
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  process.exitCode = main(process.argv.slice(2));
}
