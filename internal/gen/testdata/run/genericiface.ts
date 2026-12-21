interface Schema<T> {
  parse(value: unknown): T
}

interface User {
  id: string
  role: string
}

interface Token {
  sub?: string
  role?: string
}

interface Input<TCredentials, TUser extends { id: string }> {
  schema: Schema<TCredentials>
  authorize: (credentials: TCredentials) => Promise<TUser>
  extend?: (input: { token: Token; user?: TUser }) => Token
  name: string
}

function create<TCredentials, TUser extends { id: string }>(input: Input<TCredentials, TUser>): (raw: unknown) => Promise<Token> {
  return async (raw) => {
    const credentials = input.schema.parse(raw)
    const user = await input.authorize(credentials)
    const token: Token = { sub: user.id }
    return input.extend ? input.extend({ token, user }) : token
  }
}

const credentialsSchema: Schema<{ email: string; password: string }> = {
  parse: (value) => value as { email: string; password: string },
}

async function authenticate(credentials: { email: string; password: string }): Promise<User> {
  return { id: "u-" + credentials.email, role: credentials.password.length > 3 ? "owner" : "driver" }
}

const signIn = create({
  name: "demo",
  schema: credentialsSchema,
  authorize: (credentials) => authenticate(credentials),
  extend: ({ token, user }) => {
    if (user) {
      token.role = user.role
    }
    return token
  },
})

export async function main(): Promise<void> {
  console.log(JSON.stringify(await signIn({ email: "ana", password: "secreto" })))
}
