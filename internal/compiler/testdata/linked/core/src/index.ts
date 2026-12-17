// A package of another checkout, which the workspace links (link:): its
// sources are at hand, so it is compiled with the program.
export type ProductId = string & {
  readonly __productIdBrand: unique symbol;
};

export type JsonPrimitive = string | number | boolean | null;

export type JsonValue = JsonPrimitive | JsonObject | readonly JsonValue[];

export interface JsonObject {
  readonly [key: string]: JsonValue;
}

export interface CommandError {
  readonly code: string;
  readonly message: string;
}

export type CommandResult<TData extends JsonValue> =
  | { readonly ok: true; readonly data: TData; readonly warnings: readonly string[] }
  | { readonly ok: false; readonly error: CommandError; readonly warnings: readonly string[] };

export function toProductId(value: string): ProductId {
  const id = value.trim();
  if (id.length === 0) {
    throw new Error("productId must be a non-empty string");
  }
  return id as ProductId;
}

export function success<TData extends JsonValue>(data: TData, warnings: readonly string[] = []): CommandResult<TData> {
  return { ok: true, data, warnings };
}

export function failure(error: CommandError, warnings: readonly string[] = []): CommandResult<JsonObject> {
  return { ok: false, error, warnings };
}
