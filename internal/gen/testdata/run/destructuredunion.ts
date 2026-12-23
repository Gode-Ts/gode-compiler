// const { kind } = props: comparing kind narrows props, as props.kind
// does; passenger ?? driver of two object types is either, or null.
type Passenger = { name: string; trips: number };
type Driver = { name: string; plate: string };

type Props =
  | { kind: "passenger"; profile: Passenger; tab: string }
  | { kind: "driver"; profile: Driver; tab: string };

function describe(props: Props): string {
  const { kind, tab } = props;
  const passenger = kind === "passenger" ? props.profile : null;
  const driver = kind === "driver" ? props.profile : null;
  const name = (passenger ?? driver)?.name ?? "?";
  if (kind === "passenger") {
    return `${tab}: ${name} viajes=${props.profile.trips}`;
  }
  return `${tab}: ${name} patente=${props.profile.plate}`;
}

function title(props: Props, hide: boolean): string {
  const { kind } = props;
  const passengerProfile = kind === "passenger" && !hide ? props.profile : null;
  const driverProfile = kind === "driver" && !hide ? props.profile : null;
  const profile = passengerProfile ?? driverProfile;
  if (!profile) return "nada";
  return profile.name.toUpperCase() + (passengerProfile ? " (pasajero)" : " (conductor)");
}

export function main(): void {
  for (const hide of [false, true]) {
    console.log(title({ kind: "passenger", profile: { name: "Ana", trips: 3 }, tab: "info" }, hide));
    console.log(title({ kind: "driver", profile: { name: "Beto", plate: "X" }, tab: "info" }, hide));
  }
  console.log(describe({ kind: "passenger", profile: { name: "Ana", trips: 3 }, tab: "info" }));
  console.log(describe({ kind: "driver", profile: { name: "Beto", plate: "SBC 1234" }, tab: "viajes" }));
}
