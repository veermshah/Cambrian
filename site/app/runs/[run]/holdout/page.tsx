import type { Metadata } from "next";
import { getRun, getRunIndex } from "@/lib/data";
import View from "@/views/HoldoutView";

export const dynamicParams = false;
export function generateStaticParams() {
  return getRunIndex().map((r) => ({ run: r.id }));
}
export async function generateMetadata({ params }: { params: Promise<{ run: string }> }): Promise<Metadata> {
  const { run } = await params;
  return { title: `Held-out test, ${getRun(run).run.title}`, description: "Evolved agents against the untouched seed generation and buy-and-hold on a sealed market window." };
}

export default async function Page({ params }: { params: Promise<{ run: string }> }) {
  const { run } = await params;
  return <View bundle={getRun(run)} base={`/runs/${run}`} />;
}
