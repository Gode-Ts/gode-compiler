package check

import "github.com/Gode-Ts/gode-compiler/internal/syntax"

// The npm package @google-cloud/pubsub is TypeScript of its own,
// PubSubSource, added to the program when a file imports it: a PubSub
// client whose topics publish messages through Pub/Sub's REST API, with
// the Application Default Credentials Google's libraries read, or to the
// emulator PUBSUB_EMULATOR_HOST names. The runtime publishes through two
// functions. The compiler renames what a file imports from it to the
// names PubSubSource declares.

// PubSubFile is the file PubSubSource is added as.
const PubSubFile = "gode_gcp_pubsub.ts"

// PubSubExports maps the module gode supports to its exports and the
// names PubSubSource gives them.
var PubSubExports = map[string]map[string]string{
	"@google-cloud/pubsub": {
		"PubSub":         "GodePubSub",
		"Topic":          "GodePubSubTopic",
		"ClientConfig":   "GodePubSubClientConfig",
		"MessageOptions": "GodePubSubMessageOptions",
		"Attributes":     "GodePubSubAttributes",
	},
}

// PubSubSource is the package's TypeScript.
const PubSubSource = `// @google-cloud/pubsub, as gode compiles it: a client that publishes to
// Pub/Sub's topics.

export type GodePubSubAttributes = Record<string, string>

export interface GodePubSubClientConfig {
  projectId?: string
  apiEndpoint?: string
}

export interface GodePubSubMessageOptions {
  data?: Buffer
  json?: unknown
  attributes?: GodePubSubAttributes
  orderingKey?: string
}

export class GodePubSubTopic {
  private readonly projectId: string
  private readonly apiEndpoint: string
  private readonly topicName: string

  constructor(projectId: string, apiEndpoint: string, name: string) {
    this.projectId = projectId
    this.apiEndpoint = apiEndpoint
    this.topicName = name
  }

  // publishMessage publishes data, or json as its JSON when it is an
  // object, with the attributes, and gives the message's id.
  async publishMessage(message: GodePubSubMessageOptions): Promise<string> {
    let data = ""
    const json = message.json
    if (json !== undefined && json !== null && typeof json === "object") {
      data = Buffer.from(JSON.stringify(json)).toString("base64")
    } else if (message.data !== undefined && message.data.length > 0) {
      data = message.data.toString("base64")
    }
    const attributes: GodePubSubAttributes = message.attributes ?? {}
    if (data === "" && Object.keys(attributes).length === 0) {
      throw new TypeError("If data is undefined, at least one attribute must be present.")
    }
    return __godePubSubPublish(this.projectId, this.apiEndpoint, this.topicName, data, JSON.stringify(attributes), message.orderingKey ?? "")
  }
}

export class GodePubSub {
  private readonly projectId: string
  private readonly apiEndpoint: string

  constructor(options?: GodePubSubClientConfig) {
    this.projectId = options?.projectId ?? ""
    this.apiEndpoint = options?.apiEndpoint ?? ""
  }

  topic(name: string): GodePubSubTopic {
    return new GodePubSubTopic(this.projectId, this.apiEndpoint, name)
  }
}
`

// pubsubIntrinsics are the runtime functions PubSubSource calls: they
// reach Pub/Sub, so they are async and may throw.
var pubsubIntrinsics = map[string]struct {
	params []*Type
	result *Type
}{
	"__godePubSubPublish": {[]*Type{String, String, String, String, String, String}, String},
}

// pubsubThrows stands for the runtime's calls, which throw what Pub/Sub
// answers.
var pubsubThrows = &FuncInfo{Name: "pubsub", GoName: "godePubSubPublish", Type: &Func{Result: String, Throws: true}}

// IsPubSubIntrinsic reports whether name is one of pubsubIntrinsics.
func IsPubSubIntrinsic(name string) bool {
	_, ok := pubsubIntrinsics[name]
	return ok
}

func (c *Checker) pubsubCall(e *syntax.CallExpr, name string) *Type {
	sig := pubsubIntrinsics[name]
	if len(e.Args) != len(sig.params) {
		c.errorf(e.Pos, "GODE_TYPE_002", "%s takes %d arguments", name, len(sig.params))
		c.args(e.Args)
		return Invalid
	}
	for i, a := range e.Args {
		c.want(a, c.expr(a, sig.params[i]), sig.params[i])
	}
	if c.fn == nil || !c.fn.async {
		c.errorf(e.Pos, "GODE_SUBSET_001", "%s is only valid inside async functions", name)
	}
	c.noteCall(e.Pos, pubsubThrows)
	return sig.result
}
