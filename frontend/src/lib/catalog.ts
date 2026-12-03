// Allowed values, mirrored from the API's validation (also in the OpenAPI enums).
export const MATERIALS = ["chiffon", "jersey", "modal", "silk", "cotton", "crepe", "satin", "viscose", "linen"] as const;
export const STYLES = ["square", "rectangle", "instant", "underscarf", "khimar", "shawl"] as const;
export const MOVEMENT_TYPES = ["restock", "sale", "return", "adjustment", "damaged"] as const;
export type MovementType = (typeof MOVEMENT_TYPES)[number];

/** Movement types staff may record; the rest are admin-only. */
export const STAFF_MOVEMENTS: MovementType[] = ["sale", "return", "restock"];
