// The visitor pattern: abstract accept<R>, R inferred from implements Visitor<number>.
interface Visitor<R> {
  num(n: Num): R
  add(a: Add): R
  mul(m: Mul): R
}
abstract class Expr {
  abstract accept<R>(v: Visitor<R>): R
}
class Num extends Expr {
  constructor(public value: number) { super() }
  accept<R>(v: Visitor<R>): R { return v.num(this) }
}
class Add extends Expr {
  constructor(public left: Expr, public right: Expr) { super() }
  accept<R>(v: Visitor<R>): R { return v.add(this) }
}
class Mul extends Expr {
  constructor(public left: Expr, public right: Expr) { super() }
  accept<R>(v: Visitor<R>): R { return v.mul(this) }
}
class Evaluator implements Visitor<number> {
  num(n: Num): number { return n.value }
  add(a: Add): number { return a.left.accept(this) + a.right.accept(this) }
  mul(m: Mul): number { return m.left.accept(this) * m.right.accept(this) }
}
class Printer implements Visitor<string> {
  num(n: Num): string { return String(n.value) }
  add(a: Add): string { return `(${a.left.accept(this)} + ${a.right.accept(this)})` }
  mul(m: Mul): string { return `${m.left.accept(this)} * ${m.right.accept(this)}` }
}
export function main(): void {
  const e: Expr = new Mul(new Add(new Num(1), new Num(2)), new Num(4))
  console.log(e.accept(new Printer()), "=", e.accept(new Evaluator()))
}
