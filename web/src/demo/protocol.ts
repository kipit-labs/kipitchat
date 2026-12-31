/** A request handed to the demo's server, and its answer. */
export type Ask = { method: string; url: string; headers: [string, string][]; body: ArrayBuffer };
export type Answer = { status: number; headers: [string, string][]; body: Uint8Array<ArrayBuffer> };

/** The header naming the made-up member a request is from, whose session it uses (cmd/kipitchat/demo_js.go); none is the visitor. */
export const AS = "Demo-As";

/** A WebSocket opened by the page, for the worker to take the port's other end to the server; as is a member, or "". */
export type Dial = { dial: string; as: string };

/** What time the server takes it to be, in ms, to live through the weeks before the visit; null for the real one. */
export type Clock = { clock: number | null };
