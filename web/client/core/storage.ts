// Typed browser storage boundaries. Session storage, cookies, and JSON blobs
// all come from untrusted browser state, so every read goes through a guard
// and returns the documented fallback instead of throwing.

export interface StorageLike {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

function defaultStorage(kind: "session" | "local"): StorageLike | null {
  try {
    if (kind === "session") {
      return typeof sessionStorage === "undefined" ? null : sessionStorage;
    }
    return typeof localStorage === "undefined" ? null : localStorage;
  } catch {
    return null;
  }
}

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

// parseJSON returns undefined for a missing or malformed value. A valid JSON
// null still parses to null so callers can distinguish absent data from null.
export function parseJSON(raw: string | null | undefined): unknown {
  if (!raw) {
    return undefined;
  }
  try {
    return JSON.parse(raw) as unknown;
  } catch {
    return undefined;
  }
}

export type JSONGuard<T> = (value: unknown) => T | null;

export function parseJSONWithGuard<T>(
  raw: string | null | undefined,
  guard: JSONGuard<T>,
  fallback: T | null = null,
): T | null {
  const parsed = parseJSON(raw);
  if (parsed === undefined) {
    return fallback;
  }
  try {
    return guard(parsed) ?? fallback;
  } catch {
    return fallback;
  }
}

export function readSessionString(
  key: string,
  fallback: string | null = null,
  storage: StorageLike | null = defaultStorage("session"),
): string | null {
  if (!storage) {
    return fallback;
  }
  try {
    const value = storage.getItem(key);
    return value === null ? fallback : value;
  } catch {
    return fallback;
  }
}

export function writeSessionString(
  key: string,
  value: string,
  storage: StorageLike | null = defaultStorage("session"),
): void {
  if (!storage) {
    return;
  }
  try {
    storage.setItem(key, value);
  } catch {
    // Ignore storage errors in restricted contexts.
  }
}

export function removeSessionString(key: string, storage: StorageLike | null = defaultStorage("session")): void {
  if (!storage) {
    return;
  }
  try {
    storage.removeItem(key);
  } catch {
    // Ignore storage errors in restricted contexts.
  }
}

// Session flags are stored as "1" for on and anything else for off, matching
// the live-filter and push-sync keys the page already writes.
export function readSessionFlag(
  key: string,
  fallback = false,
  storage: StorageLike | null = defaultStorage("session"),
): boolean {
  const raw = readSessionString(key, null, storage);
  return raw === null ? fallback : raw === "1";
}

export function writeSessionFlag(
  key: string,
  value: boolean,
  storage: StorageLike | null = defaultStorage("session"),
): void {
  writeSessionString(key, value ? "1" : "0", storage);
}

export function readSessionNumber(
  key: string,
  fallback: number | null = null,
  storage: StorageLike | null = defaultStorage("session"),
): number | null {
  const raw = readSessionString(key, null, storage);
  if (raw === null || raw === "") {
    return fallback;
  }
  const parsed = Number.parseFloat(raw);
  return Number.isFinite(parsed) ? parsed : fallback;
}

export function writeSessionNumber(
  key: string,
  value: number,
  storage: StorageLike | null = defaultStorage("session"),
): void {
  if (!Number.isFinite(value)) {
    return;
  }
  writeSessionString(key, String(value), storage);
}

export function readSessionJSON<T>(
  key: string,
  guard: JSONGuard<T>,
  fallback: T | null = null,
  storage: StorageLike | null = defaultStorage("session"),
): T | null {
  return parseJSONWithGuard(readSessionString(key, null, storage), guard, fallback);
}

export function writeSessionJSON(
  key: string,
  value: unknown,
  storage: StorageLike | null = defaultStorage("session"),
): void {
  let raw: string | undefined;
  try {
    raw = JSON.stringify(value);
  } catch {
    return;
  }
  if (raw === undefined) {
    return;
  }
  writeSessionString(key, raw, storage);
}

export function readLocalString(
  key: string,
  fallback: string | null = null,
  storage: StorageLike | null = defaultStorage("local"),
): string | null {
  return readSessionString(key, fallback, storage);
}

export function writeLocalString(
  key: string,
  value: string,
  storage: StorageLike | null = defaultStorage("local"),
): void {
  writeSessionString(key, value, storage);
}

export function removeLocalString(key: string, storage: StorageLike | null = defaultStorage("local")): void {
  removeSessionString(key, storage);
}

export interface CookieOptions {
  secure?: boolean;
  document?: Pick<Document, "cookie"> | null;
}

function defaultDocument(): Pick<Document, "cookie"> | null {
  return typeof document === "undefined" ? null : document;
}

function isSecureLocation(): boolean {
  return typeof window !== "undefined" && window.location.protocol === "https:";
}

export function cookieFlags(maxAgeSeconds: number, secure: boolean): string {
  let flags = `; Path=/; Max-Age=${maxAgeSeconds}; SameSite=Lax`;
  if (secure) {
    flags += "; Secure";
  }
  return flags;
}

export function formatCookie(name: string, value: string, maxAgeSeconds: number, secure: boolean): string {
  return `${name}=${encodeURIComponent(value)}${cookieFlags(maxAgeSeconds, secure)}`;
}

export function setCookie(name: string, value: string, maxAgeSeconds: number, options: CookieOptions = {}): void {
  const doc = options.document !== undefined ? options.document : defaultDocument();
  if (!doc) {
    return;
  }
  const secure = options.secure !== undefined ? options.secure : isSecureLocation();
  doc.cookie = formatCookie(name, value, maxAgeSeconds, secure);
}

export function clearCookie(name: string, options: CookieOptions = {}): void {
  setCookie(name, "", 0, options);
}

export function readCookie(name: string, cookieHeader?: string): string | null {
  const source = cookieHeader !== undefined ? cookieHeader : (defaultDocument()?.cookie ?? "");
  if (!source) {
    return null;
  }
  for (const part of source.split(";")) {
    const pair = part.trim();
    const separator = pair.indexOf("=");
    if (separator === -1 || pair.slice(0, separator) !== name) {
      continue;
    }
    try {
      return decodeURIComponent(pair.slice(separator + 1));
    } catch {
      return null;
    }
  }
  return null;
}
