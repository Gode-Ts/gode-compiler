"use client";

import { usePathname } from "next/navigation";

export function Where() {
  return <span className="where">{usePathname()}</span>;
}
