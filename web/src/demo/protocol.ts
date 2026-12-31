/** The header naming the made-up member a request is from, whose session it uses (As, in kipitidy's demo module); none is the visitor. */
export const AS = "Demo-As";

/** A WebSocket opened by the page, for the worker to take the port's other end to the server; as is a member, or "". */
export type Dial = { dial: string; as: string };

/** What time the server takes it to be, in ms, to live through the weeks before the visit; null for the real one. */
export type Clock = { clock: number | null };
