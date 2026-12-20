export type Role = "ADMIN" | "USER"
export const Role: { readonly ADMIN: "ADMIN"; readonly USER: "USER" } = { ADMIN: "ADMIN", USER: "USER" }
export class PrismaClient {
  hello(): string { return "hi" }
}
