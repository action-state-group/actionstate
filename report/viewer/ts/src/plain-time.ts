// SPDX-License-Identifier: Apache-2.0
// A time a host can print, the same on every machine (capsule-viewer#845). The pages draw a time in the reader's own
// locale and zone (Intl with no fixed locale); a chat or a log needs one fixed form with the zone named by its caller.

const FIELDS = ["year", "month", "day", "hour", "minute", "second"] as const;

/**
 * `2026-11-25 12:16:32 CST`: the instant in the IANA zone `zone` ("UTC" for a shared copy), always the 24-hour clock
 * and four digits of year, with the zone's short name in English. An unknown zone, or an instant that is not a time,
 * throws, never falls back to the machine's zone.
 */
export function plainTime(ms: number, zone: string): string {
  if (!Number.isFinite(ms)) throw new RangeError("plainTime: not a time");
  // Four digits of year in any zone: from 0001-01-02 to the end of 9999-12-30 UTC, a day inside each end for the zone's offset.
  if (ms < -62135510400000 || ms > 253402214400000 - 1)
    throw new RangeError("plainTime: the year is not four digits");
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone: zone,
    hourCycle: "h23",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    timeZoneName: "short",
  }).formatToParts(new Date(ms));
  const of = (type: string): string =>
    parts.find((p) => p.type === type)?.value ?? "";
  const [y, mo, d, h, mi, s] = FIELDS.map(of);
  return `${(y ?? "").padStart(4, "0")}-${mo}-${d} ${h}:${mi}:${s} ${of("timeZoneName")}`;
}
