// a?.b.c holds: a is there, and so are a.b and a.b.c.
type Tracking = { ride: { shareToken: string | null; id: string } }

function shareUrl(tracking: Tracking | null): string | null {
  return tracking?.ride.shareToken ? `/share/${tracking.ride.shareToken}` : null
}

function rideId(tracking: Tracking | null): string {
  if (tracking?.ride.id) {
    return tracking.ride.id
  }
  return "none"
}

export function main(): void {
  console.log(shareUrl(null), shareUrl({ ride: { shareToken: "abc", id: "r1" } }), shareUrl({ ride: { shareToken: null, id: "r2" } }))
  console.log(rideId(null), rideId({ ride: { shareToken: null, id: "r3" } }))
}
