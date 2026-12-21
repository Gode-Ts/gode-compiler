export const subjectTypes = {
  employee: "employee",
  resident: "resident",
} as const

export type SubjectType = (typeof subjectTypes)[keyof typeof subjectTypes]

export const eventTypes = {
  created: "task.created",
  closed: "task.closed",
} as const

type EventType = (typeof eventTypes)[keyof typeof eventTypes]
type EventKey = keyof typeof eventTypes

function label(t: SubjectType): string {
  return t === subjectTypes.employee ? "Empleado" : "Residente"
}

function topic(e: EventType, k: EventKey): string {
  return `${k}=${e}`
}

export async function main(): Promise<void> {
  console.log(label("employee"), label(subjectTypes.resident))
  console.log(topic(eventTypes.closed, "closed"))
  const all: SubjectType[] = [subjectTypes.employee, subjectTypes.resident]
  console.log(all.join(","))
}
