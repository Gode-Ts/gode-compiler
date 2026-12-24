package check

// The Next.js modules (next, next/server, next/navigation, next/headers,
// next/cache, next/link, next/image) and the Web API a route handler uses
// (Request, Response, Headers, FormData, URL, URLSearchParams) are
// TypeScript of the program, NextSource, added to it when it is a gonext
// app or imports a next module. They read the request being served
// through functions of github.com/Gode-Ts/gonext, by its handle.

// GonextAppFile is the file gonext writes the functions that render an
// app's files in.
const GonextAppFile = "gode_gonext_app.tsx"

// NextFile is the file NextSource is added as.
const NextFile = "gode_next.tsx"

// nextExports lists what each module gives; nextDefaults names a
// module's default export.
var nextExports = map[string]map[string]bool{
	"next":            {"Metadata": true, "NextPage": true, "TemplateString": true, "Icons": true},
	"next/server":     {"NextRequest": true, "NextResponse": true},
	"next/navigation": {"notFound": true, "redirect": true, "permanentRedirect": true, "unstable_rethrow": true},
	"next/headers":    {"cookies": true, "headers": true},
	"next/cache":      {"revalidatePath": true, "revalidateTag": true},
	"next/link":       {},
	"next/image":      {},
}

var nextDefaults = map[string]string{"next/link": "Link", "next/image": "Image"}

// IsNextModule reports whether name is a module NextSource gives.
func IsNextModule(name string) bool {
	_, ok := nextExports[name]
	return ok
}

// NextSource is the library's TypeScript.
const NextSource = `// gode's Next.js: the Web API of route handlers and the next modules.
// title.template of a layout applies to the titles below it ("%s ·
// Tareas"); title.default is the layout's own; title.absolute skips the
// templates above.
export type TemplateString = {
  default?: string
  template?: string
  absolute?: string
}

export type Metadata = {
  title?: string | TemplateString
  description?: string
  keywords?: string[]
  robots?: string
  icons?: string | Icons
}

// Icons is metadata.icons of each kind: the head's <link rel="icon">,
// <link rel="shortcut icon"> and <link rel="apple-touch-icon">.
export type Icons = {
  icon?: string
  shortcut?: string
  apple?: string
}

// HeadersInit is what headers are made from: other headers, or an object
// of them.
export type HeadersInit = Headers | Record<string, string>

export interface ResponseInit {
  status?: number
  statusText?: string
  headers?: HeadersInit
}

// MiddlewareResponseInit is what NextResponse.next and rewrite take: the
// response's, and the headers the request goes on with.
export interface MiddlewareResponseInit {
  status?: number
  statusText?: string
  headers?: HeadersInit
  request?: { headers?: HeadersInit }
}

export interface RequestInit {
  method?: string
  body?: string | Blob
  headers?: HeadersInit
  signal?: AbortSignal
}

// DOMException is the Web API's error of a name: an AbortError or a
// TimeoutError of a signal.
export class DOMException extends Error {
  constructor(message?: string, name?: string) {
    super(message ?? "")
    this.name = name ?? "Error"
  }
}

export interface AddEventListenerOptions {
  once?: boolean
}

interface GodeAbortListener {
  listener: () => void
  once: boolean
}

// AbortSignal tells whoever listens that an operation was given up on:
// its controller's abort(reason), or AbortSignal.timeout(ms)'s, which
// fetch gives up after.
export class AbortSignal {
  aborted: boolean
  reason: unknown
  onabort: (() => void) | null
  private timeoutMs: number
  private listeners: GodeAbortListener[]

  constructor() {
    this.aborted = false
    this.reason = undefined
    this.onabort = null
    this.timeoutMs = -1
    this.listeners = []
  }

  static timeout(ms: number): AbortSignal {
    const s = new AbortSignal()
    s.timeoutMs = ms
    return s
  }

  static abort(reason?: unknown): AbortSignal {
    const s = new AbortSignal()
    s.gonextAbort(reason)
    return s
  }

  addEventListener(type: string, listener: () => void, options?: AddEventListenerOptions | boolean): void {
    if (type !== "abort" || this.listeners.some((l) => l.listener === listener)) {
      return
    }
    const once = typeof options === "object" && options.once === true
    this.listeners.push({ listener: listener, once: once })
  }

  removeEventListener(type: string, listener: () => void): void {
    if (type === "abort") {
      this.listeners = this.listeners.filter((l) => l.listener !== listener)
    }
  }

  // throwIfAborted throws the reason: gode throws Errors only, so a
  // reason of another kind is thrown as an Error of its text.
  throwIfAborted(): void {
    if (!this.aborted) {
      return
    }
    const reason = this.reason
    if (reason instanceof Error) {
      throw reason
    }
    throw new Error(String(reason))
  }

  gonextAbort(reason?: unknown): void {
    if (this.aborted) {
      return
    }
    this.aborted = true
    this.reason = reason === undefined ? new DOMException("This operation was aborted", "AbortError") : reason
    const listeners = this.listeners
    this.listeners = listeners.filter((l) => !l.once)
    if (this.onabort !== null) {
      this.onabort()
    }
    for (const l of listeners) {
      l.listener()
    }
  }

  gonextTimeout(): number {
    return this.timeoutMs
  }
}

// AbortController aborts its signal.
export class AbortController {
  readonly signal: AbortSignal

  constructor() {
    this.signal = new AbortSignal()
  }

  abort(reason?: unknown): void {
    this.signal.gonextAbort(reason)
  }
}

// ---- bytes and streams ----

// ArrayBuffer is bytes, as a digest gives them, read through a
// Uint8Array.
export class ArrayBuffer {
  gonextData: string

  constructor(length?: number) {
    this.gonextData = __gonextBytesOf(new Array<number>(length ?? 0).fill(0))
  }

  static gonextOf(bytes: string): ArrayBuffer {
    const b = new ArrayBuffer()
    b.gonextData = bytes
    return b
  }

  get byteLength(): number {
    return __gonextByteLen(this.gonextData)
  }

  slice(start?: number, end?: number): ArrayBuffer {
    return ArrayBuffer.gonextOf(__gonextByteSlice(this.gonextData, start ?? 0, end ?? this.byteLength))
  }
}

// Uint8Array is bytes, which gode holds as a Go string holds them: made of
// numbers, of an ArrayBuffer, by TextEncoder, or read from a stream. Its
// length, subarray, slice, the reading of a byte, bytes[i], and for...of
// are supported.
export class Uint8Array {
  gonextData: string

  // input is a length, numbers or an ArrayBuffer.
  constructor(input?: unknown) {
    if (typeof input === "number") {
      this.gonextData = __gonextBytesOf(new Array<number>(input).fill(0))
    } else if (input instanceof ArrayBuffer) {
      this.gonextData = input.gonextData
    } else if (Array.isArray(input)) {
      this.gonextData = __gonextBytesOf(input.map((x) => Number(x)))
    } else {
      this.gonextData = ""
    }
  }

  get buffer(): ArrayBuffer {
    return ArrayBuffer.gonextOf(this.gonextData)
  }

  gonextValues(): number[] {
    return __gonextByteValues(this.gonextData)
  }

  join(separator?: string): string {
    return this.gonextValues().join(separator ?? ",")
  }

  static gonextOf(bytes: string): Uint8Array {
    const u = new Uint8Array()
    u.gonextData = bytes
    return u
  }

  get length(): number {
    return __gonextByteLen(this.gonextData)
  }

  get byteLength(): number {
    return __gonextByteLen(this.gonextData)
  }

  subarray(start?: number, end?: number): Uint8Array {
    return Uint8Array.gonextOf(__gonextByteSlice(this.gonextData, start ?? 0, end ?? this.length))
  }

  slice(start?: number, end?: number): Uint8Array {
    return this.subarray(start, end)
  }

  gonextAt(i: number): number | undefined {
    return __gonextByteAt(this.gonextData, i)
  }
}

// TextEncoder writes text as UTF-8.
export class TextEncoder {
  readonly encoding: string

  constructor() {
    this.encoding = "utf-8"
  }

  encode(input?: string): Uint8Array {
    return Uint8Array.gonextOf(input ?? "")
  }
}

// TextDecoder reads UTF-8, invalid bytes as U+FFFD; decode(bytes, {
// stream: true }) keeps a character the bytes end inside of for the next.
export class TextDecoder {
  readonly encoding: string
  private pending: string
  private started: boolean

  constructor(label?: string) {
    const name = (label ?? "utf-8").toLowerCase()
    if (name !== "utf-8" && name !== "utf8" && name !== "unicode-1-1-utf-8") {
      throw new RangeError("The \"" + (label ?? "") + "\" encoding is not supported")
    }
    this.encoding = "utf-8"
    this.pending = ""
    this.started = false
  }

  decode(input?: Uint8Array, options?: { stream?: boolean }): string {
    const stream = options?.stream ?? false
    const out = __gonextUTF8Decode(this.pending + (input?.gonextData ?? ""), stream)
    this.pending = out[1]
    let text = out[0]
    if (!this.started && text.startsWith("\uFEFF")) {
      text = text.slice(1)
    }
    this.started = stream && (this.started || text !== "" || out[0] !== "")
    return text
  }
}

// Uint32Array is numbers of 32 bits, held as their bytes, little-endian,
// as getRandomValues fills them. Its length, the reading of a number,
// xs[i], and for...of are supported.
export class Uint32Array {
  gonextData: string

  constructor(input?: number | number[]) {
    if (typeof input === "number") {
      this.gonextData = __gonextBytesOf(new Array<number>(input * 4).fill(0))
    } else {
      this.gonextData = __gonextUint32Of(input ?? [])
    }
  }

  get length(): number {
    return __gonextByteLen(this.gonextData) / 4
  }

  get byteLength(): number {
    return __gonextByteLen(this.gonextData)
  }

  gonextAt(i: number): number | undefined {
    return __gonextUint32At(this.gonextData, i)
  }

  gonextValues(): number[] {
    return __gonextUint32Values(this.gonextData)
  }

  join(separator?: string): string {
    return this.gonextValues().join(separator ?? ",")
  }
}

// GonextSubtleCrypto is crypto.subtle: its digest, of SHA-1, SHA-256,
// SHA-384 and SHA-512.
export class GonextSubtleCrypto {
  // data is a Uint8Array or an ArrayBuffer.
  async digest(algorithm: string | { name: string }, data: unknown): Promise<ArrayBuffer> {
    const name = typeof algorithm === "string" ? algorithm : algorithm.name
    let bytes = ""
    if (data instanceof Uint8Array) {
      bytes = data.gonextData
    } else if (data instanceof ArrayBuffer) {
      bytes = data.gonextData
    } else {
      throw new TypeError("The \"data\" argument must be an instance of ArrayBuffer or ArrayBufferView")
    }
    const out = __gonextDigest(name, bytes)
    if (out === null) {
      throw new DOMException("Unrecognized algorithm name", "NotSupportedError")
    }
    return ArrayBuffer.gonextOf(out)
  }
}

// GonextCrypto is the Web Crypto of globalThis.crypto: random bytes, of
// at most 65,536, random UUIDs and subtle's digest.
export class GonextCrypto {
  readonly subtle: GonextSubtleCrypto

  constructor() {
    this.subtle = new GonextSubtleCrypto()
  }

  // array is a Uint8Array or a Uint32Array, filled.
  getRandomValues<T>(array: T): T {
    const target: unknown = array
    if (target instanceof Uint8Array) {
      target.gonextData = this.gonextRandom(target.byteLength)
    } else if (target instanceof Uint32Array) {
      target.gonextData = this.gonextRandom(target.byteLength)
    } else {
      throw new TypeError("The \"typedArray\" argument must be an instance of Int8Array, Int16Array, Int32Array, Uint8Array, Uint16Array, Uint32Array, or Uint8ClampedArray.")
    }
    return array
  }

  private gonextRandom(n: number): string {
    if (n > 65536) {
      throw new DOMException("The requested length exceeds 65,536 bytes", "QuotaExceededError")
    }
    return __gonextRandomBytes(n)
  }

  randomUUID(): string {
    return __gonextRandomUUID()
  }
}

export const gonextCrypto = new GonextCrypto()

// btoa is the base64 of text whose characters are bytes, of U+0000 to
// U+00FF.
export function btoa(data: string): string {
  const out = __gonextBtoa(data)
  if (out === null) {
    throw new DOMException("Invalid character", "InvalidCharacterError")
  }
  return out
}

// atob reads base64 as Node does, forgiving: of whitespace, and of no
// padding; each byte is a character.
export function atob(data: string): string {
  const out = __gonextAtob(data)
  if (out[1] === "length") {
    throw new DOMException("The string to be decoded is not correctly encoded.", "InvalidCharacterError")
  }
  if (out[1] !== "") {
    throw new DOMException("Invalid character", "InvalidCharacterError")
  }
  return out[0]
}

// UnderlyingDefaultSource is what new ReadableStream(source) reads from:
// start, called as it is made, enqueues chunks; cancel is called when the
// one reading it gives up (a client that goes away).
export interface UnderlyingDefaultSource<T> {
  start?(controller: ReadableStreamDefaultController<T>): void | Promise<void>
  cancel?(reason?: unknown): void | Promise<void>
}

export type UnderlyingSource<T> = UnderlyingDefaultSource<T>

// ReadableStreamDefaultController enqueues a stream's chunks and ends it.
export class ReadableStreamDefaultController<T> {
  private pushFn: (chunk: T) => void
  private closeFn: () => void
  private failFn: (reason: unknown) => void

  constructor(push: (chunk: T) => void, close: () => void, fail: (reason: unknown) => void) {
    this.pushFn = push
    this.closeFn = close
    this.failFn = fail
  }

  enqueue(chunk: T): void {
    this.pushFn(chunk)
  }

  close(): void {
    this.closeFn()
  }

  error(reason?: unknown): void {
    this.failFn(reason)
  }
}

// ReadableStream is chunks that come as its source enqueues them: piped
// through a TransformStream, or the body of a Response, which gonext sends
// as they come. Its source's start runs once the code that made it lets
// go (it returns or awaits).
export class ReadableStream<T> {
  locked: boolean
  // The text of a body new Response(text) has, which a Response made of
  // it takes whole.
  gonextText: string | null
  private queue: T[]
  private state: string
  private failure: unknown
  private sink: ((chunk: T) => void) | null
  private ended: ((failure: unknown, failed: boolean) => void) | null
  private source: UnderlyingDefaultSource<T> | null
  private upstream: (() => void) | null

  constructor(source?: UnderlyingDefaultSource<T>) {
    this.locked = false
    this.gonextText = null
    this.queue = []
    this.state = "readable"
    this.failure = undefined
    this.sink = null
    this.ended = null
    this.source = source ?? null
    this.upstream = null
    const controller = new ReadableStreamDefaultController<T>(
      (chunk) => this.gonextPush(chunk),
      () => this.gonextClose(),
      (reason) => this.gonextFail(reason),
    )
    if (source !== undefined && source.start !== undefined) {
      void source.start(controller)
    }
  }

  gonextPush(chunk: T): void {
    if (this.state !== "readable") {
      throw new TypeError("Invalid state: Controller is already closed")
    }
    const sink = this.sink
    if (sink !== null) {
      sink(chunk)
      return
    }
    this.queue.push(chunk)
  }

  gonextClose(): void {
    if (this.state !== "readable") {
      throw new TypeError("Invalid state: Controller is already closed")
    }
    this.state = "closed"
    const ended = this.ended
    if (ended !== null) {
      ended(undefined, false)
    }
  }

  gonextFail(reason: unknown): void {
    if (this.state !== "readable") {
      return
    }
    this.state = "errored"
    this.failure = reason
    this.queue = []
    const ended = this.ended
    if (ended !== null) {
      ended(reason, true)
    }
  }

  // gonextPipe locks the stream to sink, which gets the chunks queued and
  // those enqueued after, and ended, which is told how it ends.
  gonextPipe(sink: (chunk: T) => void, ended: (failure: unknown, failed: boolean) => void): void {
    if (this.locked) {
      throw new TypeError("ReadableStream is locked")
    }
    this.locked = true
    const queued = this.queue
    this.queue = []
    for (const chunk of queued) {
      sink(chunk)
    }
    this.sink = sink
    this.ended = ended
    if (this.state === "closed") {
      ended(undefined, false)
    } else if (this.state === "errored") {
      ended(this.failure, true)
    }
  }

  // gonextFinish closes the stream if nothing ended it yet.
  gonextFinish(): void {
    if (this.state === "readable") {
      this.gonextClose()
    }
  }

  gonextUpstream(cancel: () => void): void {
    this.upstream = cancel
  }

  // gonextCancelUpstream gives up the stream this one is piped from.
  gonextCancelUpstream(): void {
    const upstream = this.upstream
    this.upstream = null
    if (upstream !== null) {
      upstream()
    }
  }

  // gonextCancel gives the stream up: its source's cancel is called, and
  // the stream it is piped from, if any, is given up too.
  gonextCancel(reason: unknown): void {
    if (this.state !== "readable") {
      return
    }
    this.state = "closed"
    this.queue = []
    this.sink = null
    this.ended = null
    const source = this.source
    if (source !== null && source.cancel !== undefined) {
      void source.cancel(reason)
    }
    this.gonextCancelUpstream()
  }

  async cancel(reason?: unknown): Promise<void> {
    this.gonextCancel(reason)
  }

  pipeThrough<U>(transform: TransformStream<T, U>): ReadableStream<U> {
    transform.gonextFrom(this)
    return transform.readable
  }
}

// Transformer is what new TransformStream(transformer) does to each chunk:
// start, called as it is made, transform of each chunk and flush once they
// end, which enqueue what the stream gives. They are synchronous in gode.
export interface Transformer<I, O> {
  start?(controller: TransformStreamDefaultController<O>): void
  transform?(chunk: I, controller: TransformStreamDefaultController<O>): void
  flush?(controller: TransformStreamDefaultController<O>): void
}

// TransformStreamDefaultController enqueues what a TransformStream gives.
export class TransformStreamDefaultController<O> {
  private out: ReadableStream<O>

  constructor(out: ReadableStream<O>) {
    this.out = out
  }

  enqueue(chunk: O): void {
    this.out.gonextPush(chunk)
  }

  // error ends the stream with reason, and gives up the one piped in.
  error(reason?: unknown): void {
    this.out.gonextFail(reason)
    this.out.gonextCancelUpstream()
  }

  terminate(): void {
    this.out.gonextFinish()
    this.out.gonextCancelUpstream()
  }
}

// TransformStream gives, as its readable, what its transformer makes of
// the chunks of the stream piped through it.
export class TransformStream<I, O> {
  readonly readable: ReadableStream<O>
  private transformer: Transformer<I, O> | null
  private controller: TransformStreamDefaultController<O>

  constructor(transformer?: Transformer<I, O>) {
    this.readable = new ReadableStream<O>()
    this.transformer = transformer ?? null
    this.controller = new TransformStreamDefaultController<O>(this.readable)
    if (transformer !== undefined && transformer.start !== undefined) {
      transformer.start(this.controller)
    }
  }

  gonextFrom(source: ReadableStream<I>): void {
    const out = this.readable
    const controller = this.controller
    const transformer = this.transformer
    out.gonextUpstream(() => source.gonextCancel(undefined))
    source.gonextPipe(
      (chunk) => {
        try {
          if (transformer !== null && transformer.transform !== undefined) {
            transformer.transform(chunk, controller)
          } else {
            controller.enqueue(chunk as unknown as O)
          }
        } catch (error) {
          out.gonextFail(error)
          out.gonextCancelUpstream()
        }
      },
      (failure, failed) => {
        if (failed) {
          out.gonextFail(failure)
          return
        }
        try {
          if (transformer !== null && transformer.flush !== undefined) {
            transformer.flush(controller)
          }
          out.gonextFinish()
        } catch (error) {
          out.gonextFail(error)
        }
      },
    )
  }
}

function gonextSleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms))
}

// fetch sends a request with Go's net/http: what it rejects with is a
// TypeError, "fetch failed", or a TimeoutError of its signal's timeout.
export async function fetch(input: string | URL, init?: RequestInit): Promise<Response> {
  const url = typeof input === "string" ? input : input.href
  const headers = new Headers(init?.headers)
  const body = init?.body
  let sent: string | null = null
  if (typeof body === "string") {
    sent = body
  } else if (body instanceof Blob) {
    // A Blob's bytes, of its type unless the headers name one.
    sent = body.gonextBytes()
    if (body.type !== "" && !headers.has("content-type")) {
      headers.set("content-type", body.type)
    }
  }
  const out = __gonextFetch(init?.method ?? "GET", url, headers.gonextFlat(), sent, init?.signal?.gonextTimeout() ?? -1)
  const got = new Headers()
  for (let i = 3; i + 1 < out.length; i += 2) {
    got.append(out[i], out[i + 1])
  }
  const response = new Response(out[2], { status: Number(out[0]), statusText: out[1] })
  response.headers = got
  return response
}

// Headers are the request's (read through its handle) or a list of their
// own.
export class Headers {
  private handle: number
  private list: string[][]

  constructor(init?: HeadersInit) {
    this.handle = -1
    this.list = []
    if (init instanceof Headers) {
      // A copy of them: each name once, its values joined, but each
      // Set-Cookie on its own, as the Web API keeps them.
      const seen: string[] = []
      for (const k of init.keys()) {
        if (!seen.includes(k)) {
          seen.push(k)
          if (k === "set-cookie") {
            for (const c of init.getSetCookie()) {
              this.list.push([k, c])
            }
            continue
          }
          const v = init.get(k)
          if (v !== null) {
            this.list.push([k, v])
          }
        }
      }
    } else if (init !== undefined) {
      for (const k of Object.keys(init)) {
        this.list.push([k.toLowerCase(), init[k]])
      }
    }
  }

  static gonextOf(handle: number): Headers {
    const h = new Headers()
    h.handle = handle
    return h
  }

  get(name: string): string | null {
    if (this.handle >= 0) {
      return __gonextHeader(this.handle, name)
    }
    const n = name.toLowerCase()
    const vs: string[] = []
    for (const kv of this.list) {
      if (kv[0] === n) {
        vs.push(kv[1])
      }
    }
    return vs.length > 0 ? vs.join(", ") : null
  }

  has(name: string): boolean {
    return this.get(name) !== null
  }

  // getSetCookie is each Set-Cookie header, apart.
  getSetCookie(): string[] {
    if (this.handle >= 0) {
      const v = __gonextHeader(this.handle, "set-cookie")
      return v === null ? [] : [v]
    }
    return this.list.filter((kv) => kv[0] === "set-cookie").map((kv) => kv[1])
  }

  set(name: string, value: string): void {
    this.delete(name)
    this.list.push([name.toLowerCase(), value])
  }

  append(name: string, value: string): void {
    this.list.push([name.toLowerCase(), value])
  }

  delete(name: string): void {
    const n = name.toLowerCase()
    this.list = this.list.filter((kv) => kv[0] !== n)
  }

  keys(): string[] {
    if (this.handle >= 0) {
      return __gonextHeaderNames(this.handle)
    }
    return this.list.map((kv) => kv[0])
  }

  // entries are the headers as the Web API iterates them: by name, in
  // order, each once with its values joined, each Set-Cookie apart.
  // Object.fromEntries(headers) reads them.
  entries(): [string, string][] {
    const names: string[] = []
    for (const k of this.keys()) {
      const n = k.toLowerCase()
      if (!names.includes(n)) {
        names.push(n)
      }
    }
    names.sort()
    const out: [string, string][] = []
    for (const n of names) {
      if (n === "set-cookie") {
        for (const v of this.getSetCookie()) {
          out.push([n, v])
        }
        continue
      }
      out.push([n, this.get(n) ?? ""])
    }
    return out
  }

  values(): string[] {
    return this.entries().map((kv) => kv[1])
  }

  gonextFlat(): string[] {
    const out: string[] = []
    for (const kv of this.list) {
      out.push(kv[0])
      out.push(kv[1])
    }
    return out
  }
}

// gonextQueryEncode writes a name or value of a query as URLSearchParams
// does: as application/x-www-form-urlencoded, a space as +.
function gonextQueryEncode(s: string): string {
  return encodeURIComponent(s)
    .replaceAll("%20", "+")
    .replaceAll("!", "%21")
    .replaceAll("'", "%27")
    .replaceAll("(", "%28")
    .replaceAll(")", "%29")
    .replaceAll("~", "%7E")
}

function gonextQueryPair(name: string, value: string): string {
  return gonextQueryEncode(name) + "=" + gonextQueryEncode(value)
}

// gonextQueryName is the name of a part of a query, name=value.
function gonextQueryName(part: string): string {
  const eq = part.indexOf("=")
  return decodeURIComponent((eq >= 0 ? part.slice(0, eq) : part).replaceAll("+", " "))
}

// gonextQueryValue is the value of a part of a query, name=value.
function gonextQueryValue(part: string): string {
  const eq = part.indexOf("=")
  return eq >= 0 ? decodeURIComponent(part.slice(eq + 1).replaceAll("+", " ")) : ""
}

// gonextQueryWrite is the query of parts, each written anew, as
// URLSearchParams writes its list once it changes.
function gonextQueryWrite(parts: string[]): string {
  return parts.map((p) => gonextQueryPair(gonextQueryName(p), gonextQueryValue(p))).join("&")
}

function gonextQueryParts(query: string): string[] {
  return query.split("&").filter((p) => p !== "")
}

export class URLSearchParams {
  private query: string

  constructor(init?: string | Record<string, string>) {
    if (init === undefined) {
      this.query = ""
      return
    }
    if (typeof init === "string") {
      this.query = init.startsWith("?") ? init.slice(1) : init
      return
    }
    this.query = Object.keys(init)
      .map((k) => gonextQueryPair(k, init[k]))
      .join("&")
  }

  // set replaces the first value of name, and drops the others, or adds it
  // at the end.
  set(name: string, value: string): void {
    const out: string[] = []
    let done = false
    for (const part of gonextQueryParts(this.query)) {
      if (gonextQueryName(part) === name) {
        if (!done) {
          out.push(gonextQueryPair(name, value))
          done = true
        }
        continue
      }
      out.push(part)
    }
    if (!done) {
      out.push(gonextQueryPair(name, value))
    }
    this.query = gonextQueryWrite(out)
  }

  append(name: string, value: string): void {
    const parts = gonextQueryParts(this.query)
    parts.push(gonextQueryPair(name, value))
    this.query = gonextQueryWrite(parts)
  }

  delete(name: string): void {
    this.query = gonextQueryWrite(gonextQueryParts(this.query).filter((part) => gonextQueryName(part) !== name))
  }

  get(name: string): string | null {
    return __gonextQueryGet(this.query, name)
  }

  getAll(name: string): string[] {
    return __gonextQueryAll(this.query, name)
  }

  has(name: string): boolean {
    return __gonextQueryGet(this.query, name) !== null
  }

  keys(): string[] {
    return __gonextQueryKeys(this.query)
  }

  toString(): string {
    return this.query
  }

  // gonextReset gives it the parameters of query, as url.search = query
  // does.
  gonextReset(query: string): void {
    this.query = query.startsWith("?") ? query.slice(1) : query
  }
}

// URL is a URL whose path, query and fragment may be set, as a
// middleware sets url.pathname and url.searchParams of a clone of
// request.nextUrl: href and search follow them.
export class URL {
  origin: string
  protocol: string
  username: string
  password: string
  host: string
  hostname: string
  port: string
  searchParams: URLSearchParams
  private path: string
  private fragment: string
  private given: string
  private givenPath: string
  private givenSearch: string
  private givenFragment: string

  constructor(url: string, base?: string) {
    const b = base ?? ""
    if (__gonextURL(url, b, "valid") === "") {
      throw new TypeError("Invalid URL")
    }
    this.given = __gonextURL(url, b, "href")
    this.origin = __gonextURL(url, b, "origin")
    this.protocol = __gonextURL(url, b, "protocol")
    this.username = __gonextURL(url, b, "username")
    this.password = __gonextURL(url, b, "password")
    this.host = __gonextURL(url, b, "host")
    this.hostname = __gonextURL(url, b, "hostname")
    this.port = __gonextURL(url, b, "port")
    this.path = __gonextURL(url, b, "pathname")
    this.givenPath = this.path
    this.givenSearch = __gonextURL(url, b, "search")
    this.fragment = __gonextURL(url, b, "hash")
    this.givenFragment = this.fragment
    this.searchParams = new URLSearchParams(this.givenSearch)
  }

  get pathname(): string {
    return this.path
  }

  // set pathname reads the path as a URL's, ? and # in it escaped.
  set pathname(value: string) {
    const p = value.replaceAll("?", "%3F").replaceAll("#", "%23")
    this.path = __gonextURL(this.protocol + "//" + this.host + (p.startsWith("/") ? "" : "/") + p, "", "pathname")
  }

  get search(): string {
    const q = this.searchParams.toString()
    return q === "" ? "" : "?" + q
  }

  set search(value: string) {
    this.searchParams.gonextReset(value)
  }

  get hash(): string {
    return this.fragment
  }

  set hash(value: string) {
    this.fragment = value === "" || value === "#" ? "" : value.startsWith("#") ? value : "#" + value
  }

  get href(): string {
    const search = this.search
    if (this.path === this.givenPath && search === this.givenSearch && this.fragment === this.givenFragment) {
      return this.given
    }
    const auth = this.username === "" ? "" : this.username + (this.password === "" ? "" : ":" + this.password) + "@"
    return this.protocol + "//" + auth + this.host + this.path + search + this.fragment
  }

  toString(): string {
    return this.href
  }
}

// Blob is bytes of a type; Go holds them in a string.
export class Blob {
  size: number
  readonly type: string
  protected bytes: string
  // tag is the name String() writes it with: [object Blob].
  protected tag: string

  constructor(parts?: (string | Blob)[], options?: { type?: string }) {
    let bytes = ""
    for (const p of parts ?? []) {
      bytes += typeof p === "string" ? p : p.bytes
    }
    this.bytes = bytes
    this.size = gonextUTF8Length(bytes)
    this.type = (options?.type ?? "").toLowerCase()
    this.tag = "Blob"
  }

  toString(): string {
    return "[object " + this.tag + "]"
  }

  async text(): Promise<string> {
    return this.bytes
  }

  gonextBytes(): string {
    return this.bytes
  }
}

// File is a Blob with a name, as a form posts one.
export class File extends Blob {
  readonly name: string
  readonly lastModified: number

  constructor(parts: (string | Blob)[], name: string, options?: { type?: string; lastModified?: number }) {
    super(parts, { type: options?.type })
    this.name = name
    this.lastModified = options?.lastModified ?? Date.now()
    this.tag = "File"
  }

  // gonextPosted is a file a form posted: its bytes, of size bytes.
  static gonextPosted(name: string, type: string, bytes: string, size: number): File {
    const f = new File([], name, { type })
    f.bytes = bytes
    f.size = size
    return f
  }
}

export type FormDataEntryValue = string | File

// gonextUTF8Length is how many bytes UTF-8 writes s in.
function gonextUTF8Length(s: string): number {
  let n = 0
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i)
    if (c < 0x80) {
      n += 1
    } else if (c < 0x800) {
      n += 2
    } else if (c >= 0xd800 && c < 0xdc00 && i + 1 < s.length) {
      n += 4
      i++
    } else {
      n += 3
    }
  }
  return n
}

// FormData is the form a request posted (read through its handle) or
// fields of its own.
export class FormData {
  private handle: number
  private names: string[]
  private entryValues: FormDataEntryValue[]

  constructor() {
    this.handle = -1
    this.names = []
    this.entryValues = []
  }

  static gonextOf(handle: number): FormData {
    const f = new FormData()
    f.handle = handle
    return f
  }

  get(name: string): FormDataEntryValue | null {
    if (this.handle >= 0) {
      const v = __gonextForm(this.handle, name)
      if (v !== null) {
        return v
      }
      const files = __gonextFormFiles(this.handle, name)
      if (files.length >= 4) {
        return File.gonextPosted(files[0], files[1], files[2], Number(files[3]))
      }
      return null
    }
    const i = this.names.indexOf(name)
    return i >= 0 ? this.entryValues[i] : null
  }

  getAll(name: string): FormDataEntryValue[] {
    const out: FormDataEntryValue[] = []
    if (this.handle >= 0) {
      for (const v of __gonextFormAll(this.handle, name)) {
        out.push(v)
      }
      const files = __gonextFormFiles(this.handle, name)
      for (let i = 0; i + 3 < files.length; i += 4) {
        out.push(File.gonextPosted(files[i], files[i + 1], files[i + 2], Number(files[i + 3])))
      }
      return out
    }
    for (let i = 0; i < this.names.length; i++) {
      if (this.names[i] === name) {
        out.push(this.entryValues[i])
      }
    }
    return out
  }

  has(name: string): boolean {
    return this.get(name) !== null
  }

  keys(): string[] {
    if (this.handle >= 0) {
      return __gonextFormKeys(this.handle)
    }
    return this.names.slice()
  }

  // entries are the form's [name, value] pairs, each name's values in
  // order.
  entries(): [string, FormDataEntryValue][] {
    const out: [string, FormDataEntryValue][] = []
    if (this.handle >= 0) {
      // In the order the body gives them: each name's next value.
      const taken: Record<string, number> = {}
      for (const name of __gonextFormOrder(this.handle)) {
        const i = taken[name] ?? 0
        const all = this.getAll(name)
        if (i < all.length) {
          out.push([name, all[i]])
        }
        taken[name] = i + 1
      }
      return out
    }
    for (let i = 0; i < this.names.length; i++) {
      out.push([this.names[i], this.entryValues[i]])
    }
    return out
  }

  values(): FormDataEntryValue[] {
    return this.entries().map(([, v]) => v)
  }

  // set puts value where the first of name's values is, and drops the
  // others; with none, it appends it.
  set(name: string, value: string | Blob, filename?: string): void {
    const entry = FormData.gonextEntry(value, filename)
    const names: string[] = []
    const values: FormDataEntryValue[] = []
    let done = false
    for (let i = 0; i < this.names.length; i++) {
      if (this.names[i] !== name) {
        names.push(this.names[i])
        values.push(this.entryValues[i])
      } else if (!done) {
        names.push(name)
        values.push(entry)
        done = true
      }
    }
    if (!done) {
      names.push(name)
      values.push(entry)
    }
    this.names = names
    this.entryValues = values
  }

  append(name: string, value: string | Blob, filename?: string): void {
    this.names.push(name)
    this.entryValues.push(FormData.gonextEntry(value, filename))
  }

  // gonextEntry is the value a form holds: a string, or a File (of a
  // Blob, named filename or "blob").
  static gonextEntry(value: string | Blob, filename?: string): FormDataEntryValue {
    if (typeof value === "string") {
      return value
    }
    if (value instanceof File && filename === undefined) {
      return value
    }
    return new File([value], filename ?? "blob", { type: value.type })
  }
}

export class Request {
  method: string
  url: string
  headers: Headers
  // signal is the one init gives; a request gonext serves has its own.
  signal: AbortSignal
  protected handle: number
  private bodyText: string

  constructor(input: string | Request, init?: RequestInit) {
    if (input instanceof Request) {
      // new Request(request, { signal }): a copy of it, init's over it.
      this.url = input.url
      this.method = init?.method ?? input.method
      this.headers = init?.headers !== undefined ? new Headers(init.headers) : input.headers
      this.handle = init?.body !== undefined ? -1 : input.handle
      const body = init?.body
      this.bodyText = body === undefined ? input.bodyText : typeof body === "string" ? body : body.gonextBytes()
      this.signal = init?.signal ?? input.signal
      return
    }
    this.url = input
    this.method = init?.method ?? "GET"
    this.headers = new Headers(init?.headers)
    this.handle = -1
    const body = init?.body
    this.bodyText = typeof body === "string" ? body : (body?.gonextBytes() ?? "")
    this.signal = init?.signal ?? new AbortSignal()
  }

  static gonextOf(handle: number): Request {
    const r = new Request(__gonextReq(handle, "url"), { method: __gonextReq(handle, "method") })
    r.handle = handle
    r.headers = Headers.gonextOf(handle)
    return r
  }

  async text(): Promise<string> {
    return this.handle >= 0 ? __gonextReq(this.handle, "body") : this.bodyText
  }

  async json<T>(): Promise<T> {
    const body = this.handle >= 0 ? __gonextReq(this.handle, "body") : this.bodyText
    return JSON.parse(body) as T
  }

  async formData(): Promise<FormData> {
    return FormData.gonextOf(this.handle)
  }

  // clone is the same request: gonext reads the body once and keeps it,
  // so both can read it.
  clone(): Request {
    const r = new Request(this.url, { method: this.method, body: this.bodyText })
    r.handle = this.handle
    r.headers = this.headers
    r.signal = this.signal
    return r
  }
}

export type RequestCookie = {
  name: string
  value: string
}

export interface CookieOptions {
  maxAge?: number
  path?: string
  httpOnly?: boolean
  secure?: boolean
  sameSite?: string
}

// RequestCookies are the cookies of the request being served; set and
// delete go on the response, in a server action or a route handler.
export class RequestCookies {
  private handle: number

  constructor(handle: number) {
    this.handle = handle
  }

  get(name: string): RequestCookie | undefined {
    const v = __gonextCookie(this.handle, name)
    if (v === null) {
      return undefined
    }
    return { name: name, value: v }
  }

  has(name: string): boolean {
    return __gonextCookie(this.handle, name) !== null
  }

  getAll(): RequestCookie[] {
    const out: RequestCookie[] = []
    for (const name of __gonextCookieNames(this.handle)) {
      const v = __gonextCookie(this.handle, name)
      if (v !== null) {
        out.push({ name: name, value: v })
      }
    }
    return out
  }

  set(name: string, value: string, options?: CookieOptions): void {
    __gonextSetCookie(this.handle, name, value, options?.maxAge ?? 0, options?.path ?? "/", options?.httpOnly ?? false, options?.secure ?? false, options?.sameSite ?? "")
  }

  delete(name: string): void {
    __gonextSetCookie(this.handle, name, "", -1, "/", false, false, "")
  }
}

export class NextURL extends URL {
  constructor(url: string) {
    super(url)
  }

  clone(): NextURL {
    return new NextURL(this.href)
  }
}

export class NextRequest extends Request {
  nextUrl: NextURL
  cookies: RequestCookies

  constructor(input: string, init?: RequestInit) {
    super(input, init)
    this.nextUrl = new NextURL(input)
    this.cookies = new RequestCookies(-1)
  }

  static gonextOfNext(handle: number): NextRequest {
    const r = new NextRequest(__gonextReq(handle, "url"), { method: __gonextReq(handle, "method") })
    r.handle = handle
    r.headers = Headers.gonextOf(handle)
    r.cookies = new RequestCookies(handle)
    return r
  }
}

export class Response {
  status: number
  statusText: string
  headers: Headers
  private bodyText: string
  private bodyNull: boolean
  // stream is a body of chunks, which gonext sends as they come; or the
  // body read as one, its text gonextText.
  private stream: ReadableStream<Uint8Array> | null

  constructor(body?: string | ReadableStream<Uint8Array> | null, init?: ResponseInit) {
    this.bodyText = ""
    this.bodyNull = body === undefined || body === null
    this.stream = null
    if (typeof body === "string") {
      this.bodyText = body
    } else if (body !== undefined && body !== null) {
      if (body.gonextText !== null) {
        // new Response(upstream.body): the text it read.
        this.bodyText = body.gonextText
      } else {
        this.stream = body
      }
    }
    this.status = init?.status ?? 200
    this.statusText = init?.statusText ?? ""
    this.headers = new Headers(init?.headers)
    if (typeof body === "string" && !this.headers.has("content-type")) {
      this.headers.set("content-type", "text/plain;charset=UTF-8")
    }
  }

  get ok(): boolean {
    return this.status >= 200 && this.status < 300
  }

  async text(): Promise<string> {
    const stream = this.stream
    if (stream === null || stream.gonextText !== null) {
      return this.bodyText
    }
    // The chunks until the stream ends, waited for.
    this.stream = null
    let bytes = ""
    let done = false
    let failure: unknown = undefined
    let failed = false
    stream.gonextPipe(
      (chunk) => {
        bytes += chunk.gonextData
      },
      (reason, errored) => {
        done = true
        failure = reason
        failed = errored
      },
    )
    while (!done) {
      await gonextSleep(1)
    }
    if (failed) {
      throw failure instanceof Error ? failure : new TypeError(String(failure))
    }
    return __gonextUTF8Decode(bytes, false)[0]
  }

  async json<T>(): Promise<T> {
    return JSON.parse(await this.text()) as T
  }

  // body is the response's body, a stream; null of one made with none.
  // One made of text gives it whole, which new Response(body, init)
  // passes on.
  get body(): ReadableStream<Uint8Array> | null {
    if (this.stream !== null) {
      return this.stream
    }
    if (this.bodyNull) {
      return null
    }
    const s = new ReadableStream<Uint8Array>()
    s.gonextText = this.bodyText
    s.gonextPush(Uint8Array.gonextOf(this.bodyText))
    s.gonextClose()
    this.stream = s
    return s
  }

  clone(): Response {
    return new Response(this.bodyNull ? null : this.bodyText, { status: this.status, statusText: this.statusText, headers: this.headers })
  }

  static json<T>(data: T, init?: ResponseInit): Response {
    const r = new Response(JSON.stringify(data), init)
    r.headers.set("content-type", "application/json")
    return r
  }

  static redirect(url: string, status?: number): Response {
    const r = new Response(null, { status: status ?? 302 })
    r.headers.set("location", url)
    return r
  }

  gonextSend(handle: number): void {
    const stream = this.stream
    if (stream === null || stream.gonextText !== null) {
      __gonextSend(handle, this.status, this.headers.gonextFlat(), this.bodyText)
      return
    }
    // The chunks, sent as they come; the stream is given up if the client
    // goes away first.
    __gonextStream(handle, this.status, this.headers.gonextFlat(), () => stream.gonextCancel(undefined))
    stream.gonextPipe(
      (chunk) => __gonextStreamWrite(handle, chunk.gonextData),
      (reason, errored) => __gonextStreamEnd(handle),
    )
  }
}

export class NextResponse extends Response {
  constructor(body?: string | ReadableStream<Uint8Array> | null, init?: ResponseInit) {
    super(body, init)
  }

  static json<T>(data: T, init?: ResponseInit): NextResponse {
    const r = new NextResponse(JSON.stringify(data), init)
    r.headers.set("content-type", "application/json")
    return r
  }

  static redirect(url: string | URL, status?: number): NextResponse {
    const r = new NextResponse(null, { status: status ?? 307 })
    r.headers.set("location", typeof url === "string" ? url : url.href)
    return r
  }

  // In a middleware: go on to the route, with this response's headers,
  // and the request's headers init.request.headers when it gives them.
  static next(init?: MiddlewareResponseInit): NextResponse {
    const r = new NextResponse(null, { status: init?.status, statusText: init?.statusText, headers: init?.headers })
    r.headers.set("x-middleware-next", "1")
    r.gonextRequestHeaders(init)
    return r
  }

  // In a middleware: serve url, a path of the app, instead.
  static rewrite(url: string | URL, init?: MiddlewareResponseInit): NextResponse {
    const r = new NextResponse(null, { status: init?.status, statusText: init?.statusText, headers: init?.headers })
    r.headers.set("x-middleware-rewrite", typeof url === "string" ? url : url.href)
    r.gonextRequestHeaders(init)
    return r
  }

  // The request headers the route sees, as Next.js passes them on: the
  // names in x-middleware-override-headers, each value in
  // x-middleware-request-<name>.
  gonextRequestHeaders(init?: MiddlewareResponseInit): void {
    const given = init?.request?.headers
    if (given === undefined) {
      return
    }
    const h = given instanceof Headers ? given : new Headers(given)
    const names: string[] = []
    for (const k of h.keys()) {
      if (!names.includes(k)) {
        names.push(k)
        this.headers.set("x-middleware-request-" + k, h.get(k) ?? "")
      }
    }
    this.headers.set("x-middleware-override-headers", names.join(","))
  }
}

// next/navigation: notFound() and redirect() end the render with the
// errors Next.js throws, which the runtime answers.
export function notFound(): never {
  throw new Error("NEXT_HTTP_ERROR_FALLBACK;404")
}

export function redirect(url: string, type?: string): never {
  throw new Error("NEXT_REDIRECT;" + (type ?? "replace") + ";" + url + ";307")
}

export function permanentRedirect(url: string, type?: string): never {
  throw new Error("NEXT_REDIRECT;" + (type ?? "replace") + ";" + url + ";308")
}

// unstable_rethrow throws again what redirect() and notFound() threw, which
// a catch around them must let through to Next.js; other errors it leaves.
export function unstable_rethrow(error: unknown): void {
  if (error instanceof Error && (error.message.startsWith("NEXT_REDIRECT;") || error.message.startsWith("NEXT_HTTP_ERROR_FALLBACK;"))) {
    throw error
  }
}

// next/cache: every request renders anew, so there is nothing to
// revalidate.
export function revalidatePath(path: string, type?: string): void {}

export function revalidateTag(tag: string): void {}

// next/headers
export async function cookies(): Promise<RequestCookies> {
  return new RequestCookies(__gonextCtxHandle())
}

export async function headers(): Promise<Headers> {
  return Headers.gonextOf(__gonextCtxHandle())
}

// next/link: an <a>, which gonext's script, on a page that has it, follows
// without loading the page (data-gode-link: how).
export type LinkProps = {
  href: string
  children?: React.ReactNode
  className?: string
  id?: string
  title?: string
  target?: string
  rel?: string
  prefetch?: boolean
  replace?: boolean
  scroll?: boolean
}

export function Link({ href, children, className, id, title, target, rel, prefetch, replace, scroll }: LinkProps): React.ReactNode {
  return (
    <a href={href} className={className} id={id} title={title} target={target} rel={rel} data-gode-link={(replace ? "replace" : "") + (scroll === false ? " noscroll" : "") + (prefetch === false ? " noprefetch" : "")}>
      {children}
    </a>
  )
}

// next/image: an <img> as Next.js writes it, without optimization.
export type ImageProps = {
  src: string
  alt: string
  width?: number
  height?: number
  className?: string
  priority?: boolean
  // unoptimized: the src as it is, as gonext always writes it.
  unoptimized?: boolean
}

export function Image({ src, alt, width, height, className, priority }: ImageProps): React.ReactNode {
  return (
    <img alt={alt} loading={priority === true ? undefined : "lazy"} width={width} height={height} decoding="async" data-nimg="1" className={className} style={{ color: "transparent" }} src={src} />
  )
}
`
