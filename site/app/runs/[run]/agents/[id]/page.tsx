import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getRun, getRunIndex } from "@/lib/data";
import AgentView from "@/views/AgentView";

export const dynamicParams = false;
export function generateStaticParams() {
  return getRunIndex().flatMap((r) => getRun(r.id).agents.map((a) => ({ run: r.id, id: a.id })));
}
export async function generateMetadata({ params }: { params: Promise<{ run: string; id: string }> }): Promise<Metadata> {
  const { run, id } = await params;
  const a = getRun(run).agents.find((x) => x.id === id);
  return a ? { title: `${a.name}, ${getRun(run).run.title}` } : {};
}

export default async function Page({ params }: { params: Promise<{ run: string; id: string }> }) {
  const { run, id } = await params;
  const bundle = getRun(run);
  const agent = bundle.agents.find((a) => a.id === id);
  if (!agent) notFound();
  return <AgentView bundle={bundle} base={`/runs/${run}`} agent={agent} />;
}
