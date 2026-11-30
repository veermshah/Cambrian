import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getDefaultRun } from "@/lib/data";
import { CHAIN_LABEL, TASK_LABEL, fmtUsd, modelLabel } from "@/lib/derive";
import AgentView from "@/views/AgentView";

export const dynamicParams = false;
export function generateStaticParams() {
  return getDefaultRun().agents.map((a) => ({ id: a.id }));
}
export async function generateMetadata({ params }: { params: Promise<{ id: string }> }): Promise<Metadata> {
  const { id } = await params;
  const a = getDefaultRun().agents.find((x) => x.id === id);
  if (!a) return {};
  return {
    title: a.name,
    description: `${TASK_LABEL[a.task_type]} on ${CHAIN_LABEL[a.chain]} with a ${modelLabel(a.model)} strategist. Net ${fmtUsd(a.net_pnl_usd, { sign: true })}${a.status === "dead" ? `, died in epoch ${a.death_epoch}` : ""}.`,
  };
}

export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const bundle = getDefaultRun();
  const agent = bundle.agents.find((a) => a.id === id);
  if (!agent) notFound();
  return <AgentView bundle={bundle} base="" agent={agent} />;
}
