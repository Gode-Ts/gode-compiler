type RuntimeModule = typeof import("./runtime-api")

/** The lazy facade: the module loads on the first call. */
export const listModes: RuntimeModule["listModes"] = (...args) =>
  import("./runtime-api").then(({ listModes }) => listModes(...args))
