"use client";

import JsBarcode from "jsbarcode";
import { useEffect, useRef } from "react";

/** EAN-13 when the code is a valid EAN-13, otherwise Code 128 (any letters/digits). */
function formatFor(code: string): "EAN13" | "CODE128" {
  if (!/^\d{13}$/.test(code)) return "CODE128";
  const sum = [...code.slice(0, 12)].reduce((acc, d, i) => acc + Number(d) * (i % 2 ? 3 : 1), 0);
  return (10 - (sum % 10)) % 10 === Number(code[12]) ? "EAN13" : "CODE128";
}

export function Barcode({ value, height = 48 }: { value: string; height?: number }) {
  const ref = useRef<SVGSVGElement>(null);
  useEffect(() => {
    if (!ref.current) return;
    JsBarcode(ref.current, value, {
      format: formatFor(value),
      height,
      width: 1.6,
      fontSize: 13,
      margin: 0,
      background: "transparent",
    });
  }, [value, height]);
  return <svg ref={ref} role="img" aria-label={`Barcode ${value}`} className="max-w-full" />;
}
