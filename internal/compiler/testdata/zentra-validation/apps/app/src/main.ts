// The validation decorators of Zentra's @zentra-os/decorators on
// entities, queries and commands, as the products write them; tasks.ts
// imports them from the package's index.
import {
  ArrayField,
  BooleanField,
  DateField,
  EnumField,
  FactoryMethod,
  Id,
  NonNegativeInt,
  Nullable,
  ObjectField,
  Optional,
  OptionalText,
  Page,
  PageSize,
  PostProcess,
  RecordField,
  Refine,
  RequiredText,
  SortField,
  ValidatedCommand,
  ValidatedEntity,
  type ValidatedEntityConstructor,
  ValidatedQuery,
  ZentraCommand,
  ZentraEntity,
  ZentraQuery,
  ZodEmail,
  ZodSchema,
} from "@zentra-os/decorators/validation";
import { err, ok, type Result, z } from "@zentra-os/result";
import { tasks } from "./tasks";

function refineRange(
  data: { readonly from: Date | null; readonly to: Date | null },
  ctx: z.RefinementCtx,
): void {
  if (data.from !== null && data.to !== null && data.from.getTime() > data.to.getTime()) {
    ctx.addIssue({ code: z.ZodIssueCode.custom, message: "from is after to", path: ["from"] })
  }
}

@ZentraEntity()
export class AlertEntity extends ValidatedEntity {
  @RequiredText tenantId!: string
  @RequiredText title!: string
  @ZodSchema(z.boolean()) active!: boolean
  @ZodSchema(z.number().int().positive().default(1)) level!: number
  @ZodEmail contact!: string
}

@Refine<{ from: Date | null; to: Date | null }>(refineRange)
@ZentraQuery("alerts.counts")
export class CountAlertsQuery extends ValidatedQuery {
  @DateField({ nullishToNull: true }) from!: Date | null
  @DateField({ nullishToNull: true }) to!: Date | null
  @Page page = 1
  @PageSize pageSize = 20
  @SortField(["title", "level"]) sort?: "title" | "level"
}

interface ScheduleEntity {
  id: string
  at: Date
  nextAt?: Date
  tags: string[]
  owner: { name: string }
  weights: Record<string, number>
  retries: number
  note: string | null
  urgent: boolean
  mode: "a" | "b"
}

const noTags: string[] = []

@PostProcess()
@ZentraCommand("alerts.schedule")
export class ScheduleAlertCommand extends ValidatedCommand<ScheduleEntity> {
  @Id id!: string
  @DateField() at!: Date
  @Optional @DateField() nextAt?: Date
  @ArrayField(z.string()) tags!: string[]
  @ObjectField({ name: z.string() }) owner!: { name: string }
  @RecordField(z.number(), { defaultValue: {} }) weights!: Record<string, number>
  @NonNegativeInt retries!: number
  @Nullable @OptionalText note!: string | null
  @BooleanField urgent!: boolean
  @EnumField(["a", "b"]) mode!: "a" | "b"

  @FactoryMethod("schedule")
  static schedule(id: string): Result<ScheduleAlertCommand, Error> {
    return ScheduleAlertCommand.create({ id, at: "2026-01-02T03:04:05.000Z", tags: noTags, owner: { name: "x" }, retries: 0, note: "n", urgent: false, mode: "a" })
  }

  afterCreate(): Result<void, Error> {
    if (this.retries > 5) {
      return err(new Error("too many retries"))
    }
    return ok(undefined)
  }
}

function show<T>(r: Result<T, Error>, f: (v: T) => string): void {
  if (r.isOk()) {
    console.log("ok", f(r.value))
  } else {
    console.log("err", r.error.name, r.error.message)
  }
}

export function main(): void {
  tasks()
  receipts()
  more()
  show(AlertEntity.create({ tenantId: "t1", title: "Hi", active: true, contact: "a@b.co" }), (a) => JSON.stringify(a.toPrimitives()))
  show(AlertEntity.create({ tenantId: "", title: "Hi", active: "yes", level: -1, contact: "nope" }), (a) => JSON.stringify(a.toPrimitives()))
  show(CountAlertsQuery.create(undefined), (q) => `${q.queryName} ${JSON.stringify(q.toPrimitives())}`)
  show(CountAlertsQuery.create({ from: "2026-02-01", to: "  ", page: 2, sort: "level" }), (q) => JSON.stringify(q.toPrimitives()))
  show(CountAlertsQuery.create({ from: "2026-03-01", to: "2026-02-01" }), (q) => JSON.stringify(q.toPrimitives()))
  show(CountAlertsQuery.create({ from: "garbage", pageSize: 1000, sort: "x" }), (q) => JSON.stringify(q.toPrimitives()))
  const s = ScheduleAlertCommand.create({ id: "6f1c2b3a-1d2e-4f5a-8b9c-0d1e2f3a4b5c", at: "2026-01-02", nextAt: new Date(0), tags: ["x", "y"], owner: { name: "Ana" }, weights: null as Record<string, number> | null, retries: 2, note: null as string | null, urgent: true, mode: "b" })
  show(s, (c) => `${c.commandName} ${c.id} ${c.at.toISOString()} ${c.nextAt?.toISOString()} ${c.tags.join("+")} ${c.owner.name} ${JSON.stringify(c.weights)} ${c.retries} ${c.note ?? "none"} ${c.urgent} ${c.mode} ${JSON.stringify(c.toEntity())}`)
  show(ScheduleAlertCommand.create({ id: "7f1c2b3a-1d2e-4f5a-8b9c-0d1e2f3a4b5c", at: 5, tags: noTags, owner: { name: "B" }, weights: { w: 1 }, retries: 9, note: "m", urgent: false, mode: "a" }), (c) => c.id)
  show(ScheduleAlertCommand.create({ id: "", at: "no", tags: [1], owner: {}, weights: { w: "x" }, retries: -1, urgent: 1, mode: "c" }), (c) => c.id)
  show(ScheduleAlertCommand.schedule("8f1c2b3a-1d2e-4f5a-8b9c-0d1e2f3a4b5c"), (c) => `${c.id} ${c.at.getTime()} ${c.nextAt === undefined} ${JSON.stringify(c.weights)}`)
}

export function more(): void {
  const r = ScheduleAlertCommand.create({ id: "9f1c2b3a-1d2e-4f5a-8b9c-0d1e2f3a4b5c", at: new Date(86400000), tags: ["t"], owner: { name: "Z" }, weights: { a: 2 }, retries: 1, note: null as string | null, urgent: true, mode: "a" })
  if (r.isOk()) {
    console.log(r.value)
    console.log(JSON.stringify(r.value))
    console.log(r.value.toPrimitives())
  }
  const e = AlertEntity.create({ tenantId: "t", title: "x", active: false, contact: "a@b.co" })
  if (e.isOk()) {
    console.log(e.value, e.value.toPrimitives().level)
  }
}

interface ReceiptInput {
  id: string
  userId: string
}

// A plain entity: it extends ValidatedEntity, and writes its create.
class ReceiptEntity extends ValidatedEntity<ReceiptInput> {
  private readonly _id: string
  constructor(input: ReceiptInput) {
    super()
    this._id = `${input.id}/${input.userId}`
  }
  get id(): string {
    return this._id
  }
  static override create<C extends ValidatedEntityConstructor>(this: C, input?: unknown): Result<InstanceType<C>, Error> {
    const data = input as ReceiptInput
    return ok(new ReceiptEntity(data) as InstanceType<C>)
  }
}

export function receipts(): void {
  const r = ReceiptEntity.create({ id: "r1", userId: "u1" })
  console.log(r.isOk() ? r.value.id : "err")
}
