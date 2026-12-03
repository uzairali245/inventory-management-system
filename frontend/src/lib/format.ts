const money = new Intl.NumberFormat("en-GB", { style: "currency", currency: "GBP" });
const number = new Intl.NumberFormat("en-GB");
const dateTime = new Intl.DateTimeFormat("en-GB", { dateStyle: "medium", timeStyle: "short" });
const shortDate = new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", timeZone: "UTC" });

/** "12.99" → "£12.99". The API sends money as strings; never parse for maths. */
export const formatMoney = (value: string | null | undefined) =>
  value == null ? "—" : money.format(Number(value));

export const formatNumber = (n: number) => number.format(n);

export const formatDateTime = (iso: string) => dateTime.format(new Date(iso));

/** "2026-12-01" (a UTC day from the API) → "1 Dec". */
export const formatDay = (day: string) => shortDate.format(new Date(`${day}T00:00:00Z`));

export const titleCase = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
