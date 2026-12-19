// Class decorators typed ClassDecorator that record metadata under a
// symbol, read back from the class as a Record of symbols.
interface AggregateMetadata {
  readonly boundedContext: string
  readonly idProperty: string
}

interface ValueObjectMetadata {
  readonly equality: "value"
  readonly immutable: true
  readonly name?: string
}

const aggregateKey = Symbol.for("demo/aggregate")
const valueObjectKey = Symbol.for("demo/value-object")

function defineMetadata<TTarget extends object, TValue>(target: TTarget, key: symbol, value: TValue): void {
  Object.defineProperty(target, key, { configurable: false, enumerable: false, value, writable: false })
}

function Aggregate(metadata: AggregateMetadata): ClassDecorator {
  return (target) => defineMetadata(target, aggregateKey, metadata)
}

function ValueObject(metadata: Omit<ValueObjectMetadata, "equality" | "immutable"> = {}): ClassDecorator {
  return (target) =>
    defineMetadata(target, valueObjectKey, {
      equality: "value",
      immutable: true,
      ...metadata,
    } satisfies ValueObjectMetadata)
}

function getAggregate(target: object): AggregateMetadata | undefined {
  return (target as Record<symbol, AggregateMetadata | undefined>)[aggregateKey]
}

function getValueObject(target: object): ValueObjectMetadata | undefined {
  return (target as Record<symbol, ValueObjectMetadata | undefined>)[valueObjectKey]
}

@Aggregate({ boundedContext: "alerts", idProperty: "id" })
class Alert {
  constructor(readonly id: string) {}
}

@ValueObject({ name: "Money" })
class Money {}

@ValueObject()
class Email {}

class Plain {}

export function main(): void {
  console.log(getAggregate(Alert)?.boundedContext, getAggregate(Alert)?.idProperty)
  console.log(getAggregate(Plain) === undefined, getValueObject(Alert) === undefined)
  console.log(JSON.stringify(getValueObject(Money)), JSON.stringify(getValueObject(Email)))
  console.log(new Alert("a1").id)
}
