class Url {
  constructor(readonly user: string, readonly host: string) {}

  get href(): string {
    const auth = this.user === "" ? "" : this.user + "@"
    return "https://" + auth + this.host
  }
}

function make(u: Url): { auth: string; size: number } {
  return { auth: u.href, size: u.href.length }
}

export const { auth, size } = make(new Url("ana", "example.com"))

export function main(): void {
  console.log(auth, size)
}
