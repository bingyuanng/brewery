// Unicode IsSpace, as used by Go strings.Fields (does not include a BOM).
const spaces = /^[\p{White_Space}]+|[\p{White_Space}]+$/gu;
export const trim = (s: string) => s.replace(spaces, "");
export const htmlFields = (s: string) =>
  trim(s.replace(/[\p{White_Space}\x1c-\x1f]+/gu, " "));

export function calendarDate(year: number, month: number, day: number, hour = 0, minute = 0, second = 0) {
  const date = new Date(0);
  date.setUTCFullYear(year, month - 1, day);
  date.setUTCHours(hour, minute, second);
  if (date.getUTCFullYear() !== year || date.getUTCMonth() !== month - 1 || date.getUTCDate() !== day ||
      date.getUTCHours() !== hour || date.getUTCMinutes() !== minute || date.getUTCSeconds() !== second) {
    throw new Error("invalid calendar date");
  }
  return date;
}
