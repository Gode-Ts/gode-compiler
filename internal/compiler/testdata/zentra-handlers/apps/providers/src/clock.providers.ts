// Providers of another file, spread into the module's list.
export interface ClockPort {
  now(): string
}

export const clockToken = "notes.clock"

export const clockProviders = [
  { provide: clockToken, useFactory: (): ClockPort => ({ now: () => "2026-12-20" }) },
] as const
