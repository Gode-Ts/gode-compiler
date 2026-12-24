package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// The npm package next-auth (Auth.js 5) is TypeScript of its own,
// AuthSource, added to the program when a file imports it: NextAuth with
// credentials providers and JWT sessions. Its route handlers speak Auth.js's
// protocol (csrf, providers, session, callback/credentials, signout), which
// next-auth/react's signIn and signOut call from the browser, and its
// session cookies are Auth.js's JWE, which the runtime writes and reads
// through four functions. The compiler renames what a file imports from
// it to the names AuthSource declares, and merges into its Session, User
// and JWT the properties declare module "next-auth" adds.

// AuthFile is the file AuthSource is added as.
const AuthFile = "gode_next_auth.ts"

// AuthExports maps each module of next-auth gode supports to its exports
// and the names AuthSource gives them; "default" is the default export.
var AuthExports = map[string]map[string]string{
	"next-auth": {
		"default":           "godeNextAuth",
		"NextAuthConfig":    "GodeNextAuthConfig",
		"NextAuthResult":    "GodeNextAuthResult",
		"Session":           "GodeAuthSession",
		"User":              "GodeAuthUser",
		"Account":           "GodeAuthAccount",
		"AuthError":         "GodeAuthError",
		"CredentialsSignin": "GodeCredentialsSignin",
	},
	"next-auth/jwt": {
		"JWT":            "GodeAuthJWT",
		"getToken":       "godeGetToken",
		"GetTokenParams": "GodeAuthGetTokenParams",
	},
	"next-auth/providers/credentials": {
		"default":           "godeCredentials",
		"CredentialsConfig": "GodeAuthCredentialsConfig",
	},
}

// AuthAugmented maps the interfaces a program may add properties to, in
// declare module blocks of next-auth's modules, to AuthSource's.
var AuthAugmented = map[string]map[string]string{
	"next-auth":     {"Session": "GodeAuthSession", "User": "GodeAuthUser"},
	"next-auth/jwt": {"JWT": "GodeAuthJWT"},
}

// AuthSource is the package's TypeScript.
const AuthSource = `// next-auth, as gode compiles it: Auth.js 5 with credentials providers and
// JWT sessions.
import { cookies, headers } from "next/headers"
import { redirect } from "next/navigation"

export interface GodeAuthUser {
  id?: string
  name?: string | null
  email?: string | null
  image?: string | null
}

export interface GodeAuthSession {
  user?: GodeAuthUser
  expires: string
}

export interface GodeAuthJWT {
  name?: string | null
  email?: string | null
  picture?: string | null
  sub?: string
  iat?: number
  exp?: number
  jti?: string
}

export interface GodeAuthAccount {
  providerAccountId: string
  type: string
  provider: string
}

export interface GodeAuthCookieOptions {
  httpOnly?: boolean
  sameSite?: string
  path?: string
  secure?: boolean
  maxAge?: number
}

export interface GodeAuthCookie {
  name?: string
  options?: GodeAuthCookieOptions
}

export interface GodeAuthCookies {
  sessionToken?: GodeAuthCookie
  callbackUrl?: GodeAuthCookie
  csrfToken?: GodeAuthCookie
}

export interface GodeAuthJWTParams {
  token: GodeAuthJWT
  user?: GodeAuthUser
  account?: GodeAuthAccount | null
  trigger?: string
  isNewUser?: boolean
  session?: unknown
}

export interface GodeAuthSessionParams {
  session: GodeAuthSession
  token: GodeAuthJWT
}

export interface GodeAuthRedirectParams {
  url: string
  baseUrl: string
}

export interface GodeAuthCallbacks {
  jwt?: (params: GodeAuthJWTParams) => Promise<GodeAuthJWT | null>
  session?: (params: GodeAuthSessionParams) => Promise<GodeAuthSession>
  redirect?: (params: GodeAuthRedirectParams) => Promise<string>
}

export interface GodeAuthLogger {
  error?: (error: Error) => void
  warn?: (code: string) => void
  debug?: (message: string, metadata?: unknown) => void
}

export interface GodeAuthPages {
  signIn?: string
  signOut?: string
  error?: string
}

export interface GodeAuthSessionOptions {
  strategy?: string
  maxAge?: number
  updateAge?: number
}

export interface GodeAuthProvider {
  id: string
  name: string
  type: string
  authorize: (credentials: Record<string, unknown>, request: Request) => Promise<unknown>
}

export interface GodeAuthCredentialsConfig {
  id?: string
  name?: string
  credentials?: Record<string, unknown>
  // authorize gives the user, or null: an object of a User's properties
  // (and those declare module "next-auth" adds), read as a User.
  authorize: (credentials: Record<string, unknown>, request: Request) => Promise<unknown>
}

export interface GodeNextAuthConfig {
  providers: GodeAuthProvider[]
  callbacks?: GodeAuthCallbacks
  secret?: string
  session?: GodeAuthSessionOptions
  trustHost?: boolean
  basePath?: string
  cookies?: GodeAuthCookies
  logger?: GodeAuthLogger
  pages?: GodeAuthPages
  useSecureCookies?: boolean
  debug?: boolean
}

export interface GodeAuthHandlers {
  GET: (request: Request) => Promise<Response>
  POST: (request: Request) => Promise<Response>
}

export interface GodeAuthSignOutOptions {
  redirectTo?: string
  redirect?: boolean
}

export interface GodeNextAuthResult {
  handlers: GodeAuthHandlers
  auth: () => Promise<GodeAuthSession | null>
  signIn: (provider?: string, options?: FormData | Record<string, unknown>) => Promise<string>
  signOut: (options?: GodeAuthSignOutOptions) => Promise<void>
}

// GodeAuthError is Auth.js's AuthError: its type names it in the URL of
// the page it sends the browser to, ?error=type.
export class GodeAuthError extends Error {
  type: string
  kind: string

  constructor(type: string, message: string, kind?: string) {
    super(message)
    this.name = type
    this.type = type
    this.kind = kind ?? "error"
  }
}

// GodeCredentialsSignin is the error of credentials authorize rejects.
export class GodeCredentialsSignin extends GodeAuthError {
  code: string

  constructor(message?: string) {
    super("CredentialsSignin", message ?? "Read more at https://errors.authjs.dev#credentialssignin", "signIn")
    this.code = "credentials"
  }
}

// The error types Auth.js names in the URL; any other is Configuration.
const godeAuthClientErrors = ["CredentialsSignin", "OAuthAccountNotLinked", "OAuthCallbackError", "AccessDenied", "Verification", "MissingCSRF", "AccountNotLinked", "WebAuthnVerificationError"]

export function godeCredentials(config: GodeAuthCredentialsConfig): GodeAuthProvider {
  return {
    id: config.id ?? "credentials",
    name: config.name ?? "Credentials",
    type: "credentials",
    authorize: config.authorize,
  }
}

// A cookie to set: its value "" and maxAge 0 deletes it.
interface GodeAuthSetCookie {
  name: string
  value: string
  options: GodeAuthCookieOptions
}

// What an action answers: a redirect, or a JSON body; and the cookies.
interface GodeAuthOutcome {
  redirect: string
  body: unknown
  html: string
  status: number
  noStore: boolean
  cookies: GodeAuthSetCookie[]
}

interface GodeAuthNames {
  session: string
  sessionOptions: GodeAuthCookieOptions
  csrf: string
  csrfOptions: GodeAuthCookieOptions
  callback: string
  callbackOptions: GodeAuthCookieOptions
}

function godeAuthOutcome(): GodeAuthOutcome {
  return { redirect: "", body: null, html: "", status: 200, noStore: false, cookies: [] }
}

// godeAuthParseCookies reads a Cookie header, its values decoded as
// Auth.js's cookie library decodes them.
function godeAuthParseCookies(header: string): Record<string, string> {
  const out: Record<string, string> = {}
  for (const part of header.split(";")) {
    const i = part.indexOf("=")
    if (i < 0) {
      continue
    }
    const name = part.slice(0, i).trim()
    let value = part.slice(i + 1).trim()
    if (value.startsWith("\"") && value.endsWith("\"") && value.length >= 2) {
      value = value.slice(1, value.length - 1)
    }
    if (name === "" || name in out) {
      continue
    }
    try {
      out[name] = decodeURIComponent(value)
    } catch {
      out[name] = value
    }
  }
  return out
}

// godeAuthSerialize writes a Set-Cookie header as Auth.js's does.
function godeAuthSerialize(c: GodeAuthSetCookie): string {
  let s = c.name + "=" + encodeURIComponent(c.value)
  const o = c.options
  if (o.maxAge !== undefined) {
    s += "; Max-Age=" + String(Math.floor(o.maxAge))
    s += "; Expires=" + new Date(Date.now() + Math.floor(o.maxAge) * 1000).toUTCString()
  }
  s += "; Path=" + (o.path ?? "/")
  if (o.httpOnly) {
    s += "; HttpOnly"
  }
  if (o.secure) {
    s += "; Secure"
  }
  const site = (o.sameSite ?? "").toLowerCase()
  if (site === "lax") {
    s += "; SameSite=Lax"
  } else if (site === "strict") {
    s += "; SameSite=Strict"
  } else if (site === "none") {
    s += "; SameSite=None"
  }
  return s
}

// GodeAuth is one NextAuth(config): its handlers and server functions.
class GodeAuth {
  config: GodeNextAuthConfig

  constructor(config: GodeNextAuthConfig) {
    this.config = config
  }

  basePath(): string {
    if (this.config.basePath !== undefined) {
      return this.config.basePath
    }
    const env = process.env.AUTH_URL ?? process.env.NEXTAUTH_URL ?? ""
    if (env !== "") {
      try {
        const path = new URL(env).pathname
        if (path !== "/") {
          return path.endsWith("/") ? path.slice(0, path.length - 1) : path
        }
      } catch {
        return "/api/auth"
      }
    }
    return "/api/auth"
  }

  secret(): string {
    const s = this.config.secret ?? process.env.AUTH_SECRET ?? process.env.NEXTAUTH_SECRET ?? ""
    if (s === "") {
      throw new GodeAuthError("MissingSecret", "Please define a ` + "`secret`" + `.")
    }
    return s
  }

  maxAge(): number {
    return this.config.session?.maxAge ?? 30 * 24 * 60 * 60
  }

  names(origin: string): GodeAuthNames {
    const secure = this.config.useSecureCookies ?? origin.startsWith("https:")
    const prefix = secure ? "__Secure-" : ""
    const base: GodeAuthCookieOptions = { httpOnly: true, sameSite: "lax", path: "/", secure: secure }
    const custom = this.config.cookies
    return {
      session: custom?.sessionToken?.name ?? prefix + "authjs.session-token",
      sessionOptions: { ...base, ...(custom?.sessionToken?.options ?? {}) },
      csrf: custom?.csrfToken?.name ?? (secure ? "__Host-" : "") + "authjs.csrf-token",
      csrfOptions: { ...base, ...(custom?.csrfToken?.options ?? {}) },
      callback: custom?.callbackUrl?.name ?? prefix + "authjs.callback-url",
      callbackOptions: { ...base, ...(custom?.callbackUrl?.options ?? {}) },
    }
  }

  logError(error: Error): void {
    const log = this.config.logger?.error
    if (log) {
      log(error)
    } else {
      console.error("[auth][error] " + error.name + ": " + error.message)
    }
  }

  async redirectTo(url: string, origin: string): Promise<string> {
    const cb = this.config.callbacks?.redirect
    if (cb) {
      return await cb({ url: url, baseUrl: origin })
    }
    if (url.startsWith("/")) {
      return origin + url
    }
    try {
      if (new URL(url).origin === origin) {
        return url
      }
    } catch {
      return origin
    }
    return origin
  }

  async jwt(params: GodeAuthJWTParams): Promise<GodeAuthJWT | null> {
    const cb = this.config.callbacks?.jwt
    if (cb) {
      return await cb(params)
    }
    return params.token
  }

  async sessionOf(session: GodeAuthSession, token: GodeAuthJWT): Promise<GodeAuthSession> {
    const cb = this.config.callbacks?.session
    if (cb) {
      return await cb({ session: session, token: token })
    }
    return { user: { name: session.user?.name, email: session.user?.email, image: session.user?.image }, expires: session.expires }
  }

  // The session token the request's cookies hold, its chunks joined.
  storedToken(jar: Record<string, string>, name: string): string {
    const keys = Object.keys(jar).filter((k) => k === name || k.startsWith(name + "."))
    keys.sort((a, b) => {
      const x = a === name ? 0 : Number(a.slice(name.length + 1))
      const y = b === name ? 0 : Number(b.slice(name.length + 1))
      return x - y
    })
    return keys.map((k) => jar[k]).join("")
  }

  // The cookies that delete the session token's chunks.
  clean(jar: Record<string, string>, n: GodeAuthNames): GodeAuthSetCookie[] {
    const out: GodeAuthSetCookie[] = []
    for (const k of Object.keys(jar)) {
      if (k === n.session || k.startsWith(n.session + ".")) {
        out.push({ name: k, value: "", options: { ...n.sessionOptions, maxAge: 0 } })
      }
    }
    return out
  }

  // The cookies that hold a new session token, in chunks of what one
  // cookie holds, and delete the old ones it does not reuse.
  chunk(jar: Record<string, string>, n: GodeAuthNames, value: string): GodeAuthSetCookie[] {
    const size = 4096 - 160
    const fresh: GodeAuthSetCookie[] = []
    const options: GodeAuthCookieOptions = { ...n.sessionOptions, maxAge: this.maxAge() }
    if (value.length <= size) {
      fresh.push({ name: n.session, value: value, options: options })
    } else {
      for (let i = 0; i * size < value.length; i++) {
        fresh.push({ name: n.session + "." + String(i), value: value.slice(i * size, (i + 1) * size), options: options })
      }
    }
    const out = this.clean(jar, n).filter((c) => !fresh.some((f) => f.name === c.name))
    return out.concat(fresh)
  }

  encode(token: GodeAuthJWT, salt: string): string {
    return __godeAuthEncode(JSON.stringify(token), this.secret(), salt, this.maxAge())
  }

  decode(value: string, salt: string): GodeAuthJWT | null {
    const payload = __godeAuthDecode(value, this.secret(), salt)
    if (payload === null) {
      return null
    }
    return JSON.parse(payload) as GodeAuthJWT
  }

  // The session of the request's cookies, and the cookies that renew or
  // delete it.
  async session(jar: Record<string, string>, n: GodeAuthNames, update: boolean, data: unknown): Promise<GodeAuthOutcome> {
    const out = godeAuthOutcome()
    out.noStore = !update
    const stored = this.storedToken(jar, n.session)
    if (stored === "") {
      return out
    }
    let payload: GodeAuthJWT | null = null
    try {
      payload = this.decode(stored, n.session)
    } catch (e) {
      payload = null
    }
    if (payload === null) {
      this.logError(new GodeAuthError("JWTSessionError", "Invalid JWT"))
      out.cookies = this.clean(jar, n)
      return out
    }
    const token = update ? await this.jwt({ token: payload, trigger: "update", session: data }) : await this.jwt({ token: payload, session: data })
    if (token === null) {
      out.cookies = this.clean(jar, n)
      return out
    }
    const expires = new Date(Date.now() + this.maxAge() * 1000).toISOString()
    const session: GodeAuthSession = { user: { name: token.name, email: token.email, image: token.picture }, expires: expires }
    out.body = await this.sessionOf(session, token)
    out.cookies = this.chunk(jar, n, this.encode(token, n.session))
    return out
  }

  provider(id: string): GodeAuthProvider | null {
    for (const p of this.config.providers) {
      if (p.id === id) {
        return p
      }
    }
    return null
  }

  // callback/credentials: the user authorize gives, signed in.
  async signInCredentials(provider: GodeAuthProvider, body: Record<string, string>, url: string, jar: Record<string, string>, n: GodeAuthNames, callbackUrl: string): Promise<GodeAuthOutcome> {
    const credentials: Record<string, unknown> = {}
    for (const k of Object.keys(body)) {
      credentials[k] = body[k]
    }
    const request = new Request(url, { method: "POST", body: JSON.stringify(body) })
    const found = await provider.authorize(credentials, request)
    if (found === null || found === undefined) {
      throw new GodeCredentialsSignin()
    }
    const user = found as GodeAuthUser
    if (user.id === undefined) {
      user.id = crypto.randomUUID()
    }
    const id = user.id
    const account: GodeAuthAccount = { providerAccountId: id, type: "credentials", provider: provider.id }
    const initial: GodeAuthJWT = { name: user.name, email: user.email, picture: user.image, sub: id }
    const token = await this.jwt({ token: initial, user: user, account: account, isNewUser: false, trigger: "signIn" })
    const out = godeAuthOutcome()
    out.cookies = token === null ? this.clean(jar, n) : this.chunk(jar, n, this.encode(token, n.session))
    out.redirect = callbackUrl
    return out
  }

  // handle answers a request to the route handlers: Auth.js's actions.
  async handle(request: Request): Promise<Response> {
    const url = new URL(request.url)
    const base = this.basePath()
    if (!url.pathname.startsWith(base + "/")) {
      return Response.json("Bad request.", { status: 400 })
    }
    const parts = url.pathname.slice(base.length + 1).split("/")
    const action = parts[0]
    const providerId = parts.length > 1 ? parts[1] : ""
    const post = request.method === "POST"
    const actions = post ? ["callback", "session", "signin", "signout"] : ["callback", "csrf", "error", "providers", "session", "signin", "signout", "verify-request"]
    if (!actions.includes(action)) {
      return Response.json("Bad request.", { status: 400 })
    }
    const returnsURL = request.headers.has("x-auth-return-redirect")
    try {
      const out = await this.act(request, url, action, providerId, post)
      return this.respond(out, returnsURL)
    } catch (e) {
      const error = e instanceof Error ? e : new Error(String(e))
      this.logError(error)
      if (post && action === "session") {
        return Response.json(null, { status: 400 })
      }
      const authError = e instanceof GodeAuthError ? e : null
      const type = authError !== null && godeAuthClientErrors.includes(authError.type) ? authError.type : "Configuration"
      const params = new URLSearchParams({ error: type })
      if (e instanceof GodeCredentialsSignin) {
        params.set("code", e.code)
      }
      const kind = authError !== null ? authError.kind : "error"
      const pages = this.config.pages
      const page = kind === "signIn" ? pages?.signIn : kind === "signOut" ? pages?.signOut : pages?.error
      const target = url.origin + (page ?? base + "/" + kind.toLowerCase()) + "?" + params.toString()
      if (returnsURL) {
        return Response.json({ url: target })
      }
      return Response.redirect(target, 302)
    }
  }

  respond(out: GodeAuthOutcome, returnsURL: boolean): Response {
    const headers = new Headers()
    for (const c of out.cookies) {
      headers.append("set-cookie", godeAuthSerialize(c))
    }
    if (out.redirect !== "") {
      if (returnsURL) {
        headers.set("content-type", "application/json")
        return new Response(JSON.stringify({ url: out.redirect }), { status: 200, headers: headers })
      }
      headers.set("location", out.redirect)
      return new Response(null, { status: 302, headers: headers })
    }
    if (out.html !== "") {
      headers.set("content-type", "text/html")
      return new Response(out.html, { status: out.status, headers: headers })
    }
    headers.set("content-type", "application/json")
    if (out.noStore) {
      headers.set("cache-control", "private, no-cache, no-store")
      headers.set("expires", "0")
      headers.set("pragma", "no-cache")
    }
    return new Response(JSON.stringify(out.body), { status: out.status, headers: headers })
  }

  async act(request: Request, url: URL, action: string, providerId: string, post: boolean): Promise<GodeAuthOutcome> {
    const origin = url.origin
    const n = this.names(origin)
    const jar = godeAuthParseCookies(request.headers.get("cookie") ?? "")
    const body: Record<string, string> = {}
    if (post) {
      const type = request.headers.get("content-type") ?? ""
      if (type.includes("application/x-www-form-urlencoded") || type.includes("multipart/form-data")) {
        const form = await request.formData()
        for (const k of form.keys()) {
          const v = form.get(k)
          if (typeof v === "string") {
            body[k] = v
          }
        }
      }
    }
    const secret = this.secret()
    const cookies: GodeAuthSetCookie[] = []
    // The CSRF token of the csrf cookie, when it is one this secret
    // signed, or a new one; a POST's body carries it back.
    let csrfToken = ""
    let csrfVerified = false
    const stored = jar[n.csrf] ?? ""
    if (stored !== "") {
      const bar = stored.indexOf("|")
      const token = bar < 0 ? stored : stored.slice(0, bar)
      const hash = bar < 0 ? "" : stored.slice(bar + 1)
      if (hash === __godeAuthSha256(token + secret)) {
        csrfToken = token
        csrfVerified = post && token === body.csrfToken
      }
    }
    if (csrfToken === "") {
      csrfToken = __godeAuthRandom()
      cookies.push({ name: n.csrf, value: csrfToken + "|" + __godeAuthSha256(csrfToken + secret), options: n.csrfOptions })
    }
    const param = body.callbackUrl ?? url.searchParams.get("callbackUrl") ?? ""
    const remembered = jar[n.callback] ?? ""
    let callbackUrl = origin
    if (param !== "") {
      callbackUrl = await this.redirectTo(param, origin)
    } else if (remembered !== "") {
      callbackUrl = await this.redirectTo(remembered, origin)
    }
    if (callbackUrl !== remembered) {
      cookies.push({ name: n.callback, value: callbackUrl, options: n.callbackOptions })
    }
    const checkCSRF = (): void => {
      if (!csrfVerified) {
        throw new GodeAuthError("MissingCSRF", "CSRF token was missing during an action " + action)
      }
    }
    let out = godeAuthOutcome()
    if (!post && action === "csrf") {
      out.body = { csrfToken: csrfToken }
      out.noStore = true
    } else if (!post && action === "providers") {
      const list: Record<string, unknown> = {}
      for (const p of this.config.providers) {
        list[p.id] = { id: p.id, name: p.name, type: p.type, signinUrl: origin + this.basePath() + "/signin/" + p.id, callbackUrl: origin + this.basePath() + "/callback/" + p.id }
      }
      out.body = list
    } else if (action === "session") {
      if (post) {
        checkCSRF()
      }
      let data: unknown = undefined
      if (post) {
        data = body.data
      }
      out = await this.session(jar, n, post, data)
    } else if (post && action === "callback") {
      const provider = this.provider(providerId)
      if (provider === null || provider.type !== "credentials") {
        throw new GodeAuthError("InvalidProvider", "Unsupported provider " + providerId)
      }
      checkCSRF()
      out = await this.signInCredentials(provider, body, url.href, jar, n, callbackUrl)
    } else if (post && action === "signout") {
      checkCSRF()
      out.cookies = this.clean(jar, n)
      out.redirect = callbackUrl
    } else if (!post && action === "signin" && this.config.pages?.signIn !== undefined) {
      out.redirect = origin + this.config.pages.signIn + "?" + new URLSearchParams({ callbackUrl: callbackUrl }).toString()
    } else {
      // signin, signout, error and verify-request: Auth.js's pages, as
      // a plain page.
      const error = url.searchParams.get("error") ?? ""
      out.html = "<!DOCTYPE html><html><head><meta charset=\"utf-8\"><title>" + action + "</title></head><body><main><h1>" + action + "</h1>" + (error !== "" ? "<p>" + error.replace(/[<>&"]/g, "") + "</p>" : "") + "</main></body></html>"
      out.status = action === "error" ? 400 : 200
    }
    out.cookies = cookies.concat(out.cookies)
    return out
  }

  // The origin a server function's request has, as the headers tell.
  async origin(): Promise<string> {
    const h = await headers()
    const host = h.get("x-forwarded-host") ?? h.get("host") ?? "localhost"
    const proto = h.get("x-forwarded-proto") ?? (host.startsWith("localhost") || host.startsWith("127.") ? "http" : "https")
    return proto.split(",")[0].trim() + "://" + host.split(",")[0].trim()
  }

  async auth(): Promise<GodeAuthSession | null> {
    const h = await headers()
    const origin = await this.origin()
    const jar = godeAuthParseCookies(h.get("cookie") ?? "")
    const out = await this.session(jar, this.names(origin), false, undefined)
    return out.body === null ? null : (out.body as GodeAuthSession)
  }

  async applyCookies(list: GodeAuthSetCookie[]): Promise<void> {
    const jar = await cookies()
    for (const c of list) {
      if (c.value === "" && c.options.maxAge === 0) {
        jar.delete(c.name)
      } else {
        jar.set(c.name, c.value, { maxAge: c.options.maxAge, path: c.options.path, httpOnly: c.options.httpOnly, secure: c.options.secure, sameSite: c.options.sameSite })
      }
    }
  }

  async signIn(provider?: string, options?: FormData | Record<string, unknown>): Promise<string> {
    const h = await headers()
    const origin = await this.origin()
    const fields: Record<string, string> = {}
    let shouldRedirect = true
    let redirectTo = ""
    if (options instanceof FormData) {
      for (const k of options.keys()) {
        const v = options.get(k)
        if (typeof v === "string") {
          fields[k] = v
        }
      }
    } else if (options !== undefined) {
      for (const k of Object.keys(options)) {
        const v = options[k]
        if (k === "redirect") {
          shouldRedirect = v !== false
        } else if (typeof v === "string") {
          fields[k] = v
        } else if (typeof v === "number" || typeof v === "boolean") {
          fields[k] = String(v)
        }
      }
    }
    if ("redirectTo" in fields) {
      redirectTo = fields.redirectTo
      delete fields.redirectTo
    }
    if ("redirect" in fields) {
      shouldRedirect = fields.redirect !== "false"
      delete fields.redirect
    }
    const callbackUrl = redirectTo !== "" ? redirectTo : h.get("referer") ?? "/"
    const signInURL = origin + this.basePath() + "/signin"
    const found = provider !== undefined ? this.provider(provider) : null
    if (found === null || found.type !== "credentials") {
      const target = signInURL + "?" + new URLSearchParams({ callbackUrl: callbackUrl }).toString()
      if (shouldRedirect) {
        redirect(target)
      }
      return target
    }
    const n = this.names(origin)
    const jar = godeAuthParseCookies(h.get("cookie") ?? "")
    fields.callbackUrl = callbackUrl
    const target = await this.redirectTo(callbackUrl, origin)
    const out = await this.signInCredentials(found, fields, origin + this.basePath() + "/callback/" + found.id, jar, n, target)
    await this.applyCookies(out.cookies)
    if (shouldRedirect) {
      redirect(out.redirect)
    }
    return out.redirect
  }

  async signOut(options?: GodeAuthSignOutOptions): Promise<void> {
    const h = await headers()
    const origin = await this.origin()
    const n = this.names(origin)
    const jar = godeAuthParseCookies(h.get("cookie") ?? "")
    const target = await this.redirectTo(options?.redirectTo ?? h.get("referer") ?? "/", origin)
    await this.applyCookies(this.clean(jar, n))
    if (options?.redirect ?? true) {
      redirect(target)
    }
  }
}

// GodeAuthGetTokenParams are getToken's of next-auth/jwt: the request,
// and the secret (or secrets, the first one that opens the token), the
// cookie and the salt Auth.js wrote the session token with.
export interface GodeAuthGetTokenParams {
  req: Request
  secret?: string | string[]
  secureCookie?: boolean
  cookieName?: string
  salt?: string
}

// godeAuthChunkIndex orders a session token's chunk cookies as Auth.js's
// session store does: by the number after the name's last dot, 0 if none.
function godeAuthChunkIndex(name: string): number {
  const parts = name.split(".")
  const n = Number.parseInt(parts[parts.length - 1] ?? "0")
  return Number.isNaN(n) ? 0 : n
}

// godeGetToken is next-auth/jwt's getToken: the claims of the request's
// session token, from its cookie (its chunks joined) or else an
// Authorization: Bearer header; null when there is none, or it does not
// open with the secret and salt or has expired.
export async function godeGetToken(params: GodeAuthGetTokenParams): Promise<GodeAuthJWT | null> {
  const cookieName = params.cookieName ?? ((params.secureCookie ?? false) ? "__Secure-" : "") + "authjs.session-token"
  const salt = params.salt ?? cookieName
  const jar = godeAuthParseCookies(params.req.headers.get("cookie") ?? "")
  const keys = Object.keys(jar).filter((k) => k === cookieName || k.startsWith(cookieName + "."))
  keys.sort((a, b) => godeAuthChunkIndex(a) - godeAuthChunkIndex(b))
  let token = keys.map((k) => jar[k]).join("")
  const authorization = params.req.headers.get("authorization")
  if (token === "" && authorization !== null && authorization.split(" ")[0] === "Bearer") {
    try {
      token = decodeURIComponent(authorization.split(" ")[1] ?? "undefined")
    } catch {
      return null
    }
  }
  if (token === "") {
    return null
  }
  const secret = params.secret
  if (secret === undefined || secret === "" || Array.isArray(secret) && secret.length === 0) {
    throw new GodeAuthError("MissingSecret", "Must pass ` + "`secret`" + ` if not set to JWT getToken()")
  }
  const secrets = Array.isArray(secret) ? secret : [secret]
  for (const s of secrets) {
    const payload = __godeAuthDecode(token, s, salt)
    if (payload !== null) {
      return JSON.parse(payload) as GodeAuthJWT
    }
  }
  return null
}

export default function godeNextAuth(config: GodeNextAuthConfig): GodeNextAuthResult {
  const instance = new GodeAuth(config)
  return {
    handlers: {
      GET: (request: Request) => instance.handle(request),
      POST: (request: Request) => instance.handle(request),
    },
    auth: () => instance.auth(),
    signIn: (provider?: string, options?: FormData | Record<string, unknown>) => instance.signIn(provider, options),
    signOut: (options?: GodeAuthSignOutOptions) => instance.signOut(options),
  }
}
`

// authIntrinsics are the runtime functions AuthSource calls.
var authIntrinsics = map[string]struct {
	params []*Type
	result *Type
}{
	"__godeAuthEncode": {[]*Type{String, String, String, Number}, String},
	"__godeAuthDecode": {[]*Type{String, String, String}, NullableOf(String)},
	"__godeAuthSha256": {[]*Type{String}, String},
	"__godeAuthRandom": {nil, String},
}

// IsAuthIntrinsic reports whether name is one of authIntrinsics.
func IsAuthIntrinsic(name string) bool {
	_, ok := authIntrinsics[name]
	return ok
}

func (c *Checker) authCall(e *syntax.CallExpr, name string) *Type {
	sig := authIntrinsics[name]
	if len(e.Args) != len(sig.params) {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d arguments", name, len(sig.params))
		c.args(e.Args)
		return Invalid
	}
	for i, a := range e.Args {
		c.want(a, c.expr(a, sig.params[i]), sig.params[i])
	}
	return sig.result
}
