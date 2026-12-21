// Providers of classes only, in a file that does not import Zentra: its
// package depends on @zentra-os/decorators.
export class Greeter {
  hi(name: string): string {
    return "hola " + name
  }
}

export const greeterProviders = [Greeter] as const
