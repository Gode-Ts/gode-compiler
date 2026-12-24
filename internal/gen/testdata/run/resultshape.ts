import { okAsync, type ResultAsync } from "neverthrow";

interface RelaySummary {
  readonly claimed: number;
  readonly failed: number;
  readonly published: number;
}

interface RuntimeResult {
  readonly claimed: number;
  readonly failed: number;
  readonly published: number;
}

interface JobDependencies {
  run(input: { readonly limit: number }): ResultAsync<RuntimeResult, Error>;
}

function runRelay(input: { readonly limit: number }): ResultAsync<RelaySummary, Error> {
  return okAsync({ claimed: input.limit, failed: 0, published: input.limit - 1 });
}

class RuntimeService implements JobDependencies {
  run(input: { readonly limit: number }) {
    return runRelay(input);
  }
}

export async function main(): Promise<void> {
  const deps: JobDependencies = new RuntimeService();
  const r = await deps.run({ limit: 5 });
  if (r.isOk()) {
    console.log(JSON.stringify(r.value));
  }
}
