import type { Override } from "../api";

export const SCOPE_ALL = "all";
export const subScope = (name: string) => `subscription:${name}`;

export const on = (o: Override) => o.enabled !== false;
