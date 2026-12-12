"use client"

// Renders counts its renders, which React would not see: a kept render
// is given again, and the count does not move.
let renders = 0

export function Renders({ n }: { n: number }) {
  renders++
  return <i className="renders">{"n=" + n + " renders=" + renders}</i>
}

// Lucky reads Math.random: its renders are not kept.
export function Lucky() {
  return <i className="lucky">{String(Math.random())}</i>
}

// Stamp reads the time with new Date(): not kept either.
export function Stamp() {
  return <i className="stamp">{String(new Date().getTime() % 1000000) + "-" + renders++}</i>
}
