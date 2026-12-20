// @zentra-os/decorators/validation as gode compiles it. Its decorators
// change classes as the program runs, which Go does not: gode reads them
// where the program writes them (see zentravalidation.go), and this module
// gives what the classes it writes use. The schemas are the package's.
import {
  err,
  formatZodErrorIssues,
  type Result,
  ZentraResult,
  ZentraZodValidationError,
  z,
} from "@zentra-os/result";
import { ZentraPackageError } from "@zentra-os/runtime-errors";
import { zp } from "@zentra-os/zod-primitives";

export interface FactoryMethodEntry {
  name: string;
  methodKey: string;
  parameterCount: number;
}

interface DateFieldOptions {
  defaultFactory?: () => Date;
  invalidMessage?: string;
  nullishToNull?: boolean;
  requiredMessage?: string;
}

interface RecordFieldOptions {
  defaultValue?: Record<string, unknown>;
}

export abstract class ValidatedCommand {}

export abstract class ValidatedQuery {}

// TPrimitives is what toPrimitives() gives in Zentra; a class of no
// @ZentraEntity extends it as its base, and writes its own create.
export abstract class ValidatedEntity<TPrimitives = never> {}

export type ValidatedEntityConstructor<TInstance extends object = object> = abstract new (...args: never[]) => TInstance

// The decorators, which gode reads where they are written: never called.
export function ZentraCommand(_commandName: string): void {}
export function ZentraQuery(_queryName: string): void {}
export function ZentraEntity(): void {}
export function RequiredText(_target: unknown, _propertyKey: string): void {}
export function Id(_target: unknown, _propertyKey: string): void {}
export function ZodEmail(_target: unknown, _propertyKey: string): void {}
export function BooleanField(_target: unknown, _propertyKey: string): void {}
export function DateField(_target?: unknown, _propertyKey?: string): void {}
export function Page(_target: unknown, _propertyKey: string): void {}
export function PageSize(_target: unknown, _propertyKey: string): void {}
export function PositiveInt(_target: unknown, _propertyKey: string): void {}
export function NonNegativeInt(_target: unknown, _propertyKey: string): void {}
export function OptionalText(_target: unknown, _propertyKey: string): void {}
export function NullableText(_target: unknown, _propertyKey: string): void {}
export function SortField(_allowed: unknown): void {}
export function EnumField(_allowed: unknown): void {}
export function ArrayField(_schema: unknown): void {}
export function ObjectField(_shape: unknown): void {}
export function RecordField(_valueSchema: unknown, _options?: unknown): void {}
export function Optional(_target: unknown, _propertyKey: string): void {}
export function Nullable(_target: unknown, _propertyKey: string): void {}
export function ZodSchema(_schema: unknown): void {}
export function Refine(_refinement: unknown): void {}
export function PostProcess(): void {}
export function FactoryMethod(_factoryName: string): void {}

export const zentraValidationZp = zp;

export type ZentraValidationResult<T> = Result<T, Error>;

// create(input) of a class: the input parsed by its schema, as the
// instance make gives of what it reads.
export function zentraValidatedCreate<TData, TInstance>(
  schema: z.ZodType<TData>,
  input: unknown,
  make: (data: TData) => TInstance,
): Result<TInstance, Error> {
  return ZentraResult.parseWithZod(
    schema,
    input,
    (error) => new ZentraZodValidationError(formatZodErrorIssues(error)),
  ).map(make);
}

// create(input) of a @PostProcess class, whose afterCreate() runs on the
// instance once it is made.
export function zentraValidatedCreatePost<TData, TInstance>(
  schema: z.ZodType<TData>,
  input: unknown,
  make: (data: TData) => TInstance,
  after: (instance: TInstance) => Result<void, Error>,
): Result<TInstance, Error> {
  return zentraValidatedCreate(schema, input, make).andThen((instance) =>
    after(instance).map(() => instance),
  );
}

// The afterCreate() of a @PostProcess class that has none.
export function zentraNoAfterCreate<TInstance>(
  _instance: TInstance,
): Result<void, Error> {
  return err(new ZentraPackageError("@PostProcess requires afterCreate()"));
}

function isValidDate(value: Date): boolean {
  return !Number.isNaN(value.getTime());
}

function applyDateDefault(
  schema: z.ZodTypeAny,
  options: DateFieldOptions,
): z.ZodTypeAny {
  if (!options.defaultFactory) return schema;

  const defaultFactory = options.defaultFactory;
  return schema.default(() => defaultFactory());
}

// The value of z.union([z.string(), z.date()]) (with z.null() and
// z.undefined() when nullish), and its issue when it is none of them.
function unionDate(
  value: unknown,
  ctx: z.RefinementCtx,
  nullish: boolean,
): Date | null {
  if (value instanceof Date) return value;
  if (typeof value === "string") {
    if (!nullish) return new Date(value);
    const normalized = value.trim();
    return normalized.length > 0 ? new Date(normalized) : null;
  }
  if (nullish && (value === null || value === undefined)) return null;
  ctx.addIssue({ code: "invalid_union", message: "Invalid input", fatal: true });
  return null;
}

// The schema of @DateField and @DateField(options), of the property's
// type T.
export function zentraDateField<T>(
  options: DateFieldOptions = {},
): z.ZodType<T> {
  if (!options.nullishToNull && !options.invalidMessage) {
    return applyDateDefault(z.coerce.date(), options);
  }

  const invalidMessage = options.invalidMessage ?? "Invalid date";

  if (!options.nullishToNull) {
    return applyDateDefault(
      z
        .unknown()
        .transform((value, ctx) => unionDate(value, ctx, false) ?? new Date(0))
        .refine(isValidDate, invalidMessage),
      options,
    );
  }

  let schema: z.ZodTypeAny = z
    .unknown()
    .transform((value, ctx) => unionDate(value, ctx, true))
    .refine((value) => value === null || isValidDate(value), invalidMessage);

  if (options.requiredMessage) {
    schema = schema.refine(
      (value) => value instanceof Date,
      options.requiredMessage,
    );
  }

  return applyDateDefault(schema, options);
}

// The schema of @RecordField(valueSchema, options).
export function zentraRecordField<T>(
  valueSchema: z.ZodTypeAny,
  options: RecordFieldOptions = {},
): z.ZodType<T> {
  const record = z.record(z.string(), valueSchema);
  const defaultValue = options.defaultValue;
  let schema: z.ZodTypeAny = record;
  if (defaultValue !== undefined) {
    schema = record.nullish().transform((value) => value ?? defaultValue);
  }
  return schema;
}
