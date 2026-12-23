// pino's redact option: paths censored, or left out with remove, nested,
// of every element ([*]) and of a key written in brackets.
import pino from "pino"

export function main(): void {
  const plain = pino({ base: null, timestamp: false, redact: ["password", "payload.token", "users[*].email", 'headers["x-api-key"]'] })
  plain.info(
    {
      password: "secret",
      user: "ana",
      payload: { token: "t0k", keep: 1 },
      users: [{ name: "a", email: "a@x.test" }, { name: "b", email: "b@x.test" }],
      headers: { "x-api-key": "k", accept: "json" },
    },
    "login",
  )
  const removing = pino({ base: null, timestamp: false, redact: { paths: ["authorization", "payload.password", "missing.deep"], remove: true } })
  removing.warn({ authorization: "Bearer x", payload: { password: "p", email: "e" }, status: 401 }, "denied")
  const censoring = pino({ base: null, timestamp: false, name: "auth", redact: { paths: ["token"], censor: "***" } })
  censoring.child({ surface: "mobile" }).error({ token: "abc", ok: false }, "failed")
}
