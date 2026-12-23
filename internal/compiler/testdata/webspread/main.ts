// Response.json({ settings: { ...settings, qrImage: { ...qrImage, url } } }):
// the spread's qrImage, which the key after it replaces, need not fit.
interface QrImage {
  bucket: string
  objectKey: string
}

type Method = "cash" | "qr"

interface PaymentSettings {
  methods: readonly Method[]
  alias: string
  qrImage: QrImage | null
}

async function view(settings: PaymentSettings, origin: string): Promise<string> {
  const response = Response.json({
    ok: true,
    settings: {
      ...settings,
      qrImage: settings.qrImage
        ? {
            ...settings.qrImage,
            url: `${origin}/qr?v=${settings.qrImage.objectKey.length}`,
          }
        : null,
    },
  }, { status: 200 })
  return response.text()
}

export async function main(): Promise<void> {
  console.log(await view({ methods: ["qr"], alias: "taxi.pago", qrImage: { bucket: "b", objectKey: "k/qr.png" } }, "https://x.test"))
  console.log(await view({ methods: [], alias: "sin.qr", qrImage: null }, "https://x.test"))
}
