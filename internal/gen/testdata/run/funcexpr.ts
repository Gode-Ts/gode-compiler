// Function expressions that read no this nor arguments, as arrow
// functions: named or not, async, returned by a factory.
interface State {
  readonly count: number
}

function makeAction(step: number): (state: State, label: string) => Promise<State> {
  return async function action(state: State, label: string): Promise<State> {
    return { count: state.count + step + label.length }
  }
}

const double = function (x: number): number {
  return x * 2
}

export async function main(): Promise<void> {
  const act = makeAction(10)
  const s = await act({ count: 1 }, "abc")
  console.log(s.count, double(21))
  const xs = [1, 2, 3].map(function (n: number): number {
    return n * n
  })
  console.log(xs.join(","))
}
