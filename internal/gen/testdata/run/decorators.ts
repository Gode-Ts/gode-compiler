// Class decorators as a module registry writes them: metadata keyed by
// symbols, read back through class types, and handlers made by new.
const handlerKey = Symbol.for("demo/handler")
const auditKey = Symbol.for("demo/audit")
const moduleKey = Symbol("demo/module")

const trace: string[] = []

interface Clock {
  now(): number
}

class FixedClock implements Clock {
  now(): number {
    return 42
  }
}

abstract class HandlerBase {
  abstract handle(input: string): string

  describe(): string {
    return "handler"
  }
}

interface HandlerMeta {
  readonly id: string
  readonly trigger: string
}

interface AuditMeta {
  readonly eventType: string
}

type ProviderClass<T = unknown> = new (...args: any[]) => T

type HandlerClass = ProviderClass<HandlerBase> & {
  readonly [handlerKey]?: HandlerMeta
}

type AuditedClass = HandlerClass & {
  readonly [auditKey]?: AuditMeta
}

interface ModuleMeta {
  readonly id: string
  readonly handlers?: readonly HandlerClass[]
}

type ModuleClass = {
  readonly name: string
  readonly prototype: object
  readonly [moduleKey]?: ModuleMeta
}

function defineMetadata<T extends object, V>(target: T, key: symbol, value: V): void {
  Object.defineProperty(target, key, { configurable: false, enumerable: false, value, writable: false })
}

function Handler(options: { id: string; trigger?: string }): (target: HandlerClass) => void {
  trace.push("factory Handler " + options.id)
  return (target) => {
    trace.push("apply Handler " + target.name)
    defineMetadata(target, handlerKey, { id: options.id, trigger: options.trigger ?? "manual" } satisfies HandlerMeta)
  }
}

function Audited(eventType: string): (target: AuditedClass) => void {
  trace.push("factory Audited " + eventType)
  return (target) => {
    trace.push("apply Audited " + target.name)
    defineMetadata(target, auditKey, { eventType } satisfies AuditMeta)
  }
}

function Module(meta: ModuleMeta): (target: ModuleClass) => void {
  return (target) => defineMetadata(target, moduleKey, meta)
}

function Sealed(target: ModuleClass): void {
  trace.push("sealed " + target.name)
}

@Handler({ id: "tasks.create" })
@Audited("tasks.created")
export class CreateTaskHandler extends HandlerBase {
  constructor(private readonly clock: Clock) {
    super()
  }

  handle(input: string): string {
    return "created " + input + " at " + this.clock.now()
  }
}

@Handler({ id: "tasks.list", trigger: "schedule" })
class ListTasksHandler extends HandlerBase {
  handle(input: string): string {
    return "listed " + input
  }
}

@Handler({ id: "tasks.broken" })
class BrokenHandler extends HandlerBase {
  constructor() {
    super()
    throw new Error("cannot make it")
  }

  handle(input: string): string {
    return input
  }
}

@Sealed
@Module({ id: "tasks", handlers: [CreateTaskHandler, ListTasksHandler, BrokenHandler] })
class TasksModule {}

class Unmarked extends HandlerBase {
  handle(input: string): string {
    return "plain " + input
  }
}

function handlerMeta(target: HandlerClass): HandlerMeta | undefined {
  return target[handlerKey]
}

function auditOf(target: AuditedClass): AuditMeta | undefined {
  return target[auditKey]
}

function run(module: ModuleClass): void {
  const meta = module[moduleKey]
  if (!meta) {
    console.log(module.name, "is not a module")
    return
  }
  console.log("module", meta.id, "of", module.name)
  for (const h of meta.handlers ?? []) {
    const m = handlerMeta(h)
    const audit = auditOf(h)
    try {
      const handler = new h(new FixedClock())
      console.log(m?.id, m?.trigger, audit ? audit.eventType : "-", handler.handle("milk"), handler.describe())
    } catch (e) {
      console.log(m?.id, "failed:", e instanceof Error ? e.message : String(e))
    }
  }
}

export function main(): void {
  console.log(trace.join(" | "))
  run(TasksModule)
  run(Unmarked)
  const all: HandlerClass[] = [CreateTaskHandler, Unmarked]
  console.log(typeof all[0], all[0] === all[0], all[0] === all[1], handlerMeta(all[1]) === undefined)
  console.log(all[0], TasksModule)
  try {
    defineMetadata(CreateTaskHandler, handlerKey, { id: "again", trigger: "manual" } satisfies HandlerMeta)
  } catch (e) {
    console.log(e instanceof TypeError, e instanceof Error ? e.message : "")
  }
  console.log(JSON.stringify({ handler: all[0], id: "x" }))
}
