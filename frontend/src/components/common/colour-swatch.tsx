import { cn } from "@/lib/utils";

type Props = {
  hex: string;
  name: string;
  low?: boolean;
  size?: "sm" | "md" | "lg";
  className?: string;
};

const sizes = { sm: "size-4", md: "size-6", lg: "size-10" };

/** A colour dot. Low stock gets a red ring so it stands out in lists. */
export function ColourSwatch({ hex, name, low, size = "sm", className }: Props) {
  return (
    <span
      title={low ? `${name} (low stock)` : name}
      className={cn(
        "inline-block shrink-0 rounded-full border border-black/15 dark:border-white/20",
        low && "ring-2 ring-destructive ring-offset-1 ring-offset-background",
        sizes[size],
        className,
      )}
      style={{ backgroundColor: hex }}
    />
  );
}
