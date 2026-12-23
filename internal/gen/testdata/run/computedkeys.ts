// { tab, [pageParam]: page } where an object type is expected: the
// optional property the key names, set where it runs.
type Tab = "info" | "trips";

function profileHref(
  base: string,
  input: { tab: Tab; tripsPage?: number; ratingsPage?: number; rideStatus?: string },
): string {
  const parts = [`tab=${input.tab}`];
  if (input.tripsPage && input.tripsPage > 1) parts.push(`tripsPage=${input.tripsPage}`);
  if (input.ratingsPage && input.ratingsPage > 1) parts.push(`ratingsPage=${input.ratingsPage}`);
  if (input.rideStatus && input.rideStatus !== "all") parts.push(`rideStatus=${input.rideStatus}`);
  return `${base}?${parts.join("&")}`;
}

function pager(base: string, tab: Tab, pageParam: "tripsPage" | "ratingsPage", rideStatus?: string) {
  function href(page: number): string {
    return profileHref(base, { tab, rideStatus, [pageParam]: page });
  }
  return [href(1), href(2), href(5)];
}

export function main(): void {
  console.log(pager("/p", "trips", "tripsPage", "done").join(" "));
  console.log(pager("/p", "info", "ratingsPage").join(" "));
}
