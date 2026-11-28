import type { Metadata } from "next";
import { getDefaultRun } from "@/lib/data";
import View from "@/views/HoldoutView";

export const metadata: Metadata = { title: "Held-out test", description: "Evolved agents against the untouched seed generation and buy-and-hold on a sealed market window." };

export default function Page() {
  return <View bundle={getDefaultRun()} base="" />;
}
