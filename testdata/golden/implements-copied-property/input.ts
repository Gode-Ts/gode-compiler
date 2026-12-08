interface Pos { x: number; step(): void }
class Walker implements Pos {
  x = 0
  step(): void { this.x++ }
}
export function main(): void {
  const p: Pos = new Walker()
  p.step()
  console.log(p.x)
}
