// { ...settings, qrImage: { ...qrImage, url } }: a property whose value is
// an object of more properties than the base's makes a new type, which
// keeps them.
interface QrImage {
  bucket: string
  objectKey: string
}

interface PaymentSettings {
  alias: string
  qrImage: QrImage | null
}

function view(settings: PaymentSettings, origin: string): string {
  return JSON.stringify({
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
  })
}

export function main(): void {
  console.log(view({ alias: "taxi.pago", qrImage: { bucket: "b", objectKey: "k/qr.png" } }, "https://x.test"))
  console.log(view({ alias: "sin.qr", qrImage: null }, "https://x.test"))
}
