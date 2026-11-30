import type { Metadata } from "next";
import { getDefaultRun } from "@/lib/data";
import View from "@/views/TreeView";

export const metadata: Metadata = { title: "Family tree", description: "Every agent in the run as a lifeline: births, deaths, mutations and crossovers over time." };

export default function Page() {
  return <View bundle={getDefaultRun()} base="" />;
}
