export function notFound(id: string): string {
  return "not_found:" + id
}

export default function errorCode(name: string): string {
  return "E_" + name.toUpperCase()
}
