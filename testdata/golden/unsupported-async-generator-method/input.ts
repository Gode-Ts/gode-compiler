export class User {
  async *ids(): AsyncGenerator<number> {
    yield 1
  }
}
