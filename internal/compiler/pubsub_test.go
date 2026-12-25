package compiler_test

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestPubSubPublish: @google-cloud/pubsub's PubSub, compiled natively,
// publishes through Pub/Sub's REST API to the emulator
// PUBSUB_EMULATOR_HOST names: data or JSON in base64, attributes and the
// ordering key; an error answer is the library's error ("5 NOT_FOUND:").
func TestPubSubPublish(t *testing.T) {
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []struct {
				Data        string            `json:"data"`
				Attributes  map[string]string `json:"attributes"`
				OrderingKey string            `json:"orderingKey"`
			} `json:"messages"`
		}
		json.Unmarshal(b, &req)
		mu.Lock()
		for _, m := range req.Messages {
			data, _ := base64.StdEncoding.DecodeString(m.Data)
			got = append(got, r.URL.Path+" "+string(data)+" "+m.Attributes["kind"]+" "+m.OrderingKey+" auth="+r.Header.Get("Authorization"))
		}
		mu.Unlock()
		if strings.Contains(r.URL.Path, "/topics/missing") {
			w.WriteHeader(404)
			w.Write([]byte(`{"error":{"code":404,"message":"Resource not found (resource=missing).","status":"NOT_FOUND"}}`))
			return
		}
		w.Write([]byte(`{"messageIds":["m-1"]}`))
	}))
	defer srv.Close()
	t.Setenv("PUBSUB_EMULATOR_HOST", strings.TrimPrefix(srv.URL, "http://"))
	result := compileFiles(t, map[string]string{
		"main.ts": `import { PubSub } from "@google-cloud/pubsub"

const pubsub = new PubSub({ projectId: "demo" })

export async function main(): Promise<void> {
  const id = await pubsub.topic("rides").publishMessage({ json: { ride: 7 }, attributes: { kind: "created" }, orderingKey: "r7" })
  console.log("published", id)
  await pubsub.topic("projects/other/topics/raw").publishMessage({ data: Buffer.from("hola"), attributes: { kind: "raw" } })
  try {
    await pubsub.topic("missing").publishMessage({ json: {} })
  } catch (error) {
    console.log("failed", error instanceof Error ? error.message : String(error))
  }
}
`,
	})
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	if strings.Contains(result.Go, "goja") {
		t.Error("the program runs Pub/Sub's client in goja")
	}
	out := string(buildAndRun(t, t.TempDir(), result))
	if want := "published m-1\nfailed 5 NOT_FOUND: Resource not found (resource=missing).\n"; out != want {
		t.Errorf("output:\n%s\nwant:\n%s", out, want)
	}
	want := []string{
		`/v1/projects/demo/topics/rides:publish {"ride":7} created r7 auth=`,
		`/v1/projects/other/topics/raw:publish hola raw  auth=`,
		`/v1/projects/demo/topics/missing:publish {}   auth=`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("requests:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestPubSubPublishWait: a publish lets go of the program's lock while it
// waits on Pub/Sub, as Node runs other code at its await: two started
// with void, each answered in 0.4 s, end together, not one after the
// other.
func TestPubSubPublishWait(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		time.Sleep(400 * time.Millisecond)
		w.Write([]byte(`{"messageIds":["m-1"]}`))
	}))
	defer srv.Close()
	t.Setenv("PUBSUB_EMULATOR_HOST", strings.TrimPrefix(srv.URL, "http://"))
	result := compileFiles(t, map[string]string{
		"main.ts": `import { PubSub } from "@google-cloud/pubsub"

const pubsub = new PubSub({ projectId: "demo" })
let sent = 0

async function send(n: number): Promise<void> {
  await pubsub.topic("rides").publishMessage({ json: { n } })
  sent++
  console.log("sent", n, sent)
}

export async function main(): Promise<void> {
  void send(1)
  void send(2)
}
`,
	})
	if result.Diagnostics.HasErrors() {
		t.Fatalf("diagnostics:\n%s", result.Diagnostics.String())
	}
	prog := buildProgram(t, t.TempDir(), result)
	start := time.Now()
	b, err := exec.Command(prog).CombinedOutput()
	took := time.Since(start)
	if err != nil {
		t.Fatalf("go program: %v\n%s", err, b)
	}
	if out := string(b); out != "sent 1 1\nsent 2 2\n" && out != "sent 2 1\nsent 1 2\n" {
		t.Errorf("output:\n%s", out)
	}
	if took > 700*time.Millisecond {
		t.Errorf("two publishes took %v: they waited one after the other", took)
	}
}
