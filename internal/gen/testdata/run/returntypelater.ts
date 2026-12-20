// ReturnType<typeof f> of a function declared further on, whose result is
// inferred from its body, as the type of parameters.

type Access = ReturnType<typeof toAccess>

function sameAccess(current: Access, wanted: Access): boolean {
  return current.id === wanted.id && (current.suspendedAt?.getTime() ?? 0) === (wanted.suspendedAt?.getTime() ?? 0)
}

export function main(): void {
  const a: Member = { id: "a", suspendedAt: "2024-01-01T00:00:00Z" }
  const b: Member = { id: "a" }
  console.log(sameAccess(toAccess(a), toAccess(a)), sameAccess(toAccess(a), toAccess(b)))
}

interface Member {
  id: string
  suspendedAt?: string
}

function toAccess(member: Member) {
  return {
    id: member.id,
    suspendedAt: member.suspendedAt ? new Date(member.suspendedAt) : null,
  }
}
