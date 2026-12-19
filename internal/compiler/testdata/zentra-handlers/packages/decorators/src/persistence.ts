// A module's persistence, which @ZentraModule registers.
export interface ZentraModulePersistenceRegistration {
  readonly schema: string
}

const registered: string[] = []

export function registerZentraModulePersistence(moduleId: string, persistence: ZentraModulePersistenceRegistration): void {
  registered.push(`${moduleId}:${persistence.schema}`)
}
