import { describe, it, expect, beforeEach } from "vitest";
import { useObjectStore } from "./objectStore";
import { useConnectionStore } from "./connectionStore";

// removeObject backs the hover path's stale-entry self-heal (#918): when
// GET_DDL reports an object gone, it is evicted so the cmd/ctrl link stops
// coming back instead of re-firing a doomed fetch on every re-hover.
describe("objectStore.removeObject", () => {
  beforeEach(() => {
    useObjectStore.getState().addObjects("DB", "S", [
      { name: "ORDERS", kind: "TABLE" },
      { name: "ORDERS", kind: "STREAM" },
      { name: "CUSTOMERS", kind: "TABLE" },
    ]);
    useObjectStore.getState().addObjects("DB", "OTHER", [{ name: "ORDERS", kind: "TABLE" }]);
  });

  const names = () => useObjectStore.getState().objects.map((o) => `${o.db}.${o.schema}.${o.name}:${o.kind}`);

  it("removes only the named object of that kind", () => {
    useObjectStore.getState().removeObject("DB", "S", "ORDERS", "TABLE");
    // The same-named STREAM in the same schema must survive.
    expect(names()).toEqual([
      "DB.S.ORDERS:STREAM",
      "DB.S.CUSTOMERS:TABLE",
      "DB.OTHER.ORDERS:TABLE",
    ]);
  });

  it("leaves the store untouched when nothing matches", () => {
    const before = names();
    useObjectStore.getState().removeObject("DB", "S", "ORDERS", "VIEW");
    useObjectStore.getState().removeObject("DB", "NOPE", "ORDERS", "TABLE");
    expect(names()).toEqual(before);
  });
});

// A login that can see fewer databases must not inherit the previous login's
// catalog in autocomplete.
describe("objectStore connection scoping", () => {
  const seed = () => {
    useObjectStore.getState().setDatabases(["SECRET_DB"]);
    useObjectStore.getState().addSchemas("SECRET_DB", ["S"]);
    useObjectStore.getState().addObjects("SECRET_DB", "S", [{ name: "T", kind: "TABLE" }]);
  };
  const empty = () => {
    const { databases, schemas, objects } = useObjectStore.getState();
    return databases.length + schemas.length + objects.length === 0;
  };

  it("clears on connect / profile switch", () => {
    seed();
    useConnectionStore.getState().setConnected({} as never);
    expect(empty()).toBe(true);
  });

  it("clears on disconnect", () => {
    useConnectionStore.getState().setConnected({} as never);
    seed();
    useConnectionStore.getState().disconnect();
    expect(empty()).toBe(true);
  });
});
