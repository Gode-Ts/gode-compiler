// The provider types of Zentra's DI, as Zentra writes them.
import type { ZentraCqrsInputClass } from "@zentra-os/cqrs"
import type { ZentraTypedProviderToken } from "./tokens"

export type ZentraHandlerInputClass<TInput = unknown> = ZentraCqrsInputClass<TInput> & {
  readonly name: string
  readonly prototype: object
}

export type ZentraHandlerTrigger = "event" | "manual" | "schedule"
export type ZentraEventSubscriberTrigger = "pubsub"

export type ZentraProviderToken<TValue = unknown> =
  | (abstract new (...args: any[]) => TValue)
  | string
  | symbol
  | ZentraTypedProviderToken<TValue>

export type ZentraProviderClass<TValue = unknown> = new (...args: any[]) => TValue

export type ZentraInject = readonly ZentraProviderToken[] | Readonly<Record<string, ZentraProviderToken>>

export interface ZentraClassProvider<TValue = unknown> {
  readonly provide: ZentraProviderToken<TValue>
  readonly useClass: ZentraProviderClass<TValue>
  readonly inject?: ZentraInject
}

export interface ZentraFactoryProvider<TValue = unknown> {
  readonly provide: ZentraProviderToken<TValue>
  readonly useFactory: (...dependencies: readonly unknown[]) => TValue
  readonly inject?: ZentraInject
}

export interface ZentraValueProvider<TValue = unknown> {
  readonly provide: ZentraProviderToken<TValue>
  readonly useValue: TValue
}

export type ZentraProviderRegistration<TValue = unknown> =
  | ZentraProviderClass<TValue>
  | ZentraClassProvider<TValue>
  | ZentraFactoryProvider<TValue>
  | ZentraValueProvider<TValue>
