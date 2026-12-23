// const isPassenger = passenger !== null narrows passenger where
// isPassenger is tested, as TypeScript's aliased conditions; a property
// whose type extends another's in the other member reads as the base.
interface Stats {
  trips: number;
  averageReceivedRating: number | null;
}
interface DriverStats extends Stats {
  acceptanceRate: number;
}
interface PassengerProfile {
  passenger: { userId: string; status: string; lastSeenAt: string };
  stats: Stats;
}
interface DriverProfile {
  driver: { id: string; approvalStatus: string };
  stats: DriverStats;
}

function summary(p: PassengerProfile | null, d: DriverProfile | null): string {
  const profile = p ?? d;
  if (!profile) return "none";
  const passenger = p?.passenger ?? null;
  const driver = d?.driver ?? null;
  const stats = profile.stats;
  const isPassenger = passenger !== null;
  const status = isPassenger ? passenger.status : (driver?.approvalStatus ?? "pending");
  const seen = isPassenger ? passenger.lastSeenAt : "-";
  const rating = stats.averageReceivedRating === null ? "sin rating" : stats.averageReceivedRating.toFixed(1);
  return `${status} ${seen} ${stats.trips} ${rating}`;
}

export function main(): void {
  console.log(summary({ passenger: { userId: "u", status: "active", lastSeenAt: "ayer" }, stats: { trips: 4, averageReceivedRating: 4.25 } }, null));
  console.log(summary(null, { driver: { id: "d", approvalStatus: "approved" }, stats: { trips: 9, averageReceivedRating: null, acceptanceRate: 0.9 } }));
  console.log(summary(null, null));
}
