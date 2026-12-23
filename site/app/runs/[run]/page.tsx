import type { Metadata } from "next";
import { basePathFor, getRun, getRunIndex } from "@/lib/data";
import OverviewView from "@/views/OverviewView";

export const dynamicParams = false;
export function generateStaticParams() {
  return getRunIndex().map((r) => ({ run: r.id }));
}
export async function generateMetadata({ params }: { params: Promise<{ run: string }> }): Promise<Metadata> {
  const { run } = await params;
  return { title: getRun(run).run.title };
}

export default async function Page({ params }: { params: Promise<{ run: string }> }) {
  const { run } = await params;
  return <OverviewView bundle={getRun(run)} base={basePathFor(run)} />;
}
