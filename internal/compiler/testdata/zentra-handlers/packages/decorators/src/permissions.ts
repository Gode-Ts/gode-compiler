export interface ZentraPermissionDefinition {
  readonly description: string;
  readonly key: string;
}

export interface ZentraPermissionsConfig<
  TKeys extends Record<string, ZentraPermissionDefinition>,
> {
  readonly moduleId: string;
  readonly moduleLabel: string;
  readonly permissions: TKeys;
}

export interface ZentraPermissionsResult<
  TKeys extends Record<string, ZentraPermissionDefinition>,
> {
  readonly catalog: {
    readonly moduleId: string;
    readonly moduleLabel: string;
    readonly permissions: readonly { key: string; description: string }[];
  };
  readonly keys: { readonly [K in keyof TKeys]: TKeys[K]["key"] };
  readonly modulePermissions: readonly { id: string; description: string }[];
}

export function defineZentraPermissions<
  TKeys extends Record<string, ZentraPermissionDefinition>,
>(config: ZentraPermissionsConfig<TKeys>): ZentraPermissionsResult<TKeys> {
  const keys = {} as Record<string, string>;
  const permissions: { key: string; description: string }[] = [];
  const modulePermissions: { id: string; description: string }[] = [];

  for (const [alias, perm] of Object.entries(config.permissions)) {
    keys[alias] = perm.key;
    permissions.push({ key: perm.key, description: perm.description });
    modulePermissions.push({ id: perm.key, description: perm.description });
  }

  return {
    catalog: {
      moduleId: config.moduleId,
      moduleLabel: config.moduleLabel,
      permissions,
    },
    keys: keys as ZentraPermissionsResult<TKeys>["keys"],
    modulePermissions,
  };
}
