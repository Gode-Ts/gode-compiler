class PubSub {
  static readonly prefix: string = "topic/"

  static publish(topic: string, payload: unknown): Promise<string> {
    return Promise.resolve(PubSub.prefix + topic + ":" + JSON.stringify(payload))
  }

  static size(xs: string[]): number {
    return xs.length
  }
}

type Publish = typeof PubSub.publish
type Prefix = typeof PubSub.prefix

interface Config {
  readonly publish?: Publish
}

async function send(config: Config, topic: string): Promise<string> {
  const publish = config.publish ?? PubSub.publish
  return publish(topic, { ok: true })
}

export async function main(): Promise<void> {
  const p: Prefix = PubSub.prefix
  const size: typeof PubSub.size = PubSub.size
  console.log(await send({}, "audit"), p, size(["a", "b"]))
  console.log(await send({ publish: async (t, x) => "fake " + t + " " + String(x) }, "x"))
}
