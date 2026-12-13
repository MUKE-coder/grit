package scaffold

import (
	"fmt"
	"path/filepath"
)

func writeSharedFiles(root string, opts Options) error {
	sharedRoot := filepath.Join(root, "packages", "shared")

	files := map[string]string{
		filepath.Join(sharedRoot, "package.json"):        sharedPackageJSON(opts),
		filepath.Join(sharedRoot, "tsconfig.json"):       sharedTSConfig(),
		filepath.Join(sharedRoot, "schemas", "user.ts"):  sharedUserSchema(),
		filepath.Join(sharedRoot, "schemas", "index.ts"): sharedSchemasIndex(),
		filepath.Join(sharedRoot, "types", "user.ts"):    sharedUserTypes(),
		filepath.Join(sharedRoot, "types", "api.ts"):     sharedAPITypes(),
		// The error catalogue as a union type, generated from the same source as
		// the API's own codes, so a switch over them can be exhaustive.
		filepath.Join(sharedRoot, "types", "errors.ts"):    sharedErrorsTS(projectErrorCodes(root)),
		filepath.Join(sharedRoot, "types", "index.ts"):     sharedTypesIndex(),
		filepath.Join(sharedRoot, "constants", "index.ts"): sharedConstants(),
		// schemas/blog.ts comes from SharedModelTypes too: it was the last file
		// grit sync rewrote in a project nobody had touched.
		// types/upload.ts and types/blog.ts come from SharedModelTypes, which
		// is merged in below and is the list the generate package checks
		// against grit sync.

		// v3.31.30: FileRef — canonical shape of a stored file. Used by
		// resource schemas with :file: / :files: fields and by the
		// frontend FileField component to validate upload responses.
		filepath.Join(sharedRoot, "schemas", "file-ref.ts"): sharedFileRefSchema(),
		filepath.Join(sharedRoot, "types", "file-ref.ts"):   sharedFileRefTypes(),
		filepath.Join(sharedRoot, "schemas", "money.ts"):    sharedMoneySchema(),
		filepath.Join(sharedRoot, "types", "money.ts"):      sharedMoneyTypes(),
		// Contact-app review M41: the admin imports these rather than declaring
		// its own copies.
		filepath.Join(sharedRoot, "schemas", "profile.ts"): sharedProfileSchemas(),

		// v3.28: brand identity + theme tokens — single source of truth for
		// logo, brand name, hero copy, social links, and the 3 theme palettes
		// (atlas/aurora/pulse). Auth pages and dashboards in apps/admin and
		// apps/web import these so a rebrand is one file, not a grep + edit.
		filepath.Join(sharedRoot, "brand.config.ts"): sharedBrandConfig(opts),
		filepath.Join(sharedRoot, "themes.ts"):       sharedThemes(),
	}
	// "" for the root: the scaffold is writing the models in this same run,
	// so asking whether they exist yet would skip every one of them.
	for path, content := range sharedModelTypeFiles("", sharedRoot) {
		files[path] = content
	}
	// The Zod schemas generated resources use for their formatted fields.
	for path, content := range sharedFieldFormatFiles(sharedRoot) {
		files[path] = content
	}

	for path, content := range files {
		if err := writeFile(path, content); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}

	return nil
}

func sharedPackageJSON(opts Options) string {
	_ = opts
	return `{
  "name": "@repo/shared",
  "version": "0.1.0",
  "private": true,
  "_comment": "No main or types on purpose. This package is subpath-only: ./types carries no runtime dependency, while ./schemas pulls in zod and libphonenumber-js. A root barrel would hand both to every consumer that wanted a type, which is a real cost in the desktop and Expo bundles. main and types used to point at an ./index.ts that was never written (grit#196), so the fields said the opposite of what the exports map means.",
  "exports": {
    "./schemas": "./schemas/index.ts",
    "./types": "./types/index.ts",
    "./constants": "./constants/index.ts",
    "./brand": "./brand.config.ts",
    "./themes": "./themes.ts"
  },
  "_scripts_comment": "type-check exists so turbo type-check reaches this package at all. Without it, a file in packages/shared is only compiled when an app imports it, and schemas/field-formats.ts and schemas/phone.ts are imported only by a resource with a formatted field. field-formats.ts shipped for two releases with zod 3 syntax against the zod 4 pin because of that gap, and the root pnpm type-check passed the whole time (grit#213).",
  "scripts": {
    "type-check": "tsc --noEmit"
  },
  "dependencies": {
    "libphonenumber-js": "` + libphonenumberVersion + `",
    "zod": "` + zodVersion + `"
  },
  "devDependencies": {
    "typescript": "^5.3.0"
  }
}
`
}

func sharedTSConfig() string {
	return `{
  "compilerOptions": {
    "target": "ES2020",
    "module": "ESNext",
    "moduleResolution": "bundler",
    "strict": true,
    "esModuleInterop": true,
    "skipLibCheck": true,
    "declaration": true,
    "declarationMap": true,
    "sourceMap": true,
    "outDir": "dist"
  },
  "include": ["**/*.ts"],
  "exclude": ["node_modules", "dist"]
}
`
}

func sharedUserSchema() string {
	return `import { z } from "zod";

export const LoginSchema = z.object({
  email: z.string().email("Please enter a valid email"),
  password: z.string().min(1, "Password is required"),
});

export const RegisterSchema = z.object({
  firstName: z.string().min(2, "First name must be at least 2 characters"),
  lastName: z.string().min(2, "Last name must be at least 2 characters"),
  email: z.string().email("Please enter a valid email"),
  password: z
    .string()
    .min(8, "Password must be at least 8 characters")
    // bcrypt refuses anything over 72 bytes, so the server has the same
    // rule. Bytes rather than characters: an emoji is four of them.
    .refine((v) => new TextEncoder().encode(v).length <= 72, {
      message: "Password must be at most 72 bytes (72 letters, fewer with emoji)",
    }),
  confirmPassword: z.string(),
  macAddress: z.string().optional(), // optional — passed by client if available
}).refine((data) => data.password === data.confirmPassword, {
  message: "Passwords do not match",
  path: ["confirmPassword"],
});

export const UpdateUserSchema = z.object({
  firstName: z.string().min(2).optional(),
  lastName: z.string().min(2).optional(),
  email: z.email().optional(),
  role: z.enum(["ADMIN", "EDITOR", "USER"]).optional(), // grit:role-enum
  jobTitle: z.string().optional(),
  bio: z.string().optional(),
  active: z.boolean().optional(),
  provider: z.string().optional(),
});

export const ForgotPasswordSchema = z.object({
  email: z.string().email("Please enter a valid email"),
});

export const ResetPasswordSchema = z.object({
  token: z.string().min(1, "Token is required"),
  password: z
    .string()
    .min(8, "Password must be at least 8 characters")
    // bcrypt refuses anything over 72 bytes, so the server has the same
    // rule. Bytes rather than characters: an emoji is four of them.
    .refine((v) => new TextEncoder().encode(v).length <= 72, {
      message: "Password must be at most 72 bytes (72 letters, fewer with emoji)",
    }),
});

export type LoginInput = z.infer<typeof LoginSchema>;
export type RegisterInput = z.infer<typeof RegisterSchema>;
export type UpdateUserInput = z.infer<typeof UpdateUserSchema>;
export type ForgotPasswordInput = z.infer<typeof ForgotPasswordSchema>;
export type ResetPasswordInput = z.infer<typeof ResetPasswordSchema>;
`
}

func sharedSchemasIndex() string {
	return `export {
  LoginSchema,
  RegisterSchema,
  UpdateUserSchema,
  ForgotPasswordSchema,
  ResetPasswordSchema,
  type LoginInput,
  type RegisterInput,
  type UpdateUserInput,
  type ForgotPasswordInput,
  type ResetPasswordInput,
} from "./user";
export {
  BlogSchema,
  CreateBlogSchema,
  UpdateBlogSchema,
  type CreateBlogInput,
  type UpdateBlogInput,
} from "./blog";
export { FileRefSchema, type FileRef } from "./file-ref";
export { MoneySchema, type Money } from "./money";
` + sharedProfileSchemaExport + `// grit:schemas
`
}

func sharedUserTypes() string {
	return `export interface User {
  id: string;
  first_name: string;
  last_name: string;
  email: string;
  role: "ADMIN" | "EDITOR" | "USER"; // grit:role-union
  avatar: string;
  job_title: string;
  bio: string;
  active: boolean;
  provider: string;
  email_verified_at: string | null;
  ip_address: string;
  mac_address: string;
  created_at: string;
  updated_at: string;
}

export interface LoginRequest {
  email: string;
  password: string;
}

export interface RegisterRequest {
  first_name: string;
  last_name: string;
  email: string;
  password: string;
  mac_address?: string; // optional — provided by client if obtainable
}

export interface AuthResponse {
  user: User;
  tokens: {
    access_token: string;
    // Absent for a browser: the API returns the refresh token only to a client
    // that keeps it somewhere better than a cookie (review 2.10). A browser
    // gets it in an HttpOnly cookie, which is the point of the cookie.
    refresh_token?: string;
    expires_at: number;
  };
}
`
}

func sharedAPITypes() string {
	return `export interface ApiResponse<T> {
  data: T;
  message?: string;
}

export interface PaginatedResponse<T> {
  data: T[];
  meta: {
    total: number;
    page: number;
    page_size: number;
    pages: number;
  };
}

export interface ApiError {
  error: {
    code: string;
    message: string;
    details?: Record<string, string>;
  };
}

// apiErrorMessage extracts a human-readable message from any error
// that came out of the API client (axios or fetch). The standard error
// envelope is { error: { code, message, details? } }; this walks the
// usual axios.error.response.data.error.message chain plus a few
// fallbacks so toast.error(apiErrorMessage(err)) is always meaningful.
//
// Use it everywhere instead of err.message directly:
//
//   import { apiErrorMessage } from "@grit/shared/types/api";
//   ...
//   onError: (err) => toast.error(apiErrorMessage(err))
export function apiErrorMessage(err: unknown, fallback = "Something went wrong"): string {
  if (!err) return fallback;
  if (typeof err === "string") return err;

  // Standard envelope — preferred path
  const e = err as {
    response?: { data?: { error?: { message?: string; code?: string } } };
    message?: string;
  };
  const envMsg = e.response?.data?.error?.message;
  if (envMsg) return envMsg;

  // Axios error.message ("Network Error", "timeout of 5000ms exceeded")
  if (e.message) return e.message;

  // Last resort
  return fallback;
}

// apiErrorCode returns the standard envelope code (VALIDATION_ERROR,
// NOT_FOUND, ...) when present. Useful for branching on specific codes
// (e.g. "VERSION_CONFLICT" -> open conflict dialog).
export function apiErrorCode(err: unknown): string | null {
  if (!err) return null;
  const e = err as { response?: { data?: { error?: { code?: string } } } };
  return e.response?.data?.error?.code ?? null;
}

// apiErrorFields surfaces per-field validation errors when the API
// returns details: { fieldName: "error message" }. Used to highlight
// individual inputs in a form.
export function apiErrorFields(err: unknown): Record<string, string> {
  if (!err) return {};
  const e = err as { response?: { data?: { error?: { details?: Record<string, string> } } } };
  return e.response?.data?.error?.details ?? {};
}
`
}

func sharedTypesIndex() string {
	return `export type {
  User,
  LoginRequest,
  RegisterRequest,
  AuthResponse,
} from "./user";

export type {
  ApiResponse,
  PaginatedResponse,
  ApiError,
} from "./api";

export {
  apiErrorMessage,
  apiErrorCode,
  apiErrorFields,
} from "./api";

export {
  type ApiErrorCode,
  type ApiErrorCategory,
  type ApiErrorInfo,
  type ApiErrorEnvelope,
  API_ERRORS,
  API_ERROR_CODES,
  isApiErrorCode,
  documentedErrorCode,
  apiErrorAdvice,
  isRetryable,
} from "./errors";

export type { FileRef } from "./file-ref";
export {
  type Money,
  currencyExponent,
  toMajor,
  fromMajor,
  formatMoney,
  zeroMoney,
  DISPLAY_LOCALE,
} from "./money";
` + sharedModelTypeExports() + `// grit:types
`
}

func sharedConstants() string {
	return `export const ROLES = {
  ADMIN: "ADMIN",
  EDITOR: "EDITOR",
  USER: "USER",
  // grit:role-constants
} as const;

export const API_ROUTES = {
  AUTH: {
    LOGIN: "/api/auth/login",
    REGISTER: "/api/auth/register",
    REFRESH: "/api/auth/refresh",
    LOGOUT: "/api/auth/logout",
    ME: "/api/auth/me",
    FORGOT_PASSWORD: "/api/auth/forgot-password",
    RESET_PASSWORD: "/api/auth/reset-password",
    OAUTH: {
      GOOGLE: "/api/auth/oauth/google",
      GITHUB: "/api/auth/oauth/github",
    },
  },
  USERS: {
    LIST: "/api/users",
    GET: (id: string) => ` + "`" + `/api/users/${id}` + "`" + `,
    UPDATE: (id: string) => ` + "`" + `/api/users/${id}` + "`" + `,
    DELETE: (id: string) => ` + "`" + `/api/users/${id}` + "`" + `,
  },
  UPLOADS: {
    CREATE: "/api/uploads",
    LIST: "/api/uploads",
    GET: (id: string) => ` + "`" + `/api/uploads/${id}` + "`" + `,
    DELETE: (id: string) => ` + "`" + `/api/uploads/${id}` + "`" + `,
  },
  AI: {
    COMPLETE: "/api/ai/complete",
    CHAT: "/api/ai/chat",
    STREAM: "/api/ai/stream",
  },
  ADMIN: {
    JOBS_STATS: "/api/admin/jobs/stats",
    JOBS_LIST: (status: string) => ` + "`" + `/api/admin/jobs/${status}` + "`" + `,
    JOBS_RETRY: (id: string) => ` + "`" + `/api/admin/jobs/${id}/retry` + "`" + `,
    JOBS_CLEAR: (queue: string) => ` + "`" + `/api/admin/jobs/queue/${queue}` + "`" + `,
    CRON_TASKS: "/api/admin/cron/tasks",
  },
  PROFILE: {
    GET: "/api/profile",
    UPDATE: "/api/profile",
    DELETE: "/api/profile",
  },
  BLOGS: {
    LIST: "/api/blogs",
    GET: (slug: string) => ` + "`" + `/api/blogs/${slug}` + "`" + `,
    ADMIN_LIST: "/api/admin/blogs",
    CREATE: "/api/admin/blogs",
    UPDATE: (id: string) => ` + "`" + `/api/admin/blogs/${id}` + "`" + `,
    DELETE: (id: string) => ` + "`" + `/api/admin/blogs/${id}` + "`" + `,
  },
  HEALTH: "/api/health",
  // grit:api-routes
} as const;
`
}

// v3.31.30 — FileRef shared shape.
//
// Every resource with a :file: / :files: field stores this exact JSON
// in its column. The frontend uploads via POST /api/uploads and gets a
// FileRef back, then submits the parent form with the FileRef
// embedded — no multipart wrangling at the resource endpoint.

func sharedFileRefSchema() string {
	return `import { z } from "zod";

// FileRef — canonical shape of a stored file. The API's POST /api/uploads
// returns this; resource forms embed it in their submit body.
//
// Fields width / height / duration / thumbnail_url are populated by the
// server when the source format makes them cheap to compute (images get
// dimensions, audio gets duration). They're optional because not every
// upload has them — a PDF has no width, a CSV has no thumbnail.
export const RenditionSchema = z.object({
  url: z.url(),
  key: z.string().min(1),
  width: z.number().int().positive().optional(),
  height: z.number().int().positive().optional(),
  size: z.number().int().nonnegative().optional(),
  mime: z.string().optional(),
});

export type Rendition = z.infer<typeof RenditionSchema>;

export const FileRefSchema = z.object({
  url: z.url(),
  key: z.string().min(1),
  name: z.string().min(1),
  mime: z.string().min(1),
  size: z.number().int().nonnegative(),
  width: z.number().int().positive().optional(),
  height: z.number().int().positive().optional(),
  duration: z.number().int().nonnegative().optional(),
  thumbnail_url: z.url().optional(),

  // Written by the image pipeline. format is what the file actually is after
  // optimisation, which is not always what was uploaded: a PNG photograph
  // comes back as a JPEG, and a PNG with transparency comes back as WebP.
  format: z.string().optional(),
  // false when the transform failed and the upload was stored as it arrived.
  optimised: z.boolean().optional(),
  // The untouched upload, kept privately so a profile change can be replayed.
  // A key rather than a URL, because the original is not for serving.
  original_key: z.string().optional(),
  original_size: z.number().int().nonnegative().optional(),
  renditions: z.record(z.string(), RenditionSchema).optional(),
  profile: z.string().optional(),
});

export type FileRef = z.infer<typeof FileRefSchema>;
`
}

func sharedFileRefTypes() string {
	return `// FileRef — re-export of the Zod-inferred type for code that only
// needs the type, not the schema. The schema lives in
// schemas/file-ref.ts; importing the type from here avoids pulling in
// Zod just to get a type definition.


/** One derived size of a file, produced by the optimisation pipeline. */
export type Rendition = {
  url: string;
  key: string;
  width?: number;
  height?: number;
  size?: number;
  mime?: string;
};

export type FileRef = {
  url: string;
  key: string;
  name: string;
  mime: string;
  size: number;
  width?: number;
  height?: number;
  duration?: number;
  thumbnail_url?: string;

  /** What the stored file actually is, after optimisation. */
  format?: string;
  /** false when the transform failed and the upload was stored as it arrived. */
  optimised?: boolean;
  /** The untouched upload, kept privately for reprocessing. Not for serving. */
  original_key?: string;
  original_size?: number;
  /** Extra sizes the profile asked for, keyed by name ("thumb"). */
  renditions?: Record<string, Rendition>;
  /** The profile that produced this ref. */
  profile?: string;
};
`
}

func sharedMoneySchema() string {
	return `import { z } from "zod";

export const MoneySchema = z.object({
  amount: z.number().int(),
  currency: z.string().length(3),
});

export type Money = z.infer<typeof MoneySchema>;
`
}

func sharedMoneyTypes() string {
	return `import { brand } from "../brand.config";

/** An amount in minor units, and the currency it is denominated in.
 *
 * Mirrors internal/money in the Go API. The amount is always an integer count
 * of the currency's smallest unit: 1999 USD is $19.99, and 50000 UGX is
 * USh 50,000, because the shilling has no minor unit at all.
 */
export type Money = {
  amount: number;
  currency: string;
};

/** Currencies whose minor unit is not 1/100.
 *
 * Only the exceptions are listed. This table has to exist on the frontend too:
 * a hardcoded amount / 100 in a table cell shows a 50,000 shilling price as
 * 500, and nobody notices until the first Ugandan customer complains.
 */
const EXPONENTS: Record<string, number> = {
  BIF: 0, CLP: 0, DJF: 0, GNF: 0, ISK: 0, JPY: 0, KMF: 0,
  KRW: 0, PYG: 0, RWF: 0, UGX: 0, UYI: 0, VND: 0, VUV: 0,
  XAF: 0, XOF: 0, XPF: 0,
  BHD: 3, IQD: 3, JOD: 3, KWD: 3, LYD: 3, OMR: 3, TND: 3,
};

/** How many decimal places a currency has. Two unless listed otherwise. */
export function currencyExponent(currency: string): number {
  return EXPONENTS[(currency || "USD").toUpperCase()] ?? 2;
}

export function zeroMoney(currency = "USD"): Money {
  return { amount: 0, currency };
}

/** Minor units to the figure a person reads. Display only. */
export function toMajor(m: Money | null | undefined): number {
  if (!m) return 0;
  return m.amount / 10 ** currencyExponent(m.currency);
}

/** The figure a person typed, back to minor units.
 *
 * Rounds, because 19.99 * 100 is 1998.9999999999998 in IEEE 754 and a bare
 * Math.trunc here would quietly charge a cent less on every order.
 */
export function fromMajor(major: number, currency = "USD"): Money {
  const scale = 10 ** currencyExponent(currency);
  return { amount: Math.round(major * scale), currency };
}

/** The locale money is formatted in when a call site does not name one.
 *
 * Read from brand.config.ts, which is the project's own file, so pinning it
 * takes no drift warning from grit doctor the way editing a generated cell
 * renderer would.
 *
 * The cast and the fallback are deliberate: a project upgraded from before
 * this existed has a brand.config.ts with no locale in it, and a missing
 * field has to degrade to a fixed locale rather than fail the typecheck of
 * every app that renders an amount.
 *
 * Never undefined. Undefined is what Intl reads as "ask the device", which
 * is how one stored amount came to render two ways (grit#328).
 */
export const DISPLAY_LOCALE: string =
  (brand as { locale?: string }).locale || "en-US";

/** Formats for display, using the project's currency rules.
 *
 * Intl knows the symbol, its position and the grouping separator for a
 * locale, all of which vary and none of which are worth reimplementing. The
 * locale is the project's, not the reader's: see DISPLAY_LOCALE. Pass one
 * explicitly for the cases that genuinely want the reader's own formatting.
 *
 * Falls back to a plain code-and-number when a currency is not one Intl
 * recognises, which is better than throwing inside a table cell.
 */
export function formatMoney(
  m: Money | null | undefined,
  locale: string = DISPLAY_LOCALE,
): string {
  if (!m) return "";
  const currency = (m.currency || "USD").toUpperCase();
  const digits = currencyExponent(currency);
  const major = toMajor(m);
  try {
    return new Intl.NumberFormat(locale, {
      style: "currency",
      currency,
      minimumFractionDigits: digits,
      maximumFractionDigits: digits,
    }).format(major);
  } catch {
    return currency + " " + major.toFixed(digits);
  }
}
`
}
