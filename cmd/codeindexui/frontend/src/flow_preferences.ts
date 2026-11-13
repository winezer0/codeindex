import { clampFlowDepth, DEFAULT_FLOW_DEPTH } from "./utils";

const prefix = "codeindexui.flow.";

function read<T>(key: string, fallback: T): T {
  try {
    const value = window.localStorage.getItem(`${prefix}${key}`);
    return value === null ? fallback : (JSON.parse(value) as T);
  } catch {
    return fallback;
  }
}

function write(key: string, value: unknown): void {
  try {
    window.localStorage.setItem(`${prefix}${key}`, JSON.stringify(value));
  } catch {
    // Preferences are optional when storage is unavailable or full.
  }
}

export function storedFlowDepth(): number {
  return clampFlowDepth(read("depth", DEFAULT_FLOW_DEPTH));
}

export function storeFlowDepth(value: number): void {
  write("depth", clampFlowDepth(value));
}

export function storedFlowNodeKinds(): string[] {
  return storedFlowList("node-kinds");
}

export function storedFlowList(key: string): string[] {
  const values = read<unknown>(key, []);
  return Array.isArray(values)
    ? values.filter((value): value is string => typeof value === "string")
    : [];
}

export function storeFlowNodeKinds(values: string[]): void {
  storeFlowList("node-kinds", values);
}

export function storeFlowList(key: string, values: string[]): void {
  write(key, [...new Set(values)]);
}

export function storedFlowBoolean(key: string, fallback: boolean): boolean {
  return read(key, fallback);
}

export function storeFlowBoolean(key: string, value: boolean): void {
  write(key, value);
}
